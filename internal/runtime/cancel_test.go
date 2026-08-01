package runtime

import (
	"context"
	"testing"
)

func TestCancelOnlyCancelsAnActiveRegisteredRequest(t *testing.T) {
	service := &Service{cancels: make(map[string]context.CancelFunc)}
	ctx, cancel := context.WithCancel(context.Background())
	service.registerRequest("request-1", cancel)
	if service.Cancel("missing") {
		t.Fatal("Cancel(missing) unexpectedly succeeded")
	}
	if !service.Cancel("request-1") {
		t.Fatal("Cancel(request-1) = false")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("registered request context was not canceled")
	}
	service.unregisterRequest("request-1")
	if service.Cancel("request-1") {
		t.Fatal("Cancel(request-1) succeeded after unregister")
	}
}
