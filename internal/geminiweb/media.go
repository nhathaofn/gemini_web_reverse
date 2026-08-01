package geminiweb

import (
	"context"
	"encoding/base64"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/security"
)

const (
	defaultGeneratedMediaTimeout = 2 * time.Minute
	maxGeneratedMediaBytes       = 50 << 20
	maxGeneratedMediaTotalBytes  = 50 << 20
	maxGeneratedMediaItems       = 10
	maxGeneratedMediaRedirects   = 5
)

// MediaFetchError is deliberately value-free. It provides a stable canonical
// failure code without disclosing an upstream URL, redirect location, media
// bytes, or credential context.
type MediaFetchError struct {
	Code   domain.ErrorCode
	Reason string
}

func (e *MediaFetchError) Error() string {
	if e == nil {
		return "Gemini Web generated media fetch failed"
	}
	return "Gemini Web generated media fetch failed: " + string(e.Code)
}

func mediaFetchError(code domain.ErrorCode, reason string) error {
	return &MediaFetchError{Code: code, Reason: reason}
}

var allowedGeneratedMediaMIMETypes = map[string]struct{}{
	"image/gif":  {},
	"image/jpeg": {},
	"image/png":  {},
	"image/webp": {},
}

// fetchGeneratedMedia converts structured, already-decoded private metadata
// into safe canonical base64 media. It never returns the private source URL.
func (p *GeminiWebReverseProvider) fetchGeneratedMedia(ctx context.Context, metadata []GeneratedMediaMetadata, credential *CredentialSnapshot) ([]domain.Media, error) {
	if len(metadata) == 0 {
		return nil, nil
	}
	if len(metadata) > maxGeneratedMediaItems {
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media count exceeds configured safety limit")
	}
	if p == nil || p.client == nil || p.client.transport == nil || credential == nil {
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media reverse transport is unavailable")
	}
	ctx = providerContext(ctx)
	media := make([]domain.Media, 0, len(metadata))
	var totalBytes int64
	for _, item := range metadata {
		declaredMIME, err := normalizeGeneratedMediaMIME(item.MIMEType)
		if err != nil {
			return nil, err
		}
		bytes, actualMIME, err := p.fetchOneGeneratedMedia(ctx, item.URI, declaredMIME, credential)
		if err != nil {
			return nil, err
		}
		if totalBytes+int64(len(bytes)) > maxGeneratedMediaTotalBytes {
			return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media total exceeds configured safety limit")
		}
		totalBytes += int64(len(bytes))
		media = append(media, domain.Media{
			Base64:    base64.StdEncoding.EncodeToString(bytes),
			MIMEType:  actualMIME,
			SizeBytes: int64(len(bytes)),
			Source:    security.GeneratedMediaSource,
		})
	}
	return media, nil
}

func normalizeGeneratedMediaMIME(value string) (string, error) {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(value))
	if err != nil {
		return "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media MIME type is invalid")
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType == "image/jpg" {
		mediaType = "image/jpeg"
	}
	if _, allowed := allowedGeneratedMediaMIMETypes[mediaType]; !allowed {
		return "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media MIME type is not allowed")
	}
	return mediaType, nil
}

func (p *GeminiWebReverseProvider) fetchOneGeneratedMedia(ctx context.Context, rawURL, declaredMIME string, credential *CredentialSnapshot) ([]byte, string, error) {
	target, err := security.ValidateGeneratedMediaURL(rawURL)
	if err != nil {
		return nil, "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media URL is not trusted")
	}
	for redirects := 0; ; redirects++ {
		response, err := p.doAuthenticatedGeneratedMediaGet(ctx, target, credential)
		if err != nil {
			return nil, "", err
		}
		if response.StatusCode >= http.StatusMultipleChoices && response.StatusCode < http.StatusBadRequest {
			location := response.Header.Get("Location")
			response.Body.Close()
			if redirects >= maxGeneratedMediaRedirects {
				return nil, "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media redirect limit exceeded")
			}
			target, err = security.ResolveGeneratedMediaRedirect(target, location)
			if err != nil {
				return nil, "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media redirect is not trusted")
			}
			continue
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusRequestTimeout || response.StatusCode == http.StatusGatewayTimeout {
				return nil, "", classifyReverseStatus(response.StatusCode)
			}
			return nil, "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media endpoint returned an unexpected status")
		}
		actualMIME, err := normalizeGeneratedMediaMIME(response.Header.Get("Content-Type"))
		if err != nil {
			response.Body.Close()
			return nil, "", err
		}
		if actualMIME != declaredMIME {
			response.Body.Close()
			return nil, "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media response MIME does not match structured metadata")
		}
		data, err := security.ReadAllAtMost(response.Body, maxGeneratedMediaBytes)
		response.Body.Close()
		if err != nil || len(data) == 0 {
			return nil, "", mediaFetchError(domain.ErrorMediaFetchFailed, "generated media response is empty or exceeds its safety limit")
		}
		return data, actualMIME, nil
	}
}

// doAuthenticatedGeneratedMediaGet is a fixed Gemini Web media transport,
// not a general downloader. The caller validates target before this function
// constructs an HTTP request, and every redirect is validated before it calls
// this function again. This prevents credential forwarding to an untrusted
// redirect host.
func (p *GeminiWebReverseProvider) doAuthenticatedGeneratedMediaGet(ctx context.Context, target *url.URL, credential *CredentialSnapshot) (*http.Response, error) {
	if p == nil || p.client == nil || p.client.transport == nil || credential == nil {
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media reverse transport is unavailable")
	}
	if target == nil {
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media URL is not trusted")
	}
	if _, err := security.ValidateGeneratedMediaURL(target.String()); err != nil {
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media URL is not trusted")
	}
	authUser, err := p.client.transport.effectiveAuthUser("", credential.credentialValue())
	if err != nil {
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media account binding is invalid")
	}
	proxy, err := p.client.transport.effectiveProxy(credential.credentialValue())
	if err != nil {
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "generated media proxy is invalid")
	}
	requestContext, cancel := context.WithTimeout(providerContext(ctx), defaultGeneratedMediaTimeout)
	request, err := p.client.transport.buildHTTPRequest(requestContext, ReverseRequest{
		Method: http.MethodGet,
		URL:    target,
		Headers: http.Header{
			"Accept": []string{"image/*"},
		},
	}, credential.credentialValue(), authUser)
	if err != nil {
		cancel()
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "could not construct generated media request")
	}
	client, err := p.client.transport.newHTTPClient(proxy)
	if err != nil {
		cancel()
		return nil, mediaFetchError(domain.ErrorMediaFetchFailed, "could not create generated media transport")
	}
	response, err := client.Do(request)
	if err != nil {
		cancel()
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if requestContext.Err() == context.DeadlineExceeded {
			return nil, &ReverseTransportError{Code: domain.ErrorUpstreamTimeout, Retryable: true}
		}
		return nil, &ReverseTransportError{Code: domain.ErrorInternal, Retryable: true}
	}
	response.Body = &cancelOnCloseReadCloser{ReadCloser: response.Body, cancel: cancel}
	return response, nil
}
