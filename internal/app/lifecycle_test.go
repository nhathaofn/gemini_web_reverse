package app

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"testing"

	internalapi "gemini-web-runtime/internal/api"
	"gemini-web-runtime/internal/config"
)

func TestNewLifecycleRequiresBothModuleAndServer(t *testing.T) {
	server, err := internalapi.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), internalapi.ServerConfig{
		Host: "127.0.0.1", Port: 0, MaxBodyBytes: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewLifecycle(nil, server); err == nil {
		t.Fatal("NewLifecycle(nil, server) unexpectedly succeeded")
	}
	module, err := New(config.Default(), log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewLifecycle(module, nil); err == nil {
		t.Fatal("NewLifecycle(module, nil) unexpectedly succeeded")
	}
}

func TestLifecycleDoesNotServeAfterCanceledStartContext(t *testing.T) {
	module, err := New(config.Default(), log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	server, err := internalapi.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), internalapi.ServerConfig{
		Host: "127.0.0.1", Port: 0, MaxBodyBytes: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	lifecycle, err := NewLifecycle(module, server)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := lifecycle.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context cancellation", err)
	}
}
