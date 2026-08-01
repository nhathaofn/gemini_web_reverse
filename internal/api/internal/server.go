package internal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/observability"
)

const httpRequestIDHeader = "X-Request-ID"

type serverRequestIDContextKey struct{}

// ServerConfig is delivery-only configuration for the fixed internal API. It
// cannot select an engine, provider, or upstream endpoint.
type ServerConfig struct {
	Host         string
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	MaxBodyBytes int64
	Logger       *observability.Logger
}

// Server owns a standard-library HTTP server around an already-authenticated
// canonical handler. It adds bounded body delivery and correlation IDs but
// deliberately does not install CORS, public routes, or any inference logic.
type Server struct {
	httpServer *http.Server
	address    string
}

func NewServer(handler http.Handler, config ServerConfig) (*Server, error) {
	if handler == nil {
		return nil, fmt.Errorf("internal API server handler is required")
	}
	host := strings.TrimSpace(config.Host)
	if host == "" {
		return nil, fmt.Errorf("internal API server host is required")
	}
	if config.Port < 0 || config.Port > 65535 {
		return nil, fmt.Errorf("internal API server port is invalid")
	}
	if config.ReadTimeout < 0 || config.WriteTimeout < 0 || config.IdleTimeout < 0 {
		return nil, fmt.Errorf("internal API server timeouts must not be negative")
	}
	if config.MaxBodyBytes <= 0 {
		return nil, fmt.Errorf("internal API server maximum body bytes must be positive")
	}
	address := net.JoinHostPort(host, fmt.Sprint(config.Port))
	wrapped := withHTTPBodyLimit(config.MaxBodyBytes, handler)
	if config.Logger != nil {
		wrapped = withHTTPObservability(config.Logger, wrapped)
	}
	wrapped = withHTTPRequestID(wrapped)
	return &Server{
		httpServer: &http.Server{
			Addr:         address,
			Handler:      wrapped,
			ReadTimeout:  config.ReadTimeout,
			WriteTimeout: config.WriteTimeout,
			IdleTimeout:  config.IdleTimeout,
		},
		address: address,
	}, nil
}

func (s *Server) Address() string {
	if s == nil {
		return ""
	}
	return s.address
}

func (s *Server) Handler() http.Handler {
	if s == nil || s.httpServer == nil {
		return nil
	}
	return s.httpServer.Handler
}

// ListenAndServe starts the internal server. http.ErrServerClosed is the
// expected result of graceful Shutdown and is normalized to nil.
func (s *Server) ListenAndServe() error {
	if s == nil || s.httpServer == nil {
		return fmt.Errorf("internal API server is unavailable")
	}
	err := s.httpServer.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Serve is equivalent to ListenAndServe for an already-created listener and
// exists so lifecycle tests and supervised deployments can bind explicitly.
func (s *Server) Serve(listener net.Listener) error {
	if s == nil || s.httpServer == nil || listener == nil {
		return fmt.Errorf("internal API server listener is required")
	}
	err := s.httpServer.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s == nil || s.httpServer == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return s.httpServer.Shutdown(ctx)
}

func withHTTPBodyLimit(limit int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Body != nil {
			request.Body = http.MaxBytesReader(writer, request.Body, limit)
		}
		next.ServeHTTP(writer, request)
	})
}

func withHTTPRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID, err := newHTTPServerRequestID()
		if err != nil {
			writeRuntimeError(writer, http.StatusInternalServerError, newAPIError(domain.ErrorInternal, ""))
			return
		}
		writer.Header().Set(httpRequestIDHeader, requestID)
		request = request.WithContext(context.WithValue(request.Context(), serverRequestIDContextKey{}, requestID))
		next.ServeHTTP(writer, request)
	})
}

func withHTTPObservability(logger *observability.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		observedWriter := &httpObservabilityResponseWriter{ResponseWriter: writer, status: http.StatusOK}
		next.ServeHTTP(observedWriter, request)
		logger.HTTP(observability.HTTPLog{
			RequestID:  HTTPRequestID(request.Context()),
			Method:     request.Method,
			Route:      canonicalRouteLogLabel(request.URL.Path),
			StatusCode: observedWriter.status,
			Latency:    time.Since(started),
		})
	})
}

// httpObservabilityResponseWriter preserves streaming flush behavior while
// retaining only the final numeric status for a safe HTTP completion record.
type httpObservabilityResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *httpObservabilityResponseWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.status = status
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *httpObservabilityResponseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *httpObservabilityResponseWriter) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *httpObservabilityResponseWriter) Unwrap() http.ResponseWriter {
	if w == nil {
		return nil
	}
	return w.ResponseWriter
}

func canonicalRouteLogLabel(path string) string {
	switch {
	case path == canonicalGeneratePath:
		return "generate"
	case path == canonicalGenerateStreamPath:
		return "generate_stream"
	case canonicalCancelRequestID(path) != "":
		return "cancel"
	case path == canonicalModelsPath:
		return "models"
	case path == canonicalAccountsPath:
		return "accounts"
	case path == canonicalHealthLivePath:
		return "health_live"
	case path == canonicalHealthReadyPath:
		return "health_ready"
	case path == canonicalHealthProvidersPath:
		return "health_providers"
	case canonicalAdminRefreshAccountID(path) != "":
		return "admin_refresh"
	case canonicalAdminReloadAccountID(path) != "":
		return "admin_reload"
	case canonicalAdminTemporaryCredentialAccountID(path) != "":
		return "admin_temporary_credential"
	default:
		return "unknown"
	}
}

func newHTTPServerRequestID() (string, error) {
	value := make([]byte, 12)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return "http_" + hex.EncodeToString(value), nil
}

// HTTPRequestID returns only server-generated correlation metadata. It never
// returns a canonical prompt/request body or a credential.
func HTTPRequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	requestID, _ := ctx.Value(serverRequestIDContextKey{}).(string)
	return requestID
}
