// Package security contains narrow, reusable guards for data that crosses a
// reverse-protocol boundary. It never owns credentials or an alternate HTTP
// client.
package security

import (
	"fmt"
	"io"
)

// BodyLimitError carries only the configured limit; it never includes a body
// fragment or an observed payload size that could be sensitive.
type BodyLimitError struct {
	Limit int64
}

func (e *BodyLimitError) Error() string {
	if e == nil {
		return "body exceeds the configured safety limit"
	}
	return fmt.Sprintf("body exceeds the configured safety limit of %d bytes", e.Limit)
}

// CheckSizeAtMost rejects a value before allocation/copy when it cannot fit
// the configured policy. A zero or negative limit is a programming/config
// error and never means unlimited input.
func CheckSizeAtMost(size, limit int64) error {
	if limit <= 0 || size < 0 || size > limit {
		return &BodyLimitError{Limit: limit}
	}
	return nil
}

// ReadAllAtMost reads an entire trusted response only when it fits exactly
// within limit. It never returns a prefix of oversized input as success.
func ReadAllAtMost(reader io.Reader, limit int64) ([]byte, error) {
	if reader == nil || limit <= 0 {
		return nil, &BodyLimitError{Limit: limit}
	}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, &BodyLimitError{Limit: limit}
	}
	return data, nil
}
