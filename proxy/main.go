package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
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
	exportJSON := flag.String("export-json", "", "Read a .gwpk file and emit structured JSON")
	exportRawJSON := flag.String("export-raw-json", "", "Read a .gwraw file and emit structured JSON")
	timeline := flag.String("timeline", "", "Read a .gwpk file and emit reduced gameplay-event timeline JSON")
	catalog := flag.String("catalog", "", "Read a .gwpk file and emit protocol catalog JSON with confidence tags")
	jsonOut := flag.String("json-out", "", "When used with -export-json/-export-raw-json/-timeline/-catalog, write output to this file")
	analyze := flag.String("analyze", "", "Analyze one .gwpk capture and print a one-shot session report")
	analyzeLog := flag.String("analyze-log", "", "Optional proxy log path used by -analyze to include resync-drop totals")
	debugRekey := flag.Bool("debug-rekey", false, "Enable verbose rekey payload/candidate logging")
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
	if *exportJSON != "" {
		payload, err := exportCaptureJSON(*exportJSON)
		if err != nil {
			log.Fatalf("export json: %v", err)
		}
		if err := writeJSONOutput(payload, *jsonOut); err != nil {
			log.Fatalf("write export json: %v", err)
		}
		return
	}
	if *exportRawJSON != "" {
		payload, err := exportRawCaptureJSON(*exportRawJSON)
		if err != nil {
			log.Fatalf("export raw json: %v", err)
		}
		if err := writeJSONOutput(payload, *jsonOut); err != nil {
			log.Fatalf("write raw export json: %v", err)
		}
		return
	}
	if *timeline != "" {
		payload, err := exportTimelineJSON(*timeline)
		if err != nil {
			log.Fatalf("export timeline: %v", err)
		}
		if err := writeJSONOutput(payload, *jsonOut); err != nil {
			log.Fatalf("write timeline json: %v", err)
		}
		return
	}
	if *catalog != "" {
		payload, err := exportProtocolCatalogJSON(*catalog)
		if err != nil {
			log.Fatalf("export catalog: %v", err)
		}
		if err := writeJSONOutput(payload, *jsonOut); err != nil {
			log.Fatalf("write catalog json: %v", err)
		}
		return
	}
	if *analyze != "" {
		report, err := analyzeCapture(*analyze, *analyzeLog)
		if err != nil {
			log.Fatalf("analyze: %v", err)
		}
		payload, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			log.Fatalf("marshal analyze report: %v", err)
		}
		fmt.Println(string(payload))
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
	debugRekeyLogging = *debugRekey

	remoteMode := !isLoopbackEndpoint(authBackend) || !isLoopbackEndpoint(loginRemote) || !isLoopbackEndpoint(gameRemote)
	if remoteMode && *rawCapture == "" {
		*rawCapture = autoRawCapturePath(*capture)
		log.Printf("Remote backend detected; auto-enabling raw capture: %s", *rawCapture)
	}
	startTime := time.Now()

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
	if debugRekeyLogging {
		fmt.Println("  Rekey Debug: enabled")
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
	durationSec := time.Since(startTime).Seconds()
	if durationSec <= 0 {
		durationSec = 0.001
	}
	unknown := unknownMsgCount.Load()
	c2s := bytesC2S.Load()
	s2c := bytesS2C.Load()
	resyncDrops := resyncDropTotal.Load()
	unknownRate := 0.0
	if totalPkts > 0 {
		unknownRate = float64(unknown) * 100 / float64(totalPkts)
	}

	log.Printf("Stats: packets=%d bytes=%d (%.1f MB) unknown=%d (%.2f%%) resync_drops=%d",
		totalPkts, totalBytes, float64(totalBytes)/1024/1024, unknown, unknownRate, resyncDrops)
	log.Printf("Throughput: C->S %.1f KB/s, S->C %.1f KB/s",
		(float64(c2s)/durationSec)/1024, (float64(s2c)/durationSec)/1024)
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

func isLoopbackEndpoint(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	host = strings.ToLower(strings.TrimSpace(host))
	host = strings.Trim(host, "[]")
	switch host {
	case "", "localhost", "127.0.0.1", "0.0.0.0", "::1":
		return true
	default:
		return strings.HasPrefix(host, "127.")
	}
}

func autoRawCapturePath(capturePath string) string {
	if capturePath != "" {
		ext := filepath.Ext(capturePath)
		if strings.EqualFold(ext, ".gwpk") {
			return strings.TrimSuffix(capturePath, ext) + ".gwraw"
		}
		return capturePath + ".gwraw"
	}
	return fmt.Sprintf("raw_%s.gwraw", time.Now().Format("20060102_150405"))
}
