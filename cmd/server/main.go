package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JiffyCRM/record/internal/audit"
	"github.com/JiffyCRM/record/internal/config"
	"github.com/JiffyCRM/record/internal/entityclient"
	"github.com/JiffyCRM/record/internal/permission"
	"github.com/JiffyCRM/record/internal/server"
	"github.com/JiffyCRM/record/internal/service"
	"github.com/JiffyCRM/record/internal/store"
)

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println("record-service v0.1.0")
		return
	}

	if err := run(); err != nil {
		slog.Error("record server failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	startupCtx, cancelStartup := context.WithTimeout(ctx, 10*time.Second)
	defer cancelStartup()
	if err := pool.Ping(startupCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	permClient, err := permission.New(cfg.MembershipAddr)
	if err != nil {
		return err
	}
	defer func() {
		_ = permClient.Close()
	}()

	entityClient, err := entityclient.New(cfg.EntityAddr)
	if err != nil {
		return err
	}
	defer func() {
		_ = entityClient.Close()
	}()

	auditClient, err := audit.New(cfg.LogAddr)
	if err != nil {
		return err
	}
	defer func() {
		_ = auditClient.Close()
	}()

	st := store.NewPostgres(pool)
	recordService := service.New(st, entityClient, permClient, service.NewLogPublisher(auditClient, logger), logger)
	grpcServer, healthServer := server.NewGRPCServer(recordService, logger)

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("listen on gRPC port %d: %w", cfg.GRPCPort, err)
	}

	healthCtx, cancelHealth := context.WithCancel(ctx)
	defer cancelHealth()
	go server.RunHealthLoop(healthCtx, pool, healthServer, logger, 5*time.Second)

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- grpcServer.Serve(listener)
	}()

	logger.Info("record gRPC server started",
		"port", cfg.GRPCPort,
		"membership_addr", cfg.MembershipAddr,
		"entity_addr", cfg.EntityAddr,
		"log_addr", cfg.LogAddr,
		"version", "v0.1.0",
	)

	select {
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("serve gRPC: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutting down record server")
	}

	cancelHealth()

	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		grpcServer.Stop()
	}

	return nil
}
