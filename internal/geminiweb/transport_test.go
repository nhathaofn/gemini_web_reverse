package geminiweb

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"gemini-web-runtime/internal/domain"
)

func TestReverseTransportBuildsFixedHostAuthenticatedRequest(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	transport, err := NewReverseTransport(ReverseTransportConfig{
		AccountID: "primary",
		AuthUser:  "1",
		Now:       func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	credential := testCredential(t, `{"cookie":"SID=test-session; SAPISID=test-sapisid"}`)
	target := &url.URL{Scheme: "https", Host: geminiWebHost, Path: "/app"}
	request, err := transport.buildHTTPRequest(context.Background(), ReverseRequest{
		Method:      http.MethodPost,
		URL:         target,
		ContentType: "application/x-www-form-urlencoded",
	}, credential, "1")
	if err != nil {
		t.Fatalf("buildHTTPRequest() error = %v", err)
	}
	if got, want := request.Header.Get("X-Goog-AuthUser"), "1"; got != want {
		t.Fatalf("auth user header = %q, want %q", got, want)
	}
	if !strings.Contains(request.Header.Get("Cookie"), "SID=test-session") {
		t.Fatal("transport did not attach the account cookie snapshot")
	}
	if got := request.Header.Get("Authorization"); !strings.HasPrefix(got, "SAPISIDHASH 1700000000_") {
		t.Fatalf("authorization header has unexpected protocol shape: %q", got)
	}
	if got, want := request.URL.Hostname(), geminiWebHost; got != want {
		t.Fatalf("reverse host = %q, want %q", got, want)
	}
}

func TestReverseTransportRejectsUntrustedHostAndReservedHeaders(t *testing.T) {
	transport, err := NewReverseTransport(ReverseTransportConfig{AccountID: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := testSnapshot(t, `{"cookie":"SID=test-session"}`)
	_, err = transport.Do(context.Background(), ReverseRequest{
		Method: http.MethodGet,
		URL:    &url.URL{Scheme: "https", Host: "not-gemini.example.test", Path: "/"},
	}, snapshot)
	if err == nil {
		t.Fatal("Do() accepted an untrusted host")
	}
	_, err = transport.Do(context.Background(), ReverseRequest{
		Method: http.MethodGet,
		URL:    &url.URL{Scheme: "https", Host: geminiWebHost, Path: "/app"},
		Headers: http.Header{
			"Cookie": {"caller-value"},
		},
	}, snapshot)
	if err == nil {
		t.Fatal("Do() accepted caller-supplied cookie header")
	}
}

func TestReverseTransportMapsStatusAndDoesNotFollowRedirect(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		status int
		code   domain.ErrorCode
	}{
		{name: "rate limited", status: http.StatusTooManyRequests, code: domain.ErrorUpstreamRateLimited},
		{name: "redirect", status: http.StatusFound, code: domain.ErrorUpstreamForbidden},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			transport, err := NewReverseTransport(ReverseTransportConfig{
				AccountID: "primary",
				RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: testCase.status,
						Header:     http.Header{"Location": {"https://not-gemini.example.test/"}},
						Body:       io.NopCloser(strings.NewReader("ignored")),
						Request:    request,
					}, nil
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = transport.Do(context.Background(), ReverseRequest{
				Method: http.MethodGet,
				URL:    &url.URL{Scheme: "https", Host: geminiWebHost, Path: "/app"},
			}, testSnapshot(t, `{"cookie":"SID=test-session"}`))
			var transportErr *ReverseTransportError
			if !errors.As(err, &transportErr) || transportErr.Code != testCase.code {
				t.Fatalf("Do() error = %v, want code %q", err, testCase.code)
			}
		})
	}
}

func TestReverseTransportHonorsContextCancellation(t *testing.T) {
	transport, err := NewReverseTransport(ReverseTransportConfig{
		AccountID: "primary",
		RoundTripper: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			<-request.Context().Done()
			return nil, request.Context().Err()
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = transport.Do(ctx, ReverseRequest{
		Method: http.MethodGet,
		URL:    &url.URL{Scheme: "https", Host: geminiWebHost, Path: "/app"},
	}, testSnapshot(t, `{"cookie":"SID=test-session"}`))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Do() error = %v, want context.Canceled", err)
	}
}

func testCredential(t *testing.T, data string) Credential {
	t.Helper()
	credential, err := ParseCredential([]byte(data))
	if err != nil {
		t.Fatalf("ParseCredential() error = %v", err)
	}
	return credential
}

func testSnapshot(t *testing.T, data string) *CredentialSnapshot {
	t.Helper()
	return &CredentialSnapshot{credential: testCredential(t, data)}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
