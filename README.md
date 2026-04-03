# az-tun

> Minimal, self-hosted TCP tunneling tool in Go. Expose your local services to the internet through your own server — no port forwarding, no third-party services.

---

## Problem

You've built a webhook endpoint, API, or demo app and want to share it with someone. But your service sits behind NAT, configuring port forwarding on your router is tedious, and services like ngrok are limited or paid.

## Solution

`az-tun` solves this with a two-component architecture:

- **az-tun-server**: Runs on an internet-facing host (VPS). Listens on two ports — one for client management (**control port**), one for external traffic (**public port**).
- **az-tun-client**: Runs on your local machine. Opens a persistent connection to the server. Takes every incoming external connection and forwards it to your local service.

```
┌──────────────────────────────────────────────────────────────┐
│  INTERNET                                                     │
│                                                               │
│  ┌──────────────┐          ┌────────────────────────────┐    │
│  │ curl/browser │ ─TCP──▶  │  az-tun-server               │    │
│  │              │  :9000   │  (VPS, public IP)           │    │
│  └──────────────┘          └──────────┬─────────────────┘    │
│                                      │                       │
│                                Control Channel               │
│                                (JSON messages, :7000)        │
│                                      │                       │
│                           ┌──────────▼─────────────────┐    │
│                           │  az-tun-client             │    │
│                           │  (your machine)             │    │
│                           └──────────┬─────────────────┘    │
│                                      │                     │
│                                Local Target                │
│                                      ▼                     │
│                           localhost:8080                   │
└──────────────────────────────────────────────────────────────┘
```

---

## Architectural Decisions

### Why Two Ports? (Control vs Public)

The server listens on two separate ports:

| Port | Purpose | Who Connects? | Traffic Type |
|------|---------|---------------|-------------|
| **Control** (`:7000`) | Client session management | Only `az-tun-client` | JSON messages |
| **Public** (`:9000`) | External user traffic | Anyone (curl, browser, etc.) | Raw TCP data |

**Why separate?** Security and isolation. The control port handles auth and session management while the public port only forwards data. External users can never interact with JSON management messages. This separation ensures the server never confuses a management message with real user traffic.

### Why Two Planes? (Control Plane vs Data Plane)

The system operates on two distinct planes:

| Plane | Protocol | Purpose |
|-------|----------|---------|
| **Control Plane** | JSON, newline-delimited | Auth, connection notifications, stream mapping |
| **Data Plane** | Raw TCP byte stream | Actual data forwarding (HTTP, WebSocket, SSH, etc.) |

**Why this separation?**
- Control plane is human-readable → debuggable with `netcat`, messages can be sent manually
- Data plane is protocol-agnostic → anything running on TCP gets tunneled (HTTP, gRPC, SSH, SMTP)
- Each plane has an independent lifecycle → when the control connection drops, data channels are cleaned up

### Why JSON, Not Binary?

Every JSON message is terminated with a `\n` character (newline-delimited framing):

```json
{"type":"auth","token":"mysecret"}
{"type":"auth_ok"}
{"type":"new_conn","conn_id":"c1"}
{"type":"open_stream","conn_id":"c1"}
```

**Why?**
- Human-readable, testable via `echo '{"type":"auth"}' | nc localhost 7000`
- `bufio.Reader.ReadBytes('\n')` automatically detects message boundaries
- Sufficient performance for MVP — binary protocol (length-prefixed framing) is a v2 optimization

### Why Separate Packages?

```
internal/
├── proto/       → Protocol messages (shared by server and client)
├── forward/     → Data forwarding (independently testable)
├── server/      → Server logic (control + public listeners)
├── client/      → Client logic (control loop + stream handling)
└── integration/ → End-to-end tests
```

**Why this separation?**
- `proto`: Server and client use the same message types → single source of truth, update message format in one place
- `forward`: `io.Copy`-based relay is completely independent from server/client logic → isolated unit tests
- `server`/`client`: Each has its own responsibility → changing one doesn't affect the other
- `integration`: Real network connections for end-to-end testing → all components validated together

---

## Connection Flow (Step by Step)

### 1. Client Connects to Server (Control Channel)

The client opens a single persistent TCP connection to the server's control port. This connection stays open for the entire session and carries all management messages.

### 2. Auth

As soon as the client opens the connection, it sends an `auth` message. The server validates the token: if correct, it returns `auth_ok`; if wrong, it returns `auth_error` and closes the connection.

On successful auth, the server registers this connection as an **active session**. `claimSession` is mutex-protected — only one client can claim a session at a time. A second client attempting to connect will be rejected.

### 3. External User Connects to the Public Port

When a user connects to the server's public port via `curl` or a browser:

1. The server generates a unique `conn_id` (e.g., `c1`)
2. Registers this connection in the **pending connections** table
3. Sends a `new_conn` message to the client over the control channel
4. Waits for the client to open a data channel within a timeout (default 5 seconds)
5. If the client doesn't respond in time, the pending connection is cleaned up

### 4. Client Opens the Data Channel

When the client receives the `new_conn` message:

1. Opens a **new TCP connection** to the server (independent from the control channel)
2. Sends `open_stream` and `conn_id` as the first message on this connection
3. Immediately opens another TCP connection to the local target service (e.g., `localhost:8080`)
4. Starts bidirectional data forwarding (`forward.Relay`) between the two connections

### 5. Server Maps the Data Channel

When the client's data connection reaches the server with the `open_stream` message:

1. The server looks up the pending connections table using `conn_id`
2. Maps the external user connection to the client's data connection
3. Starts `forward.Relay` — bidirectional TCP data flow begins in both directions

At this point, a full bidirectional TCP tunnel is established between the external user and the local service. All data flow between `az-tun-server` and `az-tun-client` is fully automatic.

---

## `forward.Relay` — Bidirectional Data Forwarding

The most critical component of the tunnel: how is data forwarded between two TCP connections?

### Approach

The `Relay` function performs **concurrent bidirectional** data forwarding between two connections:

1. **Two goroutines** are spawned: one for A→B, one for B→A
2. Each goroutine uses `io.Copy` to read from the source and write to the target
3. `io.Copy` works with a 32KB buffer: `src.Read()` → `dst.Write()` loop
4. Stops when the source side closes (`EOF`)

### `sync.Once` Usage

The two goroutines run independently. When the first one finishes (e.g., the external user disconnects), both connections need to be closed. But when the second goroutine also closes, `Close()` could be called again. `sync.Once` guarantees that `closeBoth` runs **exactly once**.

### Error Handling

`io.EOF` and `io.ErrClosedPipe` errors are ignored because they represent **expected normal closure**:

- `io.EOF`: Clean closure of the source side (no more data to read)
- `io.ErrClosedPipe`: Expected error when the other side closes (especially in tests with `net.Pipe`)

Only unexpected errors are returned immediately.

---

## Context Usage and Goroutine Lifecycle

Every control flow in the system is managed with a **context**. This provides the following benefits:

- When the server shuts down (`Ctrl+C`), all active goroutines terminate cleanly
- The client's `runControl` loop checks for context cancellation before blocking on `ReadMessage`, allowing early exit
- Context is passed to child goroutines like `handleNewConn` — no new connection attempts are made when the server is down
- Without context, goroutines become orphaned, leaking connections and memory

### What Happens When the Control Connection Drops?

1. `<-ctx.Done()` is triggered
2. `releaseSession` is called, the active session is cleaned up
3. All pending connections (`pending` map) are cleaned up
4. New connections to the public port are rejected (no active client)
5. If the client reconnects, it's treated as a **brand new session**

---

## Quick Start

### Build

```bash
go build -o bin/az-tun-server ./cmd/server
go build -o bin/az-tun-client ./cmd/client
```

### Local Test

**Terminal 1 — Server:**
```bash
go run ./cmd/server --control :7000 --public :9000 --token secret
```

**Terminal 2 — Local Service:**
```bash
python -m http.server 8080
```

**Terminal 3 — Client:**
```bash
go run ./cmd/client --server 127.0.0.1:7000 --local 127.0.0.1:8080 --token secret
```

**Terminal 4 — Test:**
```bash
curl http://127.0.0.1:9000
# You'll see the response from your local service
```

### Real Tunnel (VPS)

```bash
# On VPS
./az-tun-server --control :7000 --public :9000 --token myToken

# On your local machine
./az-tun-client --server <vps-ip>:7000 --local 127.0.0.1:3000 --token myToken

# External access:
curl http://<vps-ip>:9000
```

---

## CLI Flags

### az-tun-server

| Flag | Default | Description |
|------|---------|-------------|
| `--control` | `:7000` | Control listener (client connections) |
| `--public` | `:9000` | Public listener (external user traffic) |
| `--token` | *(empty)* | Shared auth token |

### az-tun-client

| Flag | Default | Description |
|------|---------|-------------|
| `--server` | `127.0.0.1:7000` | Server control address |
| `--local` | `127.0.0.1:8080` | Local target address |
| `--token` | *(empty)* | Shared auth token (must match server) |

---

## Testing

```bash
# All tests
go test ./... -v

# Coverage
go test ./... -coverprofile=coverage.out
go tool cover -html=coverage.out
```

**Test results:**

| Package | Tests | Status |
|---------|-------|--------|
| `proto` | 2 | ✅ |
| `forward` | 1 | ✅ |
| `server` | 3 | ✅ |
| `client` | 2 | ✅ |
| `integration` | 1 (e2e) | ✅ |
| **Total** | **9** | **ALL PASS** |

---

## Project Structure

```
az-tun/
├── cmd/
│   ├── server/main.go         # az-tun-server binary
│   └── client/main.go         # az-tun-client binary
├── internal/
│   ├── proto/message.go       # JSON protocol messages + framing
│   ├── proto/message_test.go
│   ├── forward/relay.go       # Bidirectional TCP relay (io.Copy)
│   ├── forward/relay_test.go
│   ├── server/server.go       # Control/public listener, session mgmt
│   ├── server/server_test.go
│   ├── client/client.go       # Control loop, stream handling
│   ├── client/client_test.go
│   └── integration/e2e_test.go # End-to-end tunnel test
├── docs/
│   └── superpowers/plans/     # Implementation plan
├── tun-design-spec.md         # Detailed design spec (TR)
├── tun-design.md              # Draft design (TR)
├── USAGE.md                   # Detailed usage guide (TR)
├── go.mod
└── README.md                  # This file
```

---

## MVP Scope

### In Scope ✅

- Shared token-based authentication
- Single fixed control port + single fixed public port
- Single active client session
- Single logical tunnel target (supports multiple concurrent connections)
- General-purpose TCP forwarding (HTTP, WebSocket, SSH, gRPC, etc.)
- Clean shutdown on control connection drop
- Basic logging (auth, connections, stream mapping, closures)

### Out of Scope ❌

- TLS encryption
- Automatic reconnect / session resume
- Multiplexing (multiple streams over a single connection)
- Dynamic public port allocation
- Web dashboard
- Config file
- Multiple concurrent tunnels
- Advanced user/role management

---

## Usage Examples

### Webhook Testing (Stripe, GitHub, etc.)
```bash
./az-tun-client --server vps:7000 --local 127.0.0.1:3000 --token secret
# Webhook URL: http://vps-ip:9000/webhook
```

### Local API Demo
```bash
./az-tun-client --server vps:7000 --local 127.0.0.1:5000 --token secret
# Share with your team: http://vps-ip:9000/api/users
```

### SSH Tunnel
```bash
./az-tun-client --server vps:7000 --local 127.0.0.1:22 --token secret
# From outside: ssh -p 9000 user@vps-ip
```

---

## Troubleshooting

| Error | Cause | Fix |
|-------|-------|-----|
| `connection refused` | Server not running / wrong port | `netstat -tlnp \| grep 7000` |
| `auth failed` | Token mismatch | Use the same token on server and client |
| `second client rejected` | Single client in MVP | Stop the existing client |
| No data flowing | Local service down / firewall | Test with `curl 127.0.0.1:8080` |

See [USAGE.md](USAGE.md) for detailed troubleshooting.

---

## License

Learning project — not intended for production use.
