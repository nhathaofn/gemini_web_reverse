package observability

import (
	"runtime/debug"
	"strings"
)

// ApplyRuntimeSafety disables Go runtime traceback diagnostics in production.
// Credential/session snapshots live in process memory, so a diagnostic crash
// path must not be available as an accidental serialization channel. There is
// no corresponding debug endpoint in the fixed internal API route inventory.
func ApplyRuntimeSafety(environment string) {
	if strings.TrimSpace(environment) != "production" {
		return
	}
	setRuntimeTraceback("none")
}

var setRuntimeTraceback = debug.SetTraceback
