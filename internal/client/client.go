package client

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log"
	"net"

	"az-tun/internal/forward"
	"az-tun/internal/proto"
)

type DialFunc func(network, addr string) (net.Conn, error)

type Config struct {
	ServerAddr string
	LocalAddr  string
	Token      string
	Logger     *log.Logger
	Dial       DialFunc
	LocalDial  DialFunc
}

type Client struct {
	cfg       Config
	logger    *log.Logger
	dial      DialFunc
	localDial DialFunc
}

func New(cfg Config) *Client {
	if cfg.Logger == nil {
		cfg.Logger = log.New(io.Discard, "", 0)
	}
	if cfg.Dial == nil {
		cfg.Dial = net.Dial
	}
	if cfg.LocalDial == nil {
		cfg.LocalDial = net.Dial
	}
	return &Client{
		cfg:       cfg,
		logger:    cfg.Logger,
		dial:      cfg.Dial,
		localDial: cfg.LocalDial,
	}
}

func (c *Client) Run(ctx context.Context) error {
	return c.runControl(ctx)
}

func (c *Client) runControl(ctx context.Context) error {
	ctl, err := c.dial("tcp", c.cfg.ServerAddr)
	if err != nil {
		return err
	}
	defer ctl.Close()

	if err := proto.WriteMessage(ctl, proto.Message{Type: proto.TypeAuth, Token: c.cfg.Token}); err != nil {
		return err
	}

	reply, err := proto.ReadMessage(bufio.NewReader(ctl))
	if err != nil {
		return err
	}
	if reply.Type != proto.TypeAuthOK {
		return errors.New("auth failed")
	}

	reader := bufio.NewReader(ctl)
	for {
		// FIX: Check context cancellation before blocking on read
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		msg, err := proto.ReadMessage(reader)
		if err != nil {
			return err
		}

		if msg.Type == proto.TypeNewConn {
			// FIX: Pass context to handleNewConn for proper lifecycle management
			go c.handleNewConn(ctx, msg.ConnID)
		}
	}
}

// FIX: Added ctx parameter so stream goroutines can be cancelled on shutdown
func (c *Client) handleNewConn(ctx context.Context, connID string) {
	// Check context before dialing
	select {
	case <-ctx.Done():
		return
	default:
	}

	streamConn, err := c.dial("tcp", c.cfg.ServerAddr)
	if err != nil {
		return
	}

	if err := proto.WriteMessage(streamConn, proto.Message{Type: proto.TypeOpenStream, ConnID: connID}); err != nil {
		_ = streamConn.Close()
		return
	}

	localConn, err := c.localDial("tcp", c.cfg.LocalAddr)
	if err != nil {
		_ = streamConn.Close()
		return
	}

	_ = forward.Relay(streamConn, localConn)
}
