package runtime

import (
	"context"
	"testing"

	"gemini-web-runtime/internal/accounts"
	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/models"
)

func emptyServiceForTest(t *testing.T) *Service {
	t.Helper()
	pool := accounts.NewPool(nil)
	registry, err := models.NewRegistry(models.RegistryConfig{})
	if err != nil {
		t.Fatal(err)
	}
	resolver, err := models.NewResolver(models.ResolverConfig{Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewService(ServiceConfig{AccountPool: pool, ModelResolver: resolver})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestGenerateValidatesBeforeAccountSelectionAndUsesFixedEngineOnError(t *testing.T) {
	service := emptyServiceForTest(t)
	_, err := service.Generate(context.Background(), domain.GenerateRequest{RequestID: "request-1"})
	if err == nil {
		t.Fatal("Generate() unexpectedly succeeded")
	}
	runtimeErr, ok := err.(*domain.RuntimeError)
	if !ok || runtimeErr.Code != domain.ErrorInvalidRequest || runtimeErr.Engine != domain.EngineGeminiWebReverse {
		t.Fatalf("Generate() error = %#v", err)
	}
}

func TestValidateStreamRequestRejectsNonStreamingBeforeProvider(t *testing.T) {
	service := emptyServiceForTest(t)
	request := domain.GenerateRequest{RequestID: "request-1", Options: domain.GenerateOptions{Stream: false}}
	err := service.ValidateStreamRequest(request)
	runtimeErr, ok := err.(*domain.RuntimeError)
	if !ok || runtimeErr.Code != domain.ErrorInvalidRequest || runtimeErr.Engine != domain.EngineGeminiWebReverse {
		t.Fatalf("ValidateStreamRequest() error = %#v", err)
	}
}
