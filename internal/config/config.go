package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// LogLevel wraps slog.Level for environment parsing.
type LogLevel slog.Level

func (l *LogLevel) UnmarshalText(text []byte) error {
	switch strings.ToLower(string(text)) {
	case "debug":
		*l = LogLevel(slog.LevelDebug)
	case "info":
		*l = LogLevel(slog.LevelInfo)
	case "warn":
		*l = LogLevel(slog.LevelWarn)
	case "error":
		*l = LogLevel(slog.LevelError)
	default:
		*l = LogLevel(slog.LevelInfo)
	}
	return nil
}

func (l LogLevel) Level() slog.Level {
	return slog.Level(l)
}

type Config struct {
	DatabaseURL    string
	MembershipAddr string
	EntityAddr     string
	LogAddr        string
	GRPCPort       int
	LogLevel       LogLevel
}

func Load() (*Config, error) {
	grpcPort, _ := strconv.Atoi(os.Getenv("GRPC_PORT"))
	if grpcPort == 0 {
		grpcPort = 50055
	}

	return &Config{
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		MembershipAddr: envOr("MEMBERSHIP_ADDR", "localhost:50052"),
		EntityAddr:     envOr("ENTITY_ADDR", "localhost:50054"),
		LogAddr:        envOr("LOG_ADDR", "localhost:50056"),
		GRPCPort:       grpcPort,
		LogLevel:       LogLevel(slog.LevelInfo),
	}, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
