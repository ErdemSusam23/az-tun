package server

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"az-tun/internal/proto"
)

func TestHandleControlConnAcceptsValidAuth(t *testing.T) {
	s := New(Config{Token: "secret"})
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- s.handleControlConn(ctx, serverConn)
	}()

	if err := proto.WriteMessage(clientConn, proto.Message{Type: proto.TypeAuth, Token: "secret"}); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	msg, err := proto.ReadMessage(bufio.NewReader(clientConn))
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if msg.Type != proto.TypeAuthOK {
		t.Fatalf("got %q want %q", msg.Type, proto.TypeAuthOK)
	}

	// Cancel context to signal handler to exit
	cancel()
	_ = clientConn.Close()
	_ = <-done
}

func TestHandleControlConnRejectsSecondClient(t *testing.T) {
	s := New(Config{Token: "secret"})
	firstServer, firstClient := net.Pipe()
	defer firstServer.Close()
	defer firstClient.Close()

	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()

	go func() {
		_ = s.handleControlConn(ctx1, firstServer)
	}()
	_ = proto.WriteMessage(firstClient, proto.Message{Type: proto.TypeAuth, Token: "secret"})
	_, _ = proto.ReadMessage(bufio.NewReader(firstClient))

	secondServer, secondClient := net.Pipe()
	defer secondServer.Close()
	defer secondClient.Close()

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()

	done := make(chan error, 1)
	go func() {
		done <- s.handleControlConn(ctx2, secondServer)
	}()

	_ = proto.WriteMessage(secondClient, proto.Message{Type: proto.TypeAuth, Token: "secret"})

	msg, err := proto.ReadMessage(bufio.NewReader(secondClient))
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if msg.Type != proto.TypeAuthError {
		t.Fatalf("got %q want %q", msg.Type, proto.TypeAuthError)
	}

	cancel2()
	_ = <-done
}

func TestHandlePublicConnClosesWhenNoClientSession(t *testing.T) {
	s := New(Config{Token: "secret", StreamOpenTimeout: 20 * time.Millisecond})
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	done := make(chan struct{})
	go func() {
		s.handlePublicConn(serverConn)
		close(done)
	}()

	buf := make([]byte, 1)
	_, err := clientConn.Read(buf)
	if err == nil {
		t.Fatal("expected closed connection")
	}

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("public handler did not exit")
	}
}
