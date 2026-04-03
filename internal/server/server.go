package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"az-tun/internal/forward"
	"az-tun/internal/proto"
)

type Config struct {
	ControlAddr       string
	PublicAddr        string
	Token             string
	Logger            *log.Logger
	StreamOpenTimeout time.Duration
}

type session struct {
	conn net.Conn
	mu   sync.Mutex
}

type pendingConn struct {
	public net.Conn
	ready  chan net.Conn
}

type Server struct {
	cfg        Config
	logger     *log.Logger
	nextID     uint64
	mu         sync.Mutex
	active     *session
	pending    map[string]*pendingConn
	controlLn  net.Listener
	publicLn   net.Listener
}

func New(cfg Config) *Server {
	if cfg.StreamOpenTimeout == 0 {
		cfg.StreamOpenTimeout = 5 * time.Second
	}
	if cfg.Logger == nil {
		cfg.Logger = log.New(io.Discard, "", 0)
	}
	return &Server{
		cfg:     cfg,
		logger:  cfg.Logger,
		pending: make(map[string]*pendingConn),
	}
}

func (s *Server) Serve(ctx context.Context) error {
	var err error
	s.controlLn, err = net.Listen("tcp", s.cfg.ControlAddr)
	if err != nil {
		return err
	}
	s.publicLn, err = net.Listen("tcp", s.cfg.PublicAddr)
	if err != nil {
		_ = s.controlLn.Close()
		return err
	}

	go func() {
		<-ctx.Done()
		_ = s.controlLn.Close()
		_ = s.publicLn.Close()
	}()

	go s.acceptControl(ctx)
	go s.acceptPublic()

	<-ctx.Done()
	s.closeActiveSession()
	return ctx.Err()
}

func (s *Server) acceptControl(ctx context.Context) {
	for {
		conn, err := s.controlLn.Accept()
		if err != nil {
			return
		}
		go s.handleIncomingControlConn(ctx, conn)
	}
}

func (s *Server) acceptPublic() {
	for {
		conn, err := s.publicLn.Accept()
		if err != nil {
			return
		}
		go s.handlePublicConn(conn)
	}
}

func (s *Server) handleIncomingControlConn(ctx context.Context, conn net.Conn) {
	// FIX: Create bufio.Reader once and reuse it for all reads on this connection
	reader := bufio.NewReader(conn)
	msg, err := proto.ReadMessage(reader)
	if err != nil {
		_ = conn.Close()
		return
	}

	switch msg.Type {
	case proto.TypeAuth:
		_ = s.handleControlAuth(ctx, conn, msg, reader)
	case proto.TypeOpenStream:
		_ = s.attachStream(msg.ConnID, conn)
	default:
		_ = conn.Close()
	}
}

func (s *Server) handleControlConn(ctx context.Context, conn net.Conn) error {
	// FIX: Create bufio.Reader once and pass it through
	reader := bufio.NewReader(conn)
	msg, err := proto.ReadMessage(reader)
	if err != nil {
		return err
	}
	if msg.Type != proto.TypeAuth {
		return errors.New("expected auth message")
	}
	return s.handleControlAuth(ctx, conn, msg, reader)
}

// FIX: Added reader parameter to avoid recreating bufio.Reader
func (s *Server) handleControlAuth(ctx context.Context, conn net.Conn, msg proto.Message, reader *bufio.Reader) error {
	if msg.Token != s.cfg.Token || !s.claimSession(conn) {
		_ = proto.WriteMessage(conn, proto.Message{Type: proto.TypeAuthError})
		_ = conn.Close()
		return errors.New("auth rejected")
	}

	if err := proto.WriteMessage(conn, proto.Message{Type: proto.TypeAuthOK}); err != nil {
		s.releaseSession(conn)
		_ = conn.Close()
		return err
	}

	// FIX: Use select so we don't block indefinitely if context is already cancelled
	select {
	case <-ctx.Done():
		s.releaseSession(conn)
		_ = conn.Close()
		return nil
	}
}

func (s *Server) handlePublicConn(conn net.Conn) {
	current := s.currentSession()
	if current == nil {
		_ = conn.Close()
		return
	}

	connID := s.nextConnID()
	pending := &pendingConn{public: conn, ready: make(chan net.Conn, 1)}
	s.storePending(connID, pending)
	defer s.deletePending(connID)

	current.mu.Lock()
	err := proto.WriteMessage(current.conn, proto.Message{Type: proto.TypeNewConn, ConnID: connID})
	current.mu.Unlock()
	if err != nil {
		_ = conn.Close()
		return
	}

	select {
	case dataConn := <-pending.ready:
		_ = forward.Relay(conn, dataConn)
	case <-time.After(s.cfg.StreamOpenTimeout):
		_ = conn.Close()
	}
}

func (s *Server) attachStream(connID string, dataConn net.Conn) error {
	s.mu.Lock()
	pending, ok := s.pending[connID]
	s.mu.Unlock()
	if !ok {
		_ = dataConn.Close()
		return errors.New("unknown conn id")
	}

	pending.ready <- dataConn
	return nil
}

func (s *Server) claimSession(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil {
		return false
	}
	s.active = &session{conn: conn}
	return true
}

func (s *Server) releaseSession(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil && s.active.conn == conn {
		s.active = nil
	}
}

func (s *Server) currentSession() *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

func (s *Server) closeActiveSession() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active != nil {
		_ = s.active.conn.Close()
		s.active = nil
	}
}

func (s *Server) storePending(connID string, pending *pendingConn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[connID] = pending
}

func (s *Server) deletePending(connID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pending, connID)
}

func (s *Server) nextConnID() string {
	id := atomic.AddUint64(&s.nextID, 1)
	return fmt.Sprintf("c%d", id)
}
