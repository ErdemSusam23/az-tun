package proto

import (
	"bufio"
	"encoding/json"
	"io"
)

const (
	TypeAuth       = "auth"
	TypeAuthOK     = "auth_ok"
	TypeAuthError  = "auth_error"
	TypeNewConn    = "new_conn"
	TypeOpenStream = "open_stream"
	TypeCloseConn  = "close_conn"
	TypePing       = "ping"
	TypePong       = "pong"
)

type Message struct {
	Type   string `json:"type"`
	Token  string `json:"token,omitempty"`
	ConnID string `json:"conn_id,omitempty"`
}

func ReadMessage(r io.Reader) (Message, error) {
	line, err := bufio.NewReader(r).ReadBytes('\n')
	if err != nil {
		return Message{}, err
	}

	var msg Message
	if err := json.Unmarshal(line, &msg); err != nil {
		return Message{}, err
	}

	return msg, nil
}

func WriteMessage(w io.Writer, msg Message) error {
	enc := json.NewEncoder(w)
	return enc.Encode(msg)
}
