package proto

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteReadMessageRoundTrip(t *testing.T) {
	var buf bytes.Buffer

	want := Message{
		Type:   TypeNewConn,
		ConnID: "c1",
	}

	if err := WriteMessage(&buf, want); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	got, err := ReadMessage(&buf)
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}

	if got != want {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestReadMessageRejectsInvalidJSON(t *testing.T) {
	_, err := ReadMessage(strings.NewReader("not-json\n"))
	if err == nil {
		t.Fatal("expected invalid json error")
	}
}
