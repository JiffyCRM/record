package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad_Defaults(t *testing.T) {
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("GRPC_PORT")
	os.Unsetenv("MEMBERSHIP_ADDR")
	os.Unsetenv("ENTITY_ADDR")
	os.Unsetenv("LOG_ADDR")

	cfg, err := Load()
	assert.NoError(t, err)
	assert.Equal(t, "", cfg.DatabaseURL)
	assert.Equal(t, 50055, cfg.GRPCPort)
	assert.Equal(t, "localhost:50052", cfg.MembershipAddr)
	assert.Equal(t, "localhost:50054", cfg.EntityAddr)
	assert.Equal(t, "localhost:50056", cfg.LogAddr)
}

func TestLoad_FromEnv(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgres://record:record@localhost:5436/record?sslmode=disable")
	os.Setenv("GRPC_PORT", "50056")
	os.Setenv("MEMBERSHIP_ADDR", "membership:50052")
	os.Setenv("ENTITY_ADDR", "entity:50054")
	os.Setenv("LOG_ADDR", "log:50056")

	cfg, err := Load()
	assert.NoError(t, err)
	assert.Equal(t, "postgres://record:record@localhost:5436/record?sslmode=disable", cfg.DatabaseURL)
	assert.Equal(t, 50056, cfg.GRPCPort)
	assert.Equal(t, "membership:50052", cfg.MembershipAddr)
	assert.Equal(t, "entity:50054", cfg.EntityAddr)
	assert.Equal(t, "log:50056", cfg.LogAddr)
}

func TestLogLevel_Level(t *testing.T) {
	var l LogLevel
	assert.NoError(t, l.UnmarshalText([]byte("debug")))
	assert.Equal(t, int8(-4), int8(l.Level()))

	assert.NoError(t, l.UnmarshalText([]byte("info")))
	assert.Equal(t, int8(0), int8(l.Level()))

	assert.NoError(t, l.UnmarshalText([]byte("warn")))
	assert.Equal(t, int8(4), int8(l.Level()))

	assert.NoError(t, l.UnmarshalText([]byte("error")))
	assert.Equal(t, int8(8), int8(l.Level()))

	// Invalid falls back to info
	assert.NoError(t, l.UnmarshalText([]byte("bogus")))
	assert.Equal(t, int8(0), int8(l.Level()))
}
