package internal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"gemini-web-runtime/internal/domain"
)

// stream writes the existing canonical Event schema as SSE. The runtime
// produces each Event only after it has parsed an upstream record; this route
// only serializes, flushes, and cancels on client disconnect.
func (r *Routes) stream(writer http.ResponseWriter, request *http.Request) {
	if !isJSONContentType(request.Header.Get("Content-Type")) {
		writeRuntimeError(writer, http.StatusUnsupportedMediaType, newAPIError(domain.ErrorInvalidRequest, ""))
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, r.maxBodyBytes+1))
	if err != nil || int64(len(body)) > r.maxBodyBytes {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, ""))
		return
	}
	canonicalRequest, err := domain.DecodeGenerateRequest(body)
	if err != nil {
		writeRuntimeError(writer, http.StatusBadRequest, newAPIError(domain.ErrorInvalidRequest, ""))
		return
	}
	if err := r.runtimeService.ValidateStreamRequest(canonicalRequest); err != nil {
		writeRuntimeError(writer, httpStatusForGenerationError(err), runtimeErrorFrom(err, canonicalRequest.RequestID))
		return
	}
	flusher, ok := writer.(http.Flusher)
	if !ok {
		writeRuntimeError(writer, http.StatusInternalServerError, newAPIError(domain.ErrorInternal, canonicalRequest.RequestID))
		return
	}

	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Connection", "keep-alive")
	writer.Header().Set("X-Accel-Buffering", "no")
	writer.WriteHeader(http.StatusOK)
	flusher.Flush()

	streamContext, cancel := context.WithCancel(request.Context())
	defer cancel()
	events := make(chan domain.Event)
	done := make(chan error, 1)
	go func() {
		err := r.runtimeService.Stream(streamContext, canonicalRequest, func(event domain.Event) error {
			select {
			case events <- event:
				return nil
			case <-streamContext.Done():
				return streamContext.Err()
			}
		})
		done <- err
		close(events)
	}()

	var heartbeat <-chan time.Time
	var ticker *time.Ticker
	if r.heartbeatInterval > 0 {
		ticker = time.NewTicker(r.heartbeatInterval)
		heartbeat = ticker.C
		defer ticker.Stop()
	}
	for {
		select {
		case <-streamContext.Done():
			return
		case <-heartbeat:
			if err := writeSSEHeartbeat(writer, flusher); err != nil {
				cancel()
				return
			}
		case event, open := <-events:
			if !open {
				// The channel closes after the runtime has either emitted its
				// required terminal event or the client-side context stopped the
				// delivery callback. No synthetic terminal is created here.
				<-done
				return
			}
			if err := writeSSEEvent(writer, flusher, event); err != nil {
				cancel()
				return
			}
		}
	}
}

func writeSSEEvent(writer io.Writer, flusher http.Flusher, event domain.Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	frame := "event: " + string(event.Type) + "\n" +
		"id: " + strconv.FormatInt(event.Sequence, 10) + "\n" +
		"data: " + string(payload) + "\n\n"
	if _, err := io.WriteString(writer, frame); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

func writeSSEHeartbeat(writer io.Writer, flusher http.Flusher) error {
	if _, err := io.WriteString(writer, ": heartbeat\n\n"); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}
