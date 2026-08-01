package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"gemini-web-runtime/internal/app"
	"gemini-web-runtime/internal/config"
)

func main() {
	configPath := flag.String("config", "runtime.json", "path to the JSON runtime configuration")
	flag.Parse()

	cfg, err := config.LoadFile(*configPath)
	if err != nil {
		log.Printf("runtime configuration failed: %v", err)
		os.Exit(1)
	}
	module, err := app.New(cfg, log.Default())
	if err != nil {
		log.Printf("runtime initialization failed: %v", err)
		os.Exit(1)
	}
	server, err := module.NewInternalServer()
	if err != nil {
		module.Close()
		log.Printf("runtime server initialization failed: %v", err)
		os.Exit(1)
	}
	lifecycle, err := app.NewLifecycle(module, server)
	if err != nil {
		module.Close()
		log.Printf("runtime lifecycle initialization failed: %v", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := lifecycle.Run(ctx); err != nil {
		log.Printf("runtime stopped with error: %v", err)
		os.Exit(1)
	}
}
