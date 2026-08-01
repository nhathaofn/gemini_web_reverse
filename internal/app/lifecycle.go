package app

import (
	"context"
	"fmt"
	"time"

	internalapi "gemini-web-runtime/internal/api"
)

const gracefulShutdownTimeout = 15 * time.Second

// Lifecycle composes the already-fixed app module with one internal HTTP
// server. It owns process start/stop ordering only; it cannot change the
// reverse provider path or accept a provider implementation.
type Lifecycle struct {
	module *Module
	server *internalapi.Server
}

func NewLifecycle(module *Module, server *internalapi.Server) (*Lifecycle, error) {
	if module == nil || server == nil {
		return nil, fmt.Errorf("runtime lifecycle requires module and internal server")
	}
	return &Lifecycle{module: module, server: server}, nil
}

// Run starts reverse account lifecycle work before accepting internal traffic
// and drains HTTP requests before stopping refresh loops on cancellation.
func (l *Lifecycle) Run(ctx context.Context) error {
	if l == nil || l.module == nil || l.server == nil {
		return fmt.Errorf("runtime lifecycle is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := l.module.Start(ctx); err != nil {
		l.module.Close()
		return err
	}
	serveResult := make(chan error, 1)
	go func() {
		serveResult <- l.server.ListenAndServe()
	}()

	select {
	case err := <-serveResult:
		l.module.Close()
		return err
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), gracefulShutdownTimeout)
		shutdownErr := l.server.Shutdown(shutdownContext)
		cancel()
		l.module.Close()
		if shutdownErr != nil {
			return shutdownErr
		}
		return nil
	}
}
