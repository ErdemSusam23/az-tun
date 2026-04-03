package integration

import (
	"context"
	"io"
	"log"
	"net"
	"testing"
	"time"

	"az-tun/internal/client"
	"az-tun/internal/server"
)

func TestTunnelForwardsTCPDataEndToEnd(t *testing.T) {
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("echo listen error = %v", err)
	}
	defer echoLn.Close()

	go func() {
		for {
			conn, err := echoLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(conn)
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := server.New(server.Config{
		ControlAddr:       "127.0.0.1:17000",
		PublicAddr:        "127.0.0.1:19000",
		Token:             "secret",
		Logger:            log.New(io.Discard, "", 0),
		StreamOpenTimeout: time.Second,
	})

	go func() {
		_ = srv.Serve(ctx)
	}()

	c := client.New(client.Config{
		ServerAddr: "127.0.0.1:17000",
		LocalAddr:  echoLn.Addr().String(),
		Token:      "secret",
		Logger:     log.New(io.Discard, "", 0),
	})

	go func() {
		_ = c.Run(ctx)
	}()

	time.Sleep(150 * time.Millisecond)

	conn, err := net.Dial("tcp", "127.0.0.1:19000")
	if err != nil {
		t.Fatalf("public dial error = %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatalf("public write error = %v", err)
	}

	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("public read error = %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("got %q want %q", string(buf), "ping")
	}
}
