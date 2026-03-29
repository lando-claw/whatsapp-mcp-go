package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"whatsapp-mcp-go/internal/mcp"
	"whatsapp-mcp-go/internal/whatsapp"
)

var waClient *whatsapp.Client

type stringSlice []string

func (s *stringSlice) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSlice) Set(value string) error {
	*s = append(*s, value)
	return nil
}

func main() {
	dbPath := flag.String("db", "", "Path to SQLite database (default: ~/whatsapp-mcp/whatsapp.db)")
	httpPort := flag.Int("http", 8080, "HTTP port for health checks and message retrieval")
inboxPath := flag.String("inbox", "", "Path to inbox file for Lando (Option 3)")
	var webhookFlags stringSlice
	flag.Var(&webhookFlags, "webhook", "Webhook URL to POST message details to (can be specified multiple times)")
	flag.Parse()

	if *dbPath == "" {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to get home directory: %v\n", err)
			os.Exit(1)
		}
		*dbPath = filepath.Join(homeDir, "whatsapp-mcp", "whatsapp.db")
	}

	// Webhook URLs collection
	webhookURLs := []string{}
	webhookURLs = append(webhookURLs, webhookFlags...)

	// Env var webhooks
	if envWebhooks := os.Getenv("WHATSAPP_WEBHOOK_URLS"); envWebhooks != "" {
		urls := strings.Split(envWebhooks, ",")
		for _, url := range urls {
			trimmed := strings.TrimSpace(url)
			if trimmed != "" {
				webhookURLs = append(webhookURLs, trimmed)
			}
		}
	}

	// Ensure directory exists
	dir := filepath.Dir(*dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create database directory: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("[WA-MCP] Using database: %s\n", *dbPath)
	if len(webhookURLs) > 0 {
		fmt.Printf("[WA-MCP] Configured webhooks: %v\n", webhookURLs)
	}

	// Create WhatsApp client
	var err error
	waClient, err = whatsapp.NewClient(*dbPath, webhookURLs, *inboxPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create WhatsApp client: %v\n", err)
		os.Exit(1)
	}

	// Set up event handler
	waClient.WAClient.AddEventHandler(waClient.EventHandler)

	// Connect to WhatsApp
	fmt.Println("[WA-MCP] Connecting to WhatsApp...")
	if err := waClient.Connect(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("[WA-MCP] Connected! Starting servers...")

	// Start HTTP server for health checks and message retrieval
	go startHTTPServer(*httpPort)

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\n[WA-MCP] Shutting down...")
		waClient.Disconnect()
		os.Exit(0)
	}()

	// Check if stdin is available (MCP mode) or run HTTP-only
	if isTerminal() {
		fmt.Println("[WA-MCP] Running in HTTP-only mode (no stdin)")
		// Block forever
		select {}
	} else {
		// Serve via stdio (for MCP clients)
		mcpServer := mcp.NewMCPServer(waClient)
		if err := mcpServer.ServeStdio(); err != nil {
			fmt.Fprintf(os.Stderr, "MCP server error: %v\n", err)
			os.Exit(1)
		}
	}
}

func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return true
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func startHTTPServer(port int) {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "healthy",
			"connected": waClient.WAClient.IsConnected(),
		})
	})

	http.HandleFunc("/chats", func(w http.ResponseWriter, r *http.Request) {
		result, _ := waClient.ListChats(r.Context(), 50)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(result))
	})

	http.HandleFunc("/messages", func(w http.ResponseWriter, r *http.Request) {
		jid := r.URL.Query().Get("jid")
		if jid == "" {
			http.Error(w, "jid parameter required", 400)
			return
		}
		result, _ := waClient.GetMessages(r.Context(), jid, 100)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(result))
	})

	fmt.Printf("[WA-MCP] HTTP server on :%d\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), nil); err != nil {
		fmt.Fprintf(os.Stderr, "HTTP server error: %v\n", err)
	}
}
