package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"godswar-game/store"
)

func main() {
	listen := flag.String("listen", "0.0.0.0", "Listen address")
	port := flag.Int("port", 31333, "Game server port")
	dbPath := flag.String("db", "../auth/godswar.db", "SQLite database path shared with auth server")
	startupCapture := flag.String("startup-capture", "", "Path to proxy .gwpk capture file used for startup replay")
	preLimit := flag.Int("pre-limit", 0, "If >0, send only first N pre-0x2716 script packets")
	postLimit := flag.Int("post-limit", 0, "If >0, send only first N post-0x2716 script packets")
	sendDelayMS := flag.Int("send-delay-ms", 0, "If >0, delay this many ms between replay packets")
	noCharMode := flag.Bool("no-char-mode", false, "Patch AUTH_PLAYER_INFO into no-character form and keep connection open for packet discovery")
	noCharFaction := flag.Int("no-char-faction", 0, "Faction byte used by no-character AUTH_PLAYER_INFO (0=Sparta, 1=Athens)")
	dumpBytes := flag.Int("dump-bytes", 0, "If >0, hex-dump up to this many bytes for selected inbound packets")
	discoverSendPost := flag.Bool("discover-send-post", false, "In no-char-mode, replay post-0x2716 packets after receiving AUTH_GAME_TOKEN")
	flag.Parse()

	log.SetFlags(log.Ltime | log.Lmicroseconds)

	st, err := store.NewSQLiteStore(*dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer st.Close()

	script := &StartupScript{}
	if *startupCapture != "" {
		script, err = LoadStartupScript(*startupCapture)
		if err != nil {
			log.Fatalf("Failed to load startup capture: %v", err)
		}
	}

	faction := byte(1)
	if *noCharFaction == 0 {
		faction = 0
	}

	opts := HandlerOptions{
		PreLimit:         *preLimit,
		PostLimit:        *postLimit,
		SendDelay:        time.Duration(*sendDelayMS) * time.Millisecond,
		NoCharMode:       *noCharMode,
		NoCharFaction:    faction,
		DumpPayloadBytes: *dumpBytes,
		DiscoverSendPost: *discoverSendPost,
	}

	addr := fmt.Sprintf("%s:%d", *listen, *port)
	srv, err := NewServer(addr, st, script, opts)
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", addr, err)
	}

	fmt.Println("==============================================")
	fmt.Println("  GodsWar Origin - Local Game Server")
	fmt.Println("==============================================")
	fmt.Printf("  Listen:         %s\n", addr)
	fmt.Printf("  DB:             %s\n", *dbPath)
	if *startupCapture == "" {
		fmt.Printf("  Startup Replay: disabled\n")
	} else {
		fmt.Printf("  Startup Replay: %s\n", *startupCapture)
	}
	fmt.Printf("  Script Packets: pre-0x2716=%d post-0x2716=%d\n", len(script.PreToken), len(script.PostToken))
	if opts.PreLimit > 0 || opts.PostLimit > 0 || opts.SendDelay > 0 {
		fmt.Printf("  Replay Opts:    pre-limit=%d post-limit=%d delay=%s\n", opts.PreLimit, opts.PostLimit, opts.SendDelay)
	}
	if opts.NoCharMode {
		fmt.Printf("  Mode:           no-char discovery (faction=%d, post-on-2716=%t, dump-bytes=%d)\n",
			opts.NoCharFaction, opts.DiscoverSendPost, opts.DumpPayloadBytes)
	} else if opts.DumpPayloadBytes > 0 {
		fmt.Printf("  Dump Bytes:     %d\n", opts.DumpPayloadBytes)
	}
	fmt.Println("==============================================")
	log.Printf("Game server listening on %s", addr)

	go srv.Serve()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh

	log.Printf("Received %v, shutting down...", sig)
	srv.Close()
}
