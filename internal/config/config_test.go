package config

import (
	"log/slog"
	"testing"
	"time"
)

func TestApplyDefaultsAndSlogLevel(t *testing.T) {
	var cfg Config
	cfg.ApplyDefaults()

	if cfg.Server.Addr != ":8080" || cfg.Server.Mode != "debug" {
		t.Fatalf("unexpected server defaults: %+v", cfg.Server)
	}
	if cfg.Server.SlogLevel() != slog.LevelDebug {
		t.Fatalf("expected debug mode default slog level to be Debug, got %v", cfg.Server.SlogLevel())
	}
	cfg.Server.Mode = "release"
	if cfg.Server.SlogLevel() != slog.LevelInfo {
		t.Fatalf("expected release mode default slog level to be Info, got %v", cfg.Server.SlogLevel())
	}
	cfg.Server.LogLevel = "warn"
	if cfg.Server.SlogLevel() != slog.LevelWarn {
		t.Fatalf("expected explicit warn slog level, got %v", cfg.Server.SlogLevel())
	}

	if cfg.Upload.Dir != "web/static/uploads" || cfg.Upload.MaxPostImageMB != 5 || cfg.Upload.MaxAvatarMB != 2 {
		t.Fatalf("unexpected upload defaults: %+v", cfg.Upload)
	}
	if cfg.RateLimit.Post.Max != 3 || cfg.RateLimit.Post.Window() != 5*time.Minute {
		t.Fatalf("unexpected post rate limit defaults: %+v", cfg.RateLimit.Post)
	}
}
