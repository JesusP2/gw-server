package main

import (
	"log"
	"net"

	"godswar-game/store"
)

// Server accepts client connections for the game-world entry flow.
type Server struct {
	listener net.Listener
	store    store.Store
	script   *StartupScript
	opts     HandlerOptions
}

func NewServer(addr string, st store.Store, script *StartupScript, opts HandlerOptions) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &Server{listener: ln, store: st, script: script, opts: opts}, nil
}

func (s *Server) Serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handleConn(conn)
	}
}

func (s *Server) Close() error {
	return s.listener.Close()
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	addr := conn.RemoteAddr().String()
	log.Printf("[GAME] New connection from %s", addr)

	if tc, ok := conn.(*net.TCPConn); ok {
		tc.SetNoDelay(true)
		tc.SetReadBuffer(256 * 1024)
		tc.SetWriteBuffer(256 * 1024)
	}

	h := &GameHandler{
		conn:       conn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      s.store,
		script:     s.script,
		opts:       s.opts,
	}

	if err := h.Handle(); err != nil {
		log.Printf("[GAME] %s error: %v", addr, err)
	} else {
		log.Printf("[GAME] %s session finished", addr)
	}
}
