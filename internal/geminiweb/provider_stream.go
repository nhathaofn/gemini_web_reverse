package geminiweb

import (
	"context"
	"errors"
	"io"
	"time"

	"gemini-web-runtime/internal/domain"
)

const (
	defaultStreamIdleTimeout    = 60 * time.Second
	maxSameAccountStreamAttempt = 2
	streamReadBufferBytes       = 32 << 10
)

// ProviderStreamResult retains only safe facts about a completed direct
// Gemini Web stream. FirstUpstreamRecordLatency is measured from the start of
// the first concrete reverse attempt and is reserved for later metrics; it is
// not derived from a synthesized event timer.
type ProviderStreamResult struct {
	Decoded                    DecodedGenerateResponse
	ProfileVersion             string
	UpstreamRequest            string
	Attempts                   int
	FirstUpstreamRecordLatency time.Duration
}

// StreamUpdateEmitter receives deltas already proven by upstream cumulative
// records. It is an internal callback, not a provider abstraction.
type StreamUpdateEmitter func(StreamUpdate) error

// Stream uses the same concrete account/session/transport as Generate, but
// it reads the response body incrementally. It never calls Generate or
// DecodeGenerateResponse and therefore cannot simulate streaming from a
// completed non-stream response.
func (p *GeminiWebReverseProvider) Stream(ctx context.Context, request domain.GenerateRequest, resolvedModel domain.ResolvedModel, emit StreamUpdateEmitter, plans ...*ToolRequestPlan) (ProviderStreamResult, error) {
	if emit == nil {
		return ProviderStreamResult{}, &RequestBuildError{Code: domain.ErrorInternal, Field: "stream", Reason: "requires an update emitter"}
	}
	toolPlan, err := singleToolRequestPlan(plans)
	if err != nil {
		return ProviderStreamResult{}, err
	}
	ctx = providerContext(ctx)
	if !request.Options.Stream {
		return ProviderStreamResult{}, &RequestBuildError{Code: domain.ErrorInvalidRequest, Field: "options.stream", Reason: "must be true for the streaming reverse path"}
	}
	materializedRequest, err := p.materializeInlineData(ctx, request)
	if err != nil {
		return ProviderStreamResult{}, err
	}
	state := NewStreamState()
	result := ProviderStreamResult{}
	var lastErr error
	for attempt := 1; attempt <= maxSameAccountStreamAttempt; attempt++ {
		if err := ctx.Err(); err != nil {
			return ProviderStreamResult{}, err
		}
		built, credential, err := p.prepareGenerate(ctx, materializedRequest, resolvedModel, toolPlan)
		if err != nil {
			return ProviderStreamResult{}, err
		}
		result.ProfileVersion = built.ProfileVersion
		result.UpstreamRequest = built.UpstreamRequestID
		result.Attempts = attempt
		latency, err := p.streamOnce(ctx, built, credential, state, emit)
		if result.FirstUpstreamRecordLatency == 0 && latency > 0 {
			result.FirstUpstreamRecordLatency = latency
		}
		if err == nil {
			result.Decoded = state.Snapshot()
			return result, nil
		}
		lastErr = err
		if attempt == maxSameAccountStreamAttempt || !shouldRetrySameAccountStream(err) {
			return result, err
		}
		// A retry stays bound to this exact provider/account/model. Refreshing
		// the Gemini Web session is permitted recovery; it cannot select a
		// different inference mechanism or account.
		if err := p.Refresh(ctx); err != nil {
			return result, err
		}
	}
	return result, lastErr
}

func (p *GeminiWebReverseProvider) streamOnce(ctx context.Context, built BuiltGenerateRequest, credential *CredentialSnapshot, state *StreamState, emit StreamUpdateEmitter) (time.Duration, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	response, err := p.client.transport.Do(streamCtx, built.Request, credential)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()

	decoder := NewStreamDecoderWithState(state)
	startedAt := time.Now()
	firstRecordLatency := time.Duration(0)
	handleUpdates := func(updates []StreamUpdate) error {
		if len(updates) > 0 && firstRecordLatency == 0 {
			firstRecordLatency = time.Since(startedAt)
		}
		for _, update := range updates {
			if len(update.NewMedia) > 0 {
				media, err := p.fetchGeneratedMedia(ctx, update.NewMedia, credential)
				if err != nil {
					return err
				}
				update.Media = media
			}
			if err := emit(update); err != nil {
				return err
			}
		}
		return nil
	}

	err = consumeReverseStream(streamCtx, response.Body, p.streamIdleTimeout,
		func(chunk []byte) error {
			updates, err := decoder.Push(chunk)
			if err != nil {
				return err
			}
			return handleUpdates(updates)
		},
		func() error {
			updates, err := decoder.Close()
			if err != nil {
				return err
			}
			return handleUpdates(updates)
		},
	)
	return firstRecordLatency, err
}

func shouldRetrySameAccountStream(err error) bool {
	var transportErr *ReverseTransportError
	if !errors.As(err, &transportErr) {
		return errors.Is(err, context.DeadlineExceeded)
	}
	if !transportErr.Retryable {
		return false
	}
	switch transportErr.Code {
	case domain.ErrorUpstreamTimeout, domain.ErrorInternal:
		return true
	default:
		return false
	}
}

type streamReadResult struct {
	chunk []byte
	err   error
}

// consumeReverseStream keeps a single body reader in flight and uses the
// request context to interrupt it on cancellation or idle timeout. It never
// aggregates the body: each read is handed directly to the byte framer.
func consumeReverseStream(ctx context.Context, body io.ReadCloser, idleTimeout time.Duration, consume func([]byte) error, finish func() error) error {
	results := make(chan streamReadResult, 1)
	go readReverseStreamBody(ctx, body, results)

	var idleTimer *time.Timer
	var idleChannel <-chan time.Time
	if idleTimeout > 0 {
		idleTimer = time.NewTimer(idleTimeout)
		idleChannel = idleTimer.C
		defer idleTimer.Stop()
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-idleChannel:
			return &ReverseTransportError{Code: domain.ErrorUpstreamTimeout, Retryable: true}
		case result, open := <-results:
			if !open {
				return &ReverseTransportError{Code: domain.ErrorInternal, Retryable: true}
			}
			if idleTimer != nil {
				resetStreamIdleTimer(idleTimer, idleTimeout)
			}
			if len(result.chunk) > 0 {
				if err := consume(result.chunk); err != nil {
					return err
				}
			}
			if result.err == nil {
				continue
			}
			if errors.Is(result.err, io.EOF) {
				return finish()
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return &ReverseTransportError{Code: domain.ErrorInternal, Retryable: true}
		}
	}
}

func readReverseStreamBody(ctx context.Context, body io.Reader, results chan<- streamReadResult) {
	defer close(results)
	buffer := make([]byte, streamReadBufferBytes)
	for {
		count, err := body.Read(buffer)
		if count > 0 {
			result := streamReadResult{chunk: append([]byte(nil), buffer[:count]...), err: err}
			select {
			case results <- result:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
			continue
		}
		if err == nil {
			continue
		}
		select {
		case results <- streamReadResult{err: err}:
		case <-ctx.Done():
		}
		return
	}
}

func resetStreamIdleTimer(timer *time.Timer, duration time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	timer.Reset(duration)
}
