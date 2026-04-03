package forward

import (
	"io"
	"net"
	"testing"
)

func TestRelayCopiesDataBothDirections(t *testing.T) {
	leftA, leftB := net.Pipe()
	rightA, rightB := net.Pipe()
	defer leftA.Close()
	defer leftB.Close()
	defer rightA.Close()
	defer rightB.Close()

	done := make(chan error, 1)
	go func() {
		done <- Relay(leftA, rightA)
	}()

	go func() {
		_, _ = leftB.Write([]byte("ping"))
	}()

	buf := make([]byte, 4)
	if _, err := io.ReadFull(rightB, buf); err != nil {
		t.Fatalf("rightB read error = %v", err)
	}
	if string(buf) != "ping" {
		t.Fatalf("got %q want %q", string(buf), "ping")
	}

	go func() {
		_, _ = rightB.Write([]byte("pong"))
	}()

	if _, err := io.ReadFull(leftB, buf); err != nil {
		t.Fatalf("leftB read error = %v", err)
	}
	if string(buf) != "pong" {
		t.Fatalf("got %q want %q", string(buf), "pong")
	}

	_ = leftB.Close()
	if err := <-done; err != nil {
		t.Fatalf("Relay() error = %v", err)
	}
}
