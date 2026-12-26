// Package server runs bounded sequential-per-connection framed IPC sessions.
package server

import (
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

type Handler interface {
	Handle(context.Context, auth.Principal, protocol.Request) protocol.Response
}
type Authenticate func(context.Context, net.Conn) (auth.Principal, error)
type Server struct {
	listener        net.Listener
	handler         Handler
	authenticate    Authenticate
	limit           int
	idle, timeLimit time.Duration
	mu              sync.Mutex
	clients         map[net.Conn]bool
	cancel          context.CancelFunc
	done            chan struct{}
	wg              sync.WaitGroup
	err             error
	startOnce       sync.Once
	slots           chan struct{}
}

func New(l net.Listener, h Handler, a Authenticate) *Server {
	return &Server{listener: l, handler: h, authenticate: a, limit: 16, idle: 15 * time.Second, timeLimit: 5 * time.Second, clients: map[net.Conn]bool{}, done: make(chan struct{})}
}
func (s *Server) Start(ctx context.Context) {
	s.startOnce.Do(func() {
		run, cancel := context.WithCancel(ctx)
		s.mu.Lock()
		s.cancel = cancel
		s.mu.Unlock()
		s.slots = make(chan struct{}, s.limit)
		s.wg.Add(1)
		go s.accept(run)
		go func() {
			<-run.Done()
			s.listener.Close()
			s.mu.Lock()
			for c := range s.clients {
				c.Close()
			}
			s.mu.Unlock()
			s.wg.Wait()
			close(s.done)
		}()
	})
}

func (s *Server) accept(ctx context.Context) {
	defer s.wg.Done()
	for {
		select {
		case s.slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		c, e := s.listener.Accept()
		if e != nil {
			<-s.slots
			if ctx.Err() == nil {
				s.mu.Lock()
				s.err = e
				s.mu.Unlock()
				s.cancel()
			}
			return
		}
		s.mu.Lock()
		if ctx.Err() != nil {
			s.mu.Unlock()
			c.Close()
			<-s.slots
			continue
		}
		s.clients[c] = true
		s.wg.Add(1)
		s.mu.Unlock()
		go s.serve(ctx, c)
	}
}
func (s *Server) serve(ctx context.Context, c net.Conn) {
	defer s.wg.Done()
	defer func() { c.Close(); s.mu.Lock(); delete(s.clients, c); s.mu.Unlock(); <-s.slots }()
	seen := map[string]bool{}
	for i := 0; i < 256; i++ {
		c.SetDeadline(time.Now().Add(s.idle))
		b, e := protocol.ReadFrame(c)
		if e != nil {
			if errors.Is(e, protocol.ErrOversized) {
				protocol.WriteFrame(c, protocol.Failure("", "MESSAGE_TOO_LARGE", "Invalid frame length"))
			}
			return
		}
		run, cancel := context.WithTimeout(ctx, s.timeLimit)
		p, e := s.authenticate(run, c)
		if e != nil {
			cancel()
			if !errors.Is(e, auth.ErrFatal) {
				protocol.WriteFrame(c, protocol.Failure("", "UNAUTHORIZED", "Caller identity unavailable"))
			}
			return
		}
		req, parseError := protocol.Parse(b)
		var response protocol.Response
		if parseError != nil {
			response = protocol.Failure("", parseError.Code, parseError.Message)
		} else if seen[req.RequestID] {
			response = protocol.Failure(req.RequestID, "DUPLICATE_REQUEST", "Request ID already used on this connection")
		} else {
			seen[req.RequestID] = true
			if protocol.NetworkOperation(req.Operation) {
				cancel()
				run, cancel = context.WithTimeout(ctx, 100*time.Second)
			} else if req.Operation == "safesearch.verify" {
				cancel()
				run, cancel = context.WithTimeout(ctx, 15*time.Second)
			}
			response = s.handler.Handle(run, p, req)
		}
		cancel()
		c.SetWriteDeadline(time.Now().Add(s.timeLimit))
		if protocol.WriteFrame(c, response) != nil {
			return
		}
	}
}
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-s.done:
		return s.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *Server) Done() <-chan struct{} { return s.done }
func (s *Server) Err() error            { s.mu.Lock(); defer s.mu.Unlock(); return s.err }
