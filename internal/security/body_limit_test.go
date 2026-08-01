package security

import (
	"errors"
	"strings"
	"testing"
)

func TestReadAllAtMostNeverReturnsOversizedPrefix(t *testing.T) {
	data, err := ReadAllAtMost(strings.NewReader("four"), 4)
	if err != nil || string(data) != "four" {
		t.Fatalf("ReadAllAtMost exact limit = %q, %v", data, err)
	}
	data, err = ReadAllAtMost(strings.NewReader("five!"), 4)
	var limitErr *BodyLimitError
	if !errors.As(err, &limitErr) || data != nil {
		t.Fatalf("ReadAllAtMost oversized = %q, %v; want nil BodyLimitError", data, err)
	}
}

func TestCheckSizeAtMostRejectsInvalidLimits(t *testing.T) {
	for _, tc := range []struct{ size, limit int64 }{{5, 4}, {-1, 4}, {0, 0}} {
		if err := CheckSizeAtMost(tc.size, tc.limit); err == nil {
			t.Fatalf("CheckSizeAtMost(%d, %d) unexpectedly succeeded", tc.size, tc.limit)
		}
	}
}
