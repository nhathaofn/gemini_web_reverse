package runtime

import (
	"context"
	"errors"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/geminiweb"
)

func (s *Service) Generate(ctx context.Context, request domain.GenerateRequest) (response domain.GenerateResponse, resultErr error) {
	started := time.Now()
	if s.metrics != nil {
		s.metrics.BeginRequest(false)
		defer func() { s.metrics.EndRequest(false, time.Since(started), errorCode(resultErr)) }()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := request.Validate(); err != nil {
		return domain.GenerateResponse{}, s.safeRuntimeError(err, request.RequestID, "")
	}
	if request.Options.Stream {
		return domain.GenerateResponse{}, s.safeRuntimeError(&domain.RequestValidationError{Field: "options.stream", Reason: "must be false for generate"}, request.RequestID, "")
	}
	plan, err := geminiweb.PrepareToolEmulation(request, s.toolConfig)
	if err != nil {
		return domain.GenerateResponse{}, s.safeRuntimeError(err, request.RequestID, "")
	}

	maxAttempts := 1
	if s.allowCrossAcct && request.AccountPolicy.Mode == domain.AccountPolicyAuto && request.Conversation == nil {
		maxAttempts = len(s.providers)
		if maxAttempts < 1 {
			maxAttempts = 1
		}
	}
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		account, resolution, release, selectErr := s.selectAndResolve(ctx, request)
		if selectErr != nil {
			lastErr = selectErr
			break
		}
		provider := s.providers[account.ID()]
		if provider == nil {
			release()
			lastErr = &domain.RuntimeError{Code: domain.ErrorAccountUnavailable, Message: safeErrorMessage(domain.ErrorAccountUnavailable), Engine: domain.EngineGeminiWebReverse}
			break
		}
		upstreamStarted := time.Now()
		result, callErr := provider.Generate(ctx, request, resolution.Resolved, plan)
		if s.metrics != nil {
			s.metrics.ObserveUpstreamDuration(time.Since(upstreamStarted))
		}
		release()
		if callErr != nil {
			s.markOutcome(account, callErr)
			lastErr = callErr
			if attempt+1 < maxAttempts {
				continue
			}
			s.requestLog(request, account.ID(), resolution.Resolved.ID, result.ProfileVersion, started, attempt+1, callErr)
			return domain.GenerateResponse{}, s.safeRuntimeError(callErr, request.RequestID, account.ID())
		}
		s.markOutcome(account, nil)
		if plan != nil {
			parsed, parseErr := geminiweb.ParseToolOutput(plan, result.Decoded.Text)
			if parseErr != nil {
				s.requestLog(request, account.ID(), resolution.Resolved.ID, result.ProfileVersion, started, attempt+1, parseErr)
				return domain.GenerateResponse{}, s.safeRuntimeError(parseErr, request.RequestID, account.ID())
			}
			result.Decoded.Text = parsed.Text
			response := mapGenerateResponse(request, account.ID(), resolution.RequestedModel, resolution.Resolved, result)
			for _, call := range parsed.Calls {
				callCopy := call
				response.Output = append(response.Output, domain.Part{Type: domain.PartTypeToolCall, ToolCall: &callCopy})
			}
			s.requestLog(request, account.ID(), resolution.Resolved.ID, result.ProfileVersion, started, attempt+1, nil)
			if err := response.Validate(); err != nil {
				return domain.GenerateResponse{}, s.safeRuntimeError(err, request.RequestID, account.ID())
			}
			return response, nil
		}
		response := mapGenerateResponse(request, account.ID(), resolution.RequestedModel, resolution.Resolved, result)
		s.requestLog(request, account.ID(), resolution.Resolved.ID, result.ProfileVersion, started, 1, nil)
		if err := response.Validate(); err != nil {
			return domain.GenerateResponse{}, s.safeRuntimeError(err, request.RequestID, account.ID())
		}
		return response, nil
	}
	if lastErr == nil {
		lastErr = errors.New("runtime request could not be selected")
	}
	s.requestLog(request, "", "", "", started, 0, lastErr)
	return domain.GenerateResponse{}, s.safeRuntimeError(lastErr, request.RequestID, "")
}

func mapGenerateResponse(request domain.GenerateRequest, accountID, requested string, resolved domain.ResolvedModel, result geminiweb.ProviderGenerateResult) domain.GenerateResponse {
	response := domain.NewGenerateResponse(request.RequestID)
	response.ResolvedAccountID = accountID
	response.RequestedModel = requested
	response.ResolvedModel = resolved.ID
	if result.Decoded.Text != "" {
		response.Output = append(response.Output, domain.Part{Type: domain.PartTypeText, Text: result.Decoded.Text})
	}
	if result.Decoded.ConversationID != "" {
		response.Conversation = conversationFromDecoded(accountID, resolved.ID, result.ProfileVersion, result.Decoded)
	}
	return response
}

func conversationFromDecoded(accountID, modelID, profile string, decoded geminiweb.DecodedGenerateResponse) *domain.ConversationState {
	if decoded.ConversationID == "" {
		return nil
	}
	return &domain.ConversationState{AccountID: accountID, ConversationID: decoded.ConversationID, ResponseID: decoded.ResponseID, ChoiceID: decoded.ChoiceID, ModelID: modelID, ProfileVersion: profile}
}
