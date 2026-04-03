package client

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"az-tun/internal/proto"
)

func TestRunAuthenticatesWithServer(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	c := New(Config{
		ServerAddr: "unused",
		LocalAddr:  "unused",
		Token:      "secret",
		Dial: func(string, string) (net.Conn, error) {
			return clientConn, nil
		},
		LocalDial: func(string, string) (net.Conn, error) {
			return nil, nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- c.runControl(ctx)
	}()

	msg, err := proto.ReadMessage(bufio.NewReader(serverConn))
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if msg.Type != proto.TypeAuth || msg.Token != "secret" {
		t.Fatalf("unexpected auth message: %#v", msg)
	}

	_ = proto.WriteMessage(serverConn, proto.Message{Type: proto.TypeAuthOK})
	// Close serverConn to unblock the client's ReadMessage
	_ = serverConn.Close()
	cancel()
	_ = <-done
}

func TestHandleNewConnOpensStreamAndDialsLocalTarget(t *testing.T) {
	controlServer, controlClient := net.Pipe()
	streamServer, streamClient := net.Pipe()
	localServer, localClient := net.Pipe()
	defer controlServer.Close()
	defer controlClient.Close()
	defer streamServer.Close()
	defer streamClient.Close()
	defer localServer.Close()
	defer localClient.Close()

	dials := 0
	c := New(Config{
		ServerAddr: "unused",
		LocalAddr:  "unused",
		Token:      "secret",
		Dial: func(string, string) (net.Conn, error) {
			dials++
			if dials == 1 {
				return controlClient, nil
			}
			return streamClient, nil
		},
		LocalDial: func(string, string) (net.Conn, error) {
			return localClient, nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		_ = c.runControl(ctx)
	}()

	_, _ = proto.ReadMessage(bufio.NewReader(controlServer))
	_ = proto.WriteMessage(controlServer, proto.Message{Type: proto.TypeAuthOK})
	_ = proto.WriteMessage(controlServer, proto.Message{Type: proto.TypeNewConn, ConnID: "c1"})

	msg, err := proto.ReadMessage(bufio.NewReader(streamServer))
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if msg.Type != proto.TypeOpenStream || msg.ConnID != "c1" {
		t.Fatalf("unexpected open stream message: %#v", msg)
	}

	go func() {
		_, _ = streamServer.Write([]byte("ping"))
	}()

	buf := make([]byte, 4)
	if _, err := localServer.Read(buf); err != nil {
		t.Fatalf("localServer read error = %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("got %q want %q", string(buf), "ping")
	}

	cancel()
	time.Sleep(20 * time.Millisecond)
}
