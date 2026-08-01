package geminiweb

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"
	"unicode"

	"gemini-web-runtime/internal/domain"
	"gemini-web-runtime/internal/security"
)

const (
	defaultUploadMaxFiles       = 10
	defaultUploadMaxFileBytes   = 20 * 1024 * 1024
	defaultUploadMaxTotalBytes  = 50 * 1024 * 1024
	hardUploadMaxFileBytes      = 50 * 1024 * 1024
	defaultUploadRequestTimeout = 60 * time.Second
	maxUploadResponseBytes      = 4 << 10
)

// UploadLimits is the account-local input policy used by the one concrete
// Gemini Web provider. It is not an external storage or provider setting.
type UploadLimits struct {
	MaxFiles      int
	MaxFileBytes  int64
	MaxTotalBytes int64
}

type normalizedUploadLimits struct {
	maxFiles      int
	maxFileBytes  int64
	maxTotalBytes int64
}

func normalizeUploadLimits(limits UploadLimits) (normalizedUploadLimits, error) {
	if limits.MaxFiles == 0 {
		limits.MaxFiles = defaultUploadMaxFiles
	}
	if limits.MaxFileBytes == 0 {
		limits.MaxFileBytes = defaultUploadMaxFileBytes
	}
	if limits.MaxTotalBytes == 0 {
		limits.MaxTotalBytes = defaultUploadMaxTotalBytes
	}
	if limits.MaxFiles <= 0 || limits.MaxFileBytes <= 0 || limits.MaxFileBytes > hardUploadMaxFileBytes || limits.MaxTotalBytes <= 0 || limits.MaxTotalBytes < limits.MaxFileBytes {
		return normalizedUploadLimits{}, fmt.Errorf("Gemini Web upload limits are invalid")
	}
	return normalizedUploadLimits{
		maxFiles:      limits.MaxFiles,
		maxFileBytes:  limits.MaxFileBytes,
		maxTotalBytes: limits.MaxTotalBytes,
	}, nil
}

// UploadError never carries data, a filename, upload response text, or a
// private upload reference in its public error string.
type UploadError struct {
	Code   domain.ErrorCode
	Reason string
}

func (e *UploadError) Error() string {
	if e == nil {
		return "Gemini Web upload failed"
	}
	return "Gemini Web upload failed: " + string(e.Code)
}

func uploadError(code domain.ErrorCode, reason string) error {
	return &UploadError{Code: code, Reason: reason}
}

var allowedInputMIMETypes = map[string]struct{}{
	"application/pdf": {},
	"image/gif":       {},
	"image/jpeg":      {},
	"image/png":       {},
	"image/webp":      {},
	"text/plain":      {},
}

// materializeInlineData converts only canonical inline base64 values into
// account-bound Gemini Web file references. Existing FileRef values are
// assumed to have originated from the internal materialization flow but are
// still count/MIME checked. No remote URL is accepted by the canonical DTO.
func (p *GeminiWebReverseProvider) materializeInlineData(ctx context.Context, request domain.GenerateRequest) (domain.GenerateRequest, error) {
	if p == nil {
		return domain.GenerateRequest{}, &ReverseTransportError{Code: domain.ErrorAccountUnavailable}
	}
	if err := ctx.Err(); err != nil {
		return domain.GenerateRequest{}, err
	}
	materialized := request
	materialized.Input = make([]domain.Message, len(request.Input))
	fileCount := 0
	var totalBytes int64
	for messageIndex, message := range request.Input {
		materialized.Input[messageIndex] = message
		materialized.Input[messageIndex].Parts = make([]domain.Part, len(message.Parts))
		for partIndex, part := range message.Parts {
			materialized.Input[messageIndex].Parts[partIndex] = part
			switch part.Type {
			case domain.PartTypeFileRef:
				if part.FileRef == nil {
					return domain.GenerateRequest{}, uploadError(domain.ErrorInvalidRequest, "file reference is missing")
				}
				fileCount++
				if fileCount > p.uploadLimits.maxFiles {
					return domain.GenerateRequest{}, uploadError(domain.ErrorInvalidRequest, "file count exceeds configured limit")
				}
				mimeType, err := normalizeAllowedInputMIME(part.FileRef.MIMEType)
				if err != nil {
					return domain.GenerateRequest{}, err
				}
				fileRef := *part.FileRef
				fileRef.MIMEType = mimeType
				materialized.Input[messageIndex].Parts[partIndex].FileRef = &fileRef
			case domain.PartTypeInlineData:
				if part.InlineData == nil {
					return domain.GenerateRequest{}, uploadError(domain.ErrorInvalidRequest, "inline data is missing")
				}
				fileCount++
				if fileCount > p.uploadLimits.maxFiles {
					return domain.GenerateRequest{}, uploadError(domain.ErrorInvalidRequest, "file count exceeds configured limit")
				}
				data, err := decodeInlineBase64(part.InlineData.Data, p.uploadLimits.maxFileBytes)
				if err != nil {
					return domain.GenerateRequest{}, err
				}
				if err := security.CheckSizeAtMost(totalBytes+int64(len(data)), p.uploadLimits.maxTotalBytes); err != nil {
					return domain.GenerateRequest{}, uploadError(domain.ErrorInvalidRequest, "total inline data exceeds configured limit")
				}
				totalBytes += int64(len(data))
				mimeType, err := validateDeclaredAndDetectedMIME(part.InlineData.MIMEType, data)
				if err != nil {
					return domain.GenerateRequest{}, err
				}
				name := generatedUploadName(fileCount, mimeType)
				fileID, err := p.uploadInlineFile(ctx, name, mimeType, data)
				if err != nil {
					return domain.GenerateRequest{}, err
				}
				materialized.Input[messageIndex].Parts[partIndex] = domain.Part{
					Type: domain.PartTypeFileRef,
					FileRef: &domain.FileRef{
						ID:       fileID,
						Name:     name,
						MIMEType: mimeType,
					},
				}
			}
		}
	}
	return materialized, nil
}

func decodeInlineBase64(value string, maxBytes int64) ([]byte, error) {
	encoded := strings.TrimSpace(value)
	if encoded == "" || maxBytes <= 0 {
		return nil, uploadError(domain.ErrorInvalidRequest, "inline data is missing")
	}
	// The encoded bound is checked before DecodeString allocates the decoded
	// buffer. The extra four bytes permits standard padding at the boundary.
	maxEncodedBytes := ((maxBytes + 2) / 3 * 4) + 4
	if int64(len(encoded)) > maxEncodedBytes {
		return nil, uploadError(domain.ErrorInvalidRequest, "inline data exceeds configured file limit")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(encoded)
	}
	if err != nil {
		return nil, uploadError(domain.ErrorInvalidRequest, "inline data is not valid base64")
	}
	if err := security.CheckSizeAtMost(int64(len(data)), maxBytes); err != nil || len(data) == 0 {
		return nil, uploadError(domain.ErrorInvalidRequest, "inline data exceeds configured file limit")
	}
	return data, nil
}

func validateDeclaredAndDetectedMIME(declared string, data []byte) (string, error) {
	declaredMIME, err := normalizeAllowedInputMIME(declared)
	if err != nil {
		return "", err
	}
	detectedMIME, err := normalizeAllowedInputMIME(http.DetectContentType(data))
	if err != nil {
		return "", uploadError(domain.ErrorInvalidRequest, "inline data MIME type is not allowed")
	}
	if declaredMIME != detectedMIME {
		return "", uploadError(domain.ErrorInvalidRequest, "inline data MIME type does not match its bytes")
	}
	return detectedMIME, nil
}

func normalizeAllowedInputMIME(value string) (string, error) {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(value))
	if err != nil {
		return "", uploadError(domain.ErrorInvalidRequest, "file MIME type is invalid")
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType == "image/jpg" {
		mediaType = "image/jpeg"
	}
	if _, allowed := allowedInputMIMETypes[mediaType]; !allowed {
		return "", uploadError(domain.ErrorInvalidRequest, "file MIME type is not allowed")
	}
	return mediaType, nil
}

func generatedUploadName(index int, mimeType string) string {
	extension := ".bin"
	switch mimeType {
	case "application/pdf":
		extension = ".pdf"
	case "image/gif":
		extension = ".gif"
	case "image/jpeg":
		extension = ".jpg"
	case "image/png":
		extension = ".png"
	case "image/webp":
		extension = ".webp"
	case "text/plain":
		extension = ".txt"
	}
	return fmt.Sprintf("runtime-upload-%d%s", index, extension)
}

func (p *GeminiWebReverseProvider) uploadInlineFile(ctx context.Context, name, mimeType string, data []byte) (string, error) {
	session, credential, err := p.currentReverseBinding(ctx)
	if err != nil {
		return "", err
	}
	body, contentType, err := buildContentPushBody(name, mimeType, data)
	if err != nil {
		return "", uploadError(domain.ErrorUploadFailed, "could not encode content-push body")
	}
	response, err := p.client.transport.Do(ctx, ReverseRequest{
		Method:      http.MethodPost,
		URL:         &url.URL{Scheme: "https", Host: contentPushHost, Path: "/upload"},
		Body:        body,
		ContentType: contentType,
		Headers: http.Header{
			"Push-ID":     []string{session.pushIDValue()},
			"X-Tenant-Id": []string{"bard-storage"},
		},
		Timeout: defaultUploadRequestTimeout,
	}, credential)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	result, err := security.ReadAllAtMost(response.Body, maxUploadResponseBytes)
	if err != nil {
		return "", uploadError(domain.ErrorUploadFailed, "content-push response exceeded its safety limit")
	}
	fileID := strings.TrimSpace(string(result))
	if !validUploadedFileID(fileID) {
		return "", uploadError(domain.ErrorUploadFailed, "content-push response did not contain a valid file reference")
	}
	return fileID, nil
}

func buildContentPushBody(name, mimeType string, data []byte) (*bytes.Buffer, string, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	disposition := mime.FormatMediaType("form-data", map[string]string{
		"name":     "file",
		"filename": name,
	})
	if disposition == "" {
		return nil, "", fmt.Errorf("format content disposition")
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", disposition)
	header.Set("Content-Type", mimeType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(data); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return &body, writer.FormDataContentType(), nil
}

func validUploadedFileID(value string) bool {
	if value == "" {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) || unicode.IsSpace(character) {
			return false
		}
	}
	return true
}
