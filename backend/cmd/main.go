package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/internal/api"
	"github.com/Otavio-Emanoel/crypto-engine/internal/application/future"
	"github.com/Otavio-Emanoel/crypto-engine/internal/application/monitor"
	"github.com/Otavio-Emanoel/crypto-engine/internal/auth"
	"github.com/Otavio-Emanoel/crypto-engine/internal/config"
	"github.com/Otavio-Emanoel/crypto-engine/internal/realtime"
	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func startBackgroundProcessors(stopCh <-chan struct{}) {
	// Initialize fees & exchange integrations
	monitor.GetIntegrationManager()

	// Future Scanner REST loop (every 2s)
	go func() {
		future.ProcessFuture()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				future.ProcessFuture()
			}
		}
	}()

	// Spot x Spot Monitor REST loop (every 5s)
	go func() {
		monitor.ProcessSpotMonitor()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				monitor.ProcessSpotMonitor()
			}
		}
	}()
}

func main() {
	cfg := config.Load()
	pkg.SetLogLevel(cfg.LogLevel)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		pkg.LogE("Failed to connect to MongoDB: %v", err)
		os.Exit(1)
	}
	if err := mongoClient.Ping(ctx, nil); err != nil {
		pkg.LogE("MongoDB ping failed: %v", err)
		os.Exit(1)
	}
	pkg.LogI("Connected to MongoDB (%s)", cfg.MongoDB)

	db := mongoClient.Database(cfg.MongoDB)
	userRepo, err := auth.NewMongoRepository(ctx, db)
	if err != nil {
		pkg.LogE("Failed to initialize auth repository: %v", err)
		os.Exit(1)
	}

	authSvc := auth.NewService(userRepo, cfg.JWTSecret, cfg.JWTExpiresIn)

	pipeline := realtime.NewPipeline(realtime.Config{
		MinSpreadThreshold: cfg.MinSpreadThreshold,
		MaxTickAgeMs:       cfg.MaxTickAgeMs,
		BroadcastInterval:  cfg.BroadcastInterval,
	}, authSvc.ResolveUserIDFromRequest)
	go pipeline.Start()

	procStopCh := make(chan struct{})
	startBackgroundProcessors(procStopCh)

	mongoOK := func() bool {
		pingCtx, pingCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer pingCancel()
		return mongoClient.Ping(pingCtx, nil) == nil
	}

	handler := api.NewHandler(authSvc, pipeline, mongoOK)
	router := api.NewRouter(handler, authSvc, pipeline, cfg.CORSAllowedOrigins)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		pkg.LogI("HTTP & WebSocket server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			pkg.LogE("HTTP server error: %v", err)
			os.Exit(1)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	pkg.LogI("Shutting down crypto-engine gracefully...")
	close(procStopCh)
	pipeline.Stop()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	_ = mongoClient.Disconnect(shutdownCtx)
}
