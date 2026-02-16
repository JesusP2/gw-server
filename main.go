package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"godswar-auth/store"
)

func main() {
	listen := flag.String("listen", "0.0.0.0", "Listen address")
	port := flag.Int("port", 15999, "Auth server port")
	dbPath := flag.String("db", "godswar.db", "SQLite database path")
	gameHost := flag.String("game-host", "127.1.1.110", "Game server IP sent in redirect")
	gamePort := flag.Int("game-port", 13333, "Game server port sent in redirect")
	serverName := flag.String("server-name", "Origin", "Server name shown to client")
	serversSpec := flag.String("servers", "", `Comma-separated server list as "id:name" (example: "1:Origin,2:Olympus,3:Tartarus")`)
	flag.Parse()

	log.SetFlags(log.Ltime | log.Lmicroseconds)

	serverList, err := parseServerList(*serversSpec, *serverName)
	if err != nil {
		log.Fatalf("Invalid -servers value: %v", err)
	}

	fmt.Println("==============================================")
	fmt.Println("  GodsWar Origin - Auth Server")
	fmt.Println("==============================================")
	fmt.Printf("  Listen:  %s:%d\n", *listen, *port)
	fmt.Printf("  DB:      %s\n", *dbPath)
	fmt.Printf("  Game:    %s:%d\n", *gameHost, *gamePort)
	fmt.Printf("  Servers: %s\n", formatServerList(serverList))
	fmt.Println("==============================================")

	// Open database
	db, err := store.NewSQLiteStore(*dbPath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()
	log.Printf("Database opened: %s", *dbPath)

	// Session manager
	sessions := NewSessionManager()

	// Start auth server
	addr := fmt.Sprintf("%s:%d", *listen, *port)
	srv, err := NewServer(addr, db, sessions, serverList, *gameHost, uint16(*gamePort))
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", addr, err)
	}
	log.Printf("Auth server listening on %s", addr)

	go srv.Serve()

	// Graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh

	log.Printf("Received %v, shutting down...", sig)
	srv.Close()
}
