package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

func main() {
	remote := flag.String("remote", "gnet.sush1.xyz", "Remote game server hostname")
	authPort := flag.Int("auth-port", 5999, "Auth/server-list port")
	loginPort := flag.Int("login-port", 1333, "Login server port")
	gamePort := flag.Int("game-port", 13333, "Game server port")
	authRemote := flag.String("auth-remote", "", "Override auth backend (e.g. localhost:15999). If empty, uses -remote")
	loginRemoteOverride := flag.String("login-remote", "", "Override login backend (e.g. localhost:1333). If empty, uses -remote")
	gameRemoteOverride := flag.String("game-remote", "", "Override game backend (e.g. localhost:13333). If empty, uses -remote")
	listen := flag.String("listen", "0.0.0.0", "Listen address")
	capture := flag.String("capture", "", "Record packets to binary capture file (.gwpk)")
	rawCapture := flag.String("raw-capture", "", "Record raw encrypted TCP chunks to binary capture file (.gwraw)")
	dump := flag.String("dump", "", "Read and display a capture file, then exit")
	dumpRaw := flag.String("dump-raw", "", "Read and display a raw chunk capture file, then exit")
	dumpFull := flag.Bool("full", false, "In dump mode, show full hex payload for every packet")
	flag.Parse()

	// Dump mode: read a capture file and exit
	if *dump != "" {
		dumpCapture(*dump, *dumpFull)
		return
	}
	if *dumpRaw != "" {
		dumpRawCapture(*dumpRaw, *dumpFull)
		return
	}

	authBackend := fmt.Sprintf("%s:%d", *remote, *authPort)
	if *authRemote != "" {
		authBackend = *authRemote
	}
	loginRemote := fmt.Sprintf("%s:%d", *remote, *loginPort)
	if *loginRemoteOverride != "" {
		loginRemote = *loginRemoteOverride
	}
	gameRemote := fmt.Sprintf("%s:%d", *remote, *gamePort)
	if *gameRemoteOverride != "" {
		gameRemote = *gameRemoteOverride
	}
	authListen := fmt.Sprintf("%s:%d", *listen, *authPort)
	loginListen := fmt.Sprintf("%s:%d", *listen, *loginPort)
	gameListen := fmt.Sprintf("%s:%d", *listen, *gamePort)

	if wouldSelfLoop(authListen, authBackend) {
		log.Fatalf("Invalid AUTH routing: %s -> %s would proxy to itself", authListen, authBackend)
	}
	if wouldSelfLoop(loginListen, loginRemote) {
		log.Fatalf("Invalid LOGIN routing: %s -> %s would proxy to itself", loginListen, loginRemote)
	}
	if wouldSelfLoop(gameListen, gameRemote) {
		log.Fatalf("Invalid GAME routing: %s -> %s would proxy to itself. Use a different backend port, e.g. -game-remote localhost:31333", gameListen, gameRemote)
	}

	log.SetFlags(log.Ltime | log.Lmicroseconds)

	fmt.Println("==============================================")
	fmt.Println("  GodsWar Origin - MITM Packet Logger")
	fmt.Println("==============================================")
	fmt.Printf("  Auth:  %s -> %s\n", authListen, authBackend)
	fmt.Printf("  Login: %s -> %s\n", loginListen, loginRemote)
	fmt.Printf("  Game:  %s -> %s\n", gameListen, gameRemote)
	if *capture != "" {
		fmt.Printf("  Capture: %s\n", *capture)
	}
	if *rawCapture != "" {
		fmt.Printf("  Raw Capture: %s\n", *rawCapture)
	}
	fmt.Println("==============================================")

	// Create recorder if capture file requested
	if *capture != "" {
		rec, err := NewRecorder(*capture)
		if err != nil {
			log.Fatalf("Failed to create capture file: %v", err)
		}
		globalRecorder = rec
		log.Printf("Recording packets to %s", *capture)
	}
	if *rawCapture != "" {
		rawRec, err := NewRawRecorder(*rawCapture)
		if err != nil {
			log.Fatalf("Failed to create raw capture file: %v", err)
		}
		globalRawRecorder = rawRec
		log.Printf("Recording raw chunks to %s", *rawCapture)
	}

	// Start all listeners
	type portConfig struct {
		addr     string
		remote   string
		connType string
	}
	ports := []portConfig{
		{authListen, authBackend, "AUTH"},
		{loginListen, loginRemote, "LOGIN"},
		{gameListen, gameRemote, "GAME"},
	}

	var listeners []net.Listener
	var wg sync.WaitGroup

	for _, p := range ports {
		ln, err := net.Listen("tcp", p.addr)
		if err != nil {
			log.Fatalf("Failed to listen on %s: %v", p.addr, err)
		}
		listeners = append(listeners, ln)
		log.Printf("Listening on %s (%s)", p.addr, p.connType)

		wg.Add(1)
		go func(listener net.Listener, remote string, connType string) {
			defer wg.Done()
			acceptLoop(listener, remote, connType)
		}(ln, p.remote, p.connType)
	}

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh

	log.Printf("Received %v, shutting down...", sig)
	for _, ln := range listeners {
		ln.Close()
	}

	if globalRecorder != nil {
		globalRecorder.Close()
	}
	if globalRawRecorder != nil {
		globalRawRecorder.Close()
	}

	totalBytes := bytesTotal.Load()
	totalPkts := packetCount.Load()
	log.Printf("Stats: %d packets logged, %d bytes proxied (%.1f MB)",
		totalPkts, totalBytes, float64(totalBytes)/1024/1024)
}

func acceptLoop(listener net.Listener, remoteAddr string, connType string) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			// Listener was closed (shutdown)
			return
		}
		go handleConnection(conn, remoteAddr, connType)
	}
}

func wouldSelfLoop(listenAddr, remoteAddr string) bool {
	_, listenPort, err1 := net.SplitHostPort(listenAddr)
	remoteHost, remotePort, err2 := net.SplitHostPort(remoteAddr)
	if err1 != nil || err2 != nil {
		return false
	}
	if listenPort != remotePort {
		return false
	}

	if p, err := strconv.Atoi(listenPort); err != nil || p <= 0 {
		return false
	}

	host := strings.ToLower(strings.TrimSpace(remoteHost))
	host = strings.Trim(host, "[]")
	switch host {
	case "", "localhost", "127.0.0.1", "0.0.0.0", "::1":
		return true
	default:
		return strings.HasPrefix(host, "127.")
	}
}
