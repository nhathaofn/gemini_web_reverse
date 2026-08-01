package runtime

import (
	"context"
	"errors"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb"
)

func (s *Service) ValidateStreamRequest(request domain.GenerateRequest) error {
	if err := request.Validate(); err != nil {
		return s.safeRuntimeError(err, request.RequestID, "")
	}
	if !request.Options.Stream {
		return s.safeRuntimeError(&domain.RequestValidationError{Field: "options.stream", Reason: "must be true for stream"}, request.RequestID, "")
	}
	if err := geminiweb.ValidateToolEmulationRequest(request, s.toolConfig); err != nil {
		return s.safeRuntimeError(err, request.RequestID, "")
	}
	return nil
}

func (s *Service) Stream(ctx context.Context, request domain.GenerateRequest, deliver func(domain.Event) error) (resultErr error) {
	started := time.Now()
	if s.metrics != nil {
		s.metrics.BeginRequest(true)
		defer func() { s.metrics.EndRequest(true, time.Since(started), errorCode(resultErr)) }()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if deliver == nil {
		return s.safeRuntimeError(&domain.RequestValidationError{Field: "stream", Reason: "event delivery is required"}, request.RequestID, "")
	}
	if err := s.ValidateStreamRequest(request); err != nil {
		return err
	}
	plan, err := geminiweb.PrepareToolEmulation(request, s.toolConfig)
	if err != nil {
		return s.safeRuntimeError(err, request.RequestID, "")
	}
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.registerRequest(request.RequestID, cancel)
	defer s.unregisterRequest(request.RequestID)

	account, resolution, release, err := s.selectAndResolve(streamCtx, request)
	if err != nil {
		return s.safeRuntimeError(err, request.RequestID, "")
	}
	defer release()
	provider := s.providers[account.ID()]
	if provider == nil {
		return s.safeRuntimeError(&domain.RuntimeError{Code: domain.ErrorAccountUnavailable, Engine: domain.EngineGeminiWebReverse}, request.RequestID, account.ID())
	}

	validator := domain.NewEventStreamValidator(true)
	sequence := int64(0)
	emitted := func(event domain.Event) error {
		sequence++
		event.Sequence = sequence
		event.RequestID = request.RequestID
		event.Engine = domain.EngineGeminiWebReverse
		if err := validator.Consume(event); err != nil {
			return err
		}
		return deliver(event)
	}
	if err := emitted(domain.NewEvent(0, request.RequestID, domain.EventResponseStarted)); err != nil {
		return err
	}
	model := resolution.Resolved
	if err := emitted(domain.Event{Type: domain.EventModelResolved, Model: &model}); err != nil {
		return err
	}

	toolParser := geminiweb.NewToolEnvelopeParser(plan)
	lastConversation := ""
	upstreamStarted := time.Now()
	streamResult, streamErr := provider.Stream(streamCtx, request, resolution.Resolved, func(update geminiweb.StreamUpdate) error {
		if update.TextDelta != "" {
			parsed, parseErr := toolParser.Push(update.TextDelta)
			if parseErr != nil {
				return parseErr
			}
			if parsed.Text != "" {
				if err := emitted(domain.Event{Type: domain.EventTextDelta, TextDelta: parsed.Text}); err != nil {
					return err
				}
			}
			for _, call := range parsed.Calls {
				callCopy := call
				if err := emitted(domain.Event{Type: domain.EventToolCallDetected, ToolCall: &callCopy}); err != nil {
					return err
				}
			}
		}
		if update.ThoughtDelta != "" {
			if err := emitted(domain.Event{Type: domain.EventThoughtDelta, ThoughtDelta: update.ThoughtDelta}); err != nil {
				return err
			}
		}
		for _, media := range update.Media {
			mediaCopy := media
			if err := emitted(domain.Event{Type: domain.EventMediaGenerated, Media: &mediaCopy}); err != nil {
				return err
			}
		}
		if update.Snapshot.ConversationID != "" {
			lastConversation = update.Snapshot.ConversationID
		}
		return nil
	}, plan)
	if s.metrics != nil {
		s.metrics.ObserveUpstreamDuration(time.Since(upstreamStarted))
		s.metrics.ObserveStreamFirstEvent(streamResult.FirstUpstreamRecordLatency)
	}
	if streamErr != nil {
		s.markOutcome(account, streamErr)
		if errors.Is(streamErr, context.Canceled) || errors.Is(streamErr, context.DeadlineExceeded) && streamCtx.Err() != nil {
			return streamErr
		}
		runtimeErr := s.safeRuntimeError(streamErr, request.RequestID, account.ID())
		_ = emitted(domain.Event{Type: domain.EventResponseFailed, Error: runtimeErr})
		s.requestLog(request, account.ID(), resolution.Resolved.ID, streamResult.ProfileVersion, started, streamResult.Attempts, streamErr)
		return runtimeErr
	}
	last, err := toolParser.Close()
	if err != nil {
		s.markOutcome(account, err)
		runtimeErr := s.safeRuntimeError(err, request.RequestID, account.ID())
		_ = emitted(domain.Event{Type: domain.EventResponseFailed, Error: runtimeErr})
		return runtimeErr
	}
	if last.Text != "" {
		if err := emitted(domain.Event{Type: domain.EventTextDelta, TextDelta: last.Text}); err != nil {
			return err
		}
	}
	for _, call := range last.Calls {
		callCopy := call
		if err := emitted(domain.Event{Type: domain.EventToolCallDetected, ToolCall: &callCopy}); err != nil {
			return err
		}
	}
	if streamResult.Decoded.ConversationID != "" && streamResult.Decoded.ConversationID == lastConversation {
		conversation := conversationFromDecoded(account.ID(), resolution.Resolved.ID, streamResult.ProfileVersion, streamResult.Decoded)
		if err := emitted(domain.Event{Type: domain.EventConversationUpdated, Conversation: conversation}); err != nil {
			return err
		}
	}
	if err := emitted(domain.Event{Type: domain.EventUsageUpdated, Usage: &domain.Usage{Estimated: true}}); err != nil {
		return err
	}
	if err := emitted(domain.Event{Type: domain.EventResponseCompleted}); err != nil {
		return err
	}
	if err := validator.Finalize(); err != nil {
		return err
	}
	s.markOutcome(account, nil)
	s.requestLog(request, account.ID(), resolution.Resolved.ID, streamResult.ProfileVersion, started, streamResult.Attempts, nil)
	return nil
}
