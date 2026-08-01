package geminiweb

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb/protocol"
)

func TestGeminiWebReverseProviderStreamsIncrementalUpstreamRecords(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	reads := 0
	generationCalls := 0
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
				return bootstrapResponse(request), nil
			case strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1):
				generationCalls++
				body := &chunkedStreamReadCloser{chunks: [][]byte{
					[]byte(")]}'\n"),
					[]byte(streamRecord(t, "conversation-1", "choice-1", "Hel") + "\n"),
					[]byte(streamRecord(t, "conversation-1", "choice-1", "Hello") + "\n"),
				}, reads: &reads}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: request}, nil
			default:
				return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
			}
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	session, err := NewSessionManager(client, SessionManagerConfig{AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	provider, err := NewGeminiWebReverseProvider(client, session, GeminiWebReverseProviderConfig{StreamIdleTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	request := builderRequest()
	request.Options.Stream = true
	var updates []StreamUpdate
	result, err := provider.Stream(context.Background(), request, domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"}, func(update StreamUpdate) error {
		updates = append(updates, update)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if generationCalls != 1 || reads < 3 {
		t.Fatalf("generation calls=%d body reads=%d, want one call and incremental reads", generationCalls, reads)
	}
	if got := streamTextDeltas(updates); !equalStrings(got, []string{"Hel", "lo"}) {
		t.Fatalf("text deltas = %#v", got)
	}
	if result.Decoded.Text != "Hello" || result.Decoded.ConversationID != "conversation-1" || result.Attempts != 1 || result.ProfileVersion != protocol.ProfileNameV1 {
		t.Fatalf("stream result = %#v", result)
	}
}

func TestGeminiWebReverseProviderRetriesOnlyWithAnExactEmittedPrefix(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	generationCalls := 0
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
				return bootstrapResponse(request), nil
			case strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1):
				generationCalls++
				if generationCalls == 1 {
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: &scriptedStreamReadCloser{
						chunks: [][]byte{[]byte(")]}'\n" + streamRecord(t, "conversation-1", "choice-1", "Hel") + "\n")},
						err:    io.ErrUnexpectedEOF,
					}, Request: request}, nil
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: &scriptedStreamReadCloser{
					chunks: [][]byte{[]byte(")]}'\n" + streamRecord(t, "conversation-1", "choice-1", "Hello") + "\n")},
				}, Request: request}, nil
			default:
				return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
			}
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	session, err := NewSessionManager(client, SessionManagerConfig{AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	provider, err := NewGeminiWebReverseProvider(client, session, GeminiWebReverseProviderConfig{StreamIdleTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	request := builderRequest()
	request.Options.Stream = true
	var updates []StreamUpdate
	result, err := provider.Stream(context.Background(), request, domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"}, func(update StreamUpdate) error {
		updates = append(updates, update)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if generationCalls != 2 || result.Attempts != 2 || result.Decoded.Text != "Hello" {
		t.Fatalf("calls=%d result=%#v", generationCalls, result)
	}
	if got := streamTextDeltas(updates); !equalStrings(got, []string{"Hel", "lo"}) {
		t.Fatalf("retry deltas = %#v", got)
	}
}

func TestGeminiWebReverseProviderFailsOnRetryPrefixMismatch(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	generationCalls := 0
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
				return bootstrapResponse(request), nil
			case strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1):
				generationCalls++
				if generationCalls == 1 {
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: &scriptedStreamReadCloser{
						chunks: [][]byte{[]byte(")]}'\n" + streamRecord(t, "conversation-1", "choice-1", "Hel") + "\n")},
						err:    io.ErrUnexpectedEOF,
					}, Request: request}, nil
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: &scriptedStreamReadCloser{
					chunks: [][]byte{[]byte(")]}'\n" + streamRecord(t, "conversation-1", "choice-1", "different") + "\n")},
				}, Request: request}, nil
			default:
				return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
			}
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	session, err := NewSessionManager(client, SessionManagerConfig{AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	provider, err := NewGeminiWebReverseProvider(client, session, GeminiWebReverseProviderConfig{StreamIdleTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	request := builderRequest()
	request.Options.Stream = true
	_, err = provider.Stream(context.Background(), request, domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"}, func(StreamUpdate) error { return nil })
	var streamErr *StreamDecodeError
	if !errors.As(err, &streamErr) || streamErr.Code != domain.ErrorStreamDecodeFailed || generationCalls != 2 {
		t.Fatalf("error=%#v calls=%d, want stream_decode_failed after retry", err, generationCalls)
	}
}

func TestGeminiWebReverseProviderCancellationClosesTheUpstreamBody(t *testing.T) {
	store := testCredentialStore(t, `{"cookie":"SID=test-session"}`)
	body := &blockingStreamReadCloser{started: make(chan struct{}), closed: make(chan struct{})}
	client, err := NewClient(ClientConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(request.URL.Path, protocol.BootstrapAppPathV1):
				return bootstrapResponse(request), nil
			case strings.HasSuffix(request.URL.Path, protocol.GenerateRPCPathV1):
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body, Request: request}, nil
			default:
				return nil, &ReverseTransportError{Code: domain.ErrorUpstreamProtocolChanged}
			}
		}),
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	session, err := NewSessionManager(client, SessionManagerConfig{AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	provider, err := NewGeminiWebReverseProvider(client, session, GeminiWebReverseProviderConfig{StreamIdleTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	request := builderRequest()
	request.Options.Stream = true
	streamContext, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := provider.Stream(streamContext, request, domain.ResolvedModel{ID: "gemini-fixture", AccountID: "primary"}, func(StreamUpdate) error { return nil })
		done <- err
	}()
	select {
	case <-body.started:
	case <-time.After(time.Second):
		t.Fatal("upstream body was not read")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Stream() error = %v, want context cancellation", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Stream() did not return after cancellation")
	}
	select {
	case <-body.closed:
	case <-time.After(time.Second):
		t.Fatal("upstream body was not closed after cancellation")
	}
}

type chunkedStreamReadCloser struct {
	chunks [][]byte
	reads  *int
}

func (r *chunkedStreamReadCloser) Read(destination []byte) (int, error) {
	if r.reads != nil {
		*r.reads = *r.reads + 1
	}
	if len(r.chunks) == 0 {
		return 0, io.EOF
	}
	chunk := r.chunks[0]
	r.chunks = r.chunks[1:]
	return copy(destination, chunk), nil
}

func (r *chunkedStreamReadCloser) Close() error { return nil }

type scriptedStreamReadCloser struct {
	chunks   [][]byte
	err      error
	finished bool
}

func (r *scriptedStreamReadCloser) Read(destination []byte) (int, error) {
	if len(r.chunks) > 0 {
		chunk := r.chunks[0]
		r.chunks = r.chunks[1:]
		return copy(destination, chunk), nil
	}
	if !r.finished {
		r.finished = true
		if r.err != nil {
			return 0, r.err
		}
	}
	return 0, io.EOF
}

func (r *scriptedStreamReadCloser) Close() error { return nil }

type blockingStreamReadCloser struct {
	started   chan struct{}
	closed    chan struct{}
	startOnce sync.Once
	closeOnce sync.Once
}

func (r *blockingStreamReadCloser) Read([]byte) (int, error) {
	r.startOnce.Do(func() { close(r.started) })
	<-r.closed
	return 0, io.EOF
}

func (r *blockingStreamReadCloser) Close() error {
	r.closeOnce.Do(func() { close(r.closed) })
	return nil
}
