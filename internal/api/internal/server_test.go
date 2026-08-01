package internal

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gemini-web-runtime/internal/observability"
)

func TestServerAddsGeneratedRequestIDAndNoCORS(t *testing.T) {
	server, err := NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := HTTPRequestID(request.Context())
		if !strings.HasPrefix(requestID, "http_") || requestID != writer.Header().Get(httpRequestIDHeader) {
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		if requestID == "http_attacker" {
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
	}), ServerConfig{
		Host:         "127.0.0.1",
		Port:         0,
		MaxBodyBytes: 16,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, canonicalGeneratePath, nil)
	request.Header.Set(httpRequestIDHeader, "http_attacker")
	request.Header.Set("Origin", "https://untrusted.example")
	writer := httptest.NewRecorder()
	server.Handler().ServeHTTP(writer, request)
	if writer.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", writer.Code, writer.Body.String())
	}
	if writer.Header().Get(httpRequestIDHeader) == "" || writer.Header().Get(httpRequestIDHeader) == "http_attacker" {
		t.Fatalf("request ID = %q", writer.Header().Get(httpRequestIDHeader))
	}
	if writer.Header().Get("Access-Control-Allow-Origin") != "" || writer.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("unexpected CORS headers: %#v", writer.Header())
	}
}

func TestServerLogsOnlySafeRouteLabelAndStatus(t *testing.T) {
	var output bytes.Buffer
	logger, err := observability.NewLogger(observability.LoggerConfig{
		Sink:        log.New(&output, "", 0),
		Level:       "info",
		Environment: "development",
	})
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}), ServerConfig{Host: "127.0.0.1", Port: 0, MaxBodyBytes: 16, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	writer := httptest.NewRecorder()
	server.Handler().ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/not-a-runtime-route?token=must-not-log", nil))
	line := output.String()
	if !strings.Contains(line, `"route":"unknown"`) || !strings.Contains(line, `"http_status":204`) || strings.Contains(line, "must-not-log") || strings.Contains(line, "token=") {
		t.Fatalf("HTTP log = %q", line)
	}
}

func TestServerAppliesBodyLimitBeforeCanonicalHandler(t *testing.T) {
	server, err := NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		data, readErr := io.ReadAll(request.Body)
		if readErr == nil || string(data) != "1234" {
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		writer.WriteHeader(http.StatusRequestEntityTooLarge)
	}), ServerConfig{Host: "127.0.0.1", Port: 0, MaxBodyBytes: 4})
	if err != nil {
		t.Fatal(err)
	}
	writer := httptest.NewRecorder()
	server.Handler().ServeHTTP(writer, httptest.NewRequest(http.MethodPost, canonicalGeneratePath, strings.NewReader("12345")))
	if writer.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", writer.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestServerServeAndShutdownNormalizeExpectedClose(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}), ServerConfig{Host: "127.0.0.1", Port: 0, MaxBodyBytes: 16})
	if err != nil {
		listener.Close()
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()

	client := &http.Client{Timeout: time.Second}
	response, err := client.Get("http://" + listener.Addr().String() + canonicalHealthLivePath)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}
	shutdownContext, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		t.Fatal(err)
	}
	if err := <-served; err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
}

func TestNewServerRejectsUnsafeDeliveryConfiguration(t *testing.T) {
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for _, config := range []ServerConfig{
		{Host: "", Port: 1, MaxBodyBytes: 1},
		{Host: "127.0.0.1", Port: -1, MaxBodyBytes: 1},
		{Host: "127.0.0.1", Port: 65536, MaxBodyBytes: 1},
		{Host: "127.0.0.1", Port: 1, ReadTimeout: -time.Second, MaxBodyBytes: 1},
		{Host: "127.0.0.1", Port: 1, MaxBodyBytes: 0},
	} {
		if _, err := NewServer(handler, config); err == nil {
			t.Fatalf("NewServer(%+v) unexpectedly succeeded", config)
		}
	}
}
