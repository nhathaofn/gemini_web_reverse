package observability

import "testing"

func TestApplyRuntimeSafetyDisablesProductionTracebackOnly(t *testing.T) {
	original := setRuntimeTraceback
	defer func() { setRuntimeTraceback = original }()
	values := make([]string, 0, 1)
	setRuntimeTraceback = func(value string) { values = append(values, value) }
	ApplyRuntimeSafety("development")
	ApplyRuntimeSafety("production")
	if len(values) != 1 || values[0] != "none" {
		t.Fatalf("traceback values = %v, want [none]", values)
	}
}
