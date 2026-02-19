package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ztna-system/controller/auth"
	"github.com/ztna-system/controller/config"
	"github.com/ztna-system/controller/db"
	"github.com/ztna-system/controller/server"
	pb "github.com/ztna-system/proto"
	cpb "github.com/ztna-system/proto/controlplane"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
)

const Version = "0.1.0"

func main() {
	// Parse command-line flags
	var (
		configPath  = flag.String("config", "config.yaml", "Path to configuration file")
		showVersion = flag.Bool("version", false, "Show version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("ZTNA Controller v%s\n", Version)
		os.Exit(0)
	}

	log.Printf("========================================")
	log.Printf("ZTNA Controller v%s", Version)
	log.Printf("========================================")
	log.Println()

	// Load configuration
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Printf("⚠️  Failed to load config, using defaults: %v", err)
		cfg = config.DefaultConfig()
	}

	log.Printf("Configuration loaded:")
	log.Printf("  - Server address: %s", cfg.Server.Address)
	log.Printf("  - Database path: %s", cfg.Database.Path)
	log.Println()

	// Initialize database
	log.Println("Step 1: Initializing database...")
	database, err := db.NewDatabase(cfg.Database.Path)
	if err != nil {
		log.Fatalf("✗ Failed to initialize database: %v", err)
	}
	defer database.Close()
	log.Println("✓ Database initialized")
	log.Println()

	// Load mTLS credentials
	log.Println("Step 2: Loading mTLS credentials...")
	tlsCreds, err := auth.LoadServerCredentials(&auth.MTLSConfig{
		CACertPath:     cfg.Server.MTLSConfig.CACert,
		ServerCertPath: cfg.Server.MTLSConfig.ServerCert,
		ServerKeyPath:  cfg.Server.MTLSConfig.ServerKey,
	})
	if err != nil {
		log.Fatalf("✗ Failed to load mTLS credentials: %v", err)
	}
	log.Println()

	// Create gRPC server with keepalive
	log.Println("Step 3: Starting gRPC server...")
	grpcServer := grpc.NewServer(
		grpc.Creds(tlsCreds),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			Time:    30 * time.Second, // Send keepalive ping every 30s
			Timeout: 10 * time.Second, // Wait 10s for keepalive ack
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             15 * time.Second, // Min time between pings
			PermitWithoutStream: true,             // Allow pings without active streams
		}),
	)

	// Create and register ZTNA service
	ztnaServer := server.NewZTNAServer(database)
	pb.RegisterZTNAServiceServer(grpcServer, ztnaServer)

	// Create and register Connector control-plane service
	connectorRegistry := server.NewConnectorRegistry()
	scanStore := server.NewScanStore()
	controlServer := server.NewConnectorControlServer(connectorRegistry, database)
	cpb.RegisterControlPlaneServer(grpcServer, controlServer)

	// Start listening
	listener, err := net.Listen("tcp", cfg.Server.Address)
	if err != nil {
		log.Fatalf("✗ Failed to listen on %s: %v", cfg.Server.Address, err)
	}

	log.Printf("✓ gRPC server listening on %s", cfg.Server.Address)
	log.Println()

	// Start HTTP API for Controller UI and automation commands
	log.Println("Step 4: Starting HTTP API for Controller UI...")
	var enrollmentSigner *server.EnrollmentSigner
	enrollmentToken := os.Getenv("ZTNA_ENROLL_TOKEN")
	enrollmentSigner, err = server.NewEnrollmentSigner(
		cfg.Server.MTLSConfig.CACert,
		cfg.Server.MTLSConfig.CAKey,
		enrollmentToken,
	)
	if err != nil {
		log.Printf("⚠️  Enrollment signer disabled: %v", err)
		log.Printf("    Configure server.mtls.ca_key in config.yaml to enable automatic enrollment")
	} else {
		log.Println("✓ Enrollment API enabled at /api/enroll")
	}

	httpServer := server.NewHTTPServer(
		database,
		ztnaServer.GetStreamManager(),
		connectorRegistry,
		scanStore,
		enrollmentSigner,
		"8080",
	)
	go func() {
		if err := httpServer.Start(); err != nil {
			log.Printf("✗ HTTP API error: %v", err)
		}
	}()
	log.Println()

	log.Println("========================================")
	log.Println("Controller is running")
	log.Println("========================================")
	log.Println("  - Agents can now connect (gRPC :50051)")
	log.Println("  - Controller UI/automation can send commands (HTTP :8080)")
	log.Println()

	// Start background tasks
	go startBackgroundTasks(database, ztnaServer)

	// Start server in goroutine
	go func() {
		if err := grpcServer.Serve(listener); err != nil {
			log.Fatalf("✗ gRPC server error: %v", err)
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	<-sigChan
	log.Println()
	log.Println("========================================")
	log.Println("Shutting down gracefully...")
	log.Println("========================================")

	// Graceful shutdown
	grpcServer.GracefulStop()
	log.Println("✓ gRPC server stopped")

	database.Close()
	log.Println("✓ Database closed")

	log.Println("✓ Controller stopped")
}

// startBackgroundTasks starts background maintenance tasks
func startBackgroundTasks(database *db.Database, ztnaServer *server.ZTNAServer) {
	// Task 1: Mark stale agents as offline
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			count, err := database.MarkStaleAgentsOffline(2 * time.Minute)
			if err != nil {
				log.Printf("⚠️  Failed to mark stale agents offline: %v", err)
			} else if count > 0 {
				log.Printf("⚠️  Marked %d agents as offline (no heartbeat)", count)
			}
		}
	}()

	// Task 2: Mark timed-out commands
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			count, err := database.MarkCommandTimeout(30 * time.Second)
			if err != nil {
				log.Printf("⚠️  Failed to mark timed-out commands: %v", err)
			} else if count > 0 {
				log.Printf("⚠️  Marked %d commands as timed out", count)
			}
		}
	}()

	// Task 3: Log connection stats
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			streamMgr := ztnaServer.GetStreamManager()
			connectedCount := streamMgr.GetConnectedCount()
			log.Printf("📊 Status: %d agents connected", connectedCount)
		}
	}()

	// Task 4: Mark stale connectors as offline
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()

		for range ticker.C {
			count, err := database.MarkStaleConnectorsOffline(2 * time.Minute)
			if err != nil {
				log.Printf("⚠️  Failed to mark stale connectors offline: %v", err)
			} else if count > 0 {
				log.Printf("⚠️  Marked %d connectors as offline (no heartbeat)", count)
			}
		}
	}()
}
