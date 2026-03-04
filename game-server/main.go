package main

import (
	"context"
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
	clientRoot := flag.String("client-root", "../..", "Game client root path containing Localization/ for static world import")
	noCharFaction := flag.Int("no-char-faction", 0, "Faction byte used by no-character AUTH_PLAYER_INFO (0=Sparta, 1=Athens)")
	idleTimeoutSec := flag.Int("idle-timeout-sec", 300, "World-loop idle timeout in seconds")
	flag.Parse()

	log.SetFlags(log.Ltime | log.Lmicroseconds)

	st, err := store.NewSQLiteStore(*dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer st.Close()

	worldSummary, err := st.EnsureWorldStaticData(context.Background(), *clientRoot)
	if err != nil {
		log.Fatalf("Failed to import world static data from %q: %v", *clientRoot, err)
	}

	faction := byte(1)
	if *noCharFaction == 0 {
		faction = 0
	}

	opts := HandlerOptions{
		NoCharFaction: faction,
		IdleTimeout:   time.Duration(*idleTimeoutSec) * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", *listen, *port)
	srv, err := NewServer(addr, st, opts)
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", addr, err)
	}

	fmt.Println("==============================================")
	fmt.Println("  GodsWar Origin - Local Game Server")
	fmt.Println("==============================================")
	fmt.Printf("  Listen:         %s\n", addr)
	fmt.Printf("  DB:             %s\n", *dbPath)
	fmt.Printf("  Client Root:    %s\n", *clientRoot)
	fmt.Printf("  Bootstrap:      DB-authoritative\n")
	fmt.Printf("  Mode:           auto character routing (no-char faction=%d)\n", opts.NoCharFaction)
	fmt.Printf("  Idle Timeout:   %s\n", opts.IdleTimeout)
	fmt.Printf("  World Static:   maps=%d npc_templates=%d npc_spawns=%d mob_templates=%d mob_spawns=%d\n",
		worldSummary.Maps, worldSummary.NPCTemplates, worldSummary.NPCSpawns, worldSummary.MobTemplates, worldSummary.MobSpawns)
	fmt.Println("==============================================")
	log.Printf("Game server listening on %s", addr)

	go srv.Serve()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh

	log.Printf("Received %v, shutting down...", sig)
	srv.Close()
}
