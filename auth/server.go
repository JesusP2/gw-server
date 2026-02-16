package main

import (
	"log"
	"net"

	"godswar-auth/store"
)

// ServerEntry describes one auth server row shown in the client server list.
type ServerEntry struct {
	Name string
	ID   byte
}

// Server is the auth TCP server.
type Server struct {
	listener   net.Listener
	store      store.Store
	sessions   *SessionManager
	serverList []ServerEntry
	gameHost   string
	gamePort   uint16
}

// NewServer creates a new auth server bound to the given address.
func NewServer(addr string, s store.Store, sessions *SessionManager, serverList []ServerEntry, gameHost string, gamePort uint16) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &Server{
		listener:   ln,
		store:      s,
		sessions:   sessions,
		serverList: serverList,
		gameHost:   gameHost,
		gamePort:   gamePort,
	}, nil
}

// Serve accepts connections in a loop. Blocks until the listener is closed.
func (s *Server) Serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return // listener closed
		}
		go s.handleConn(conn)
	}
}

// Close stops accepting new connections.
func (s *Server) Close() error {
	return s.listener.Close()
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	addr := conn.RemoteAddr().String()
	log.Printf("[AUTH] New connection from %s", addr)

	// TCP tuning
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.SetNoDelay(true)
		tc.SetReadBuffer(64 * 1024)
		tc.SetWriteBuffer(64 * 1024)
	}

	handler := &AuthHandler{
		conn:       conn,
		recvCipher: NewClientCipher(),
		sendCipher: NewClientCipher(),
		reader:     &PacketReader{},
		store:      s.store,
		sessions:   s.sessions,
		serverList: s.serverList,
		gameHost:   s.gameHost,
		gamePort:   s.gamePort,
	}

	if err := handler.Handle(); err != nil {
		log.Printf("[AUTH] %s error: %v", addr, err)
	} else {
		log.Printf("[AUTH] %s auth complete, redirected to game server", addr)
	}
}
