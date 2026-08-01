package geminiweb

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// CredentialPermissionPolicy controls whether a permission finding prevents a
// snapshot from loading. Strict is the safe default. Warn exists only for a
// consciously selected local-development migration and never changes a
// malformed file into a usable credential.
type CredentialPermissionPolicy string

const (
	CredentialPermissionsStrict CredentialPermissionPolicy = "strict"
	CredentialPermissionsWarn   CredentialPermissionPolicy = "warn"
)

type CredentialStoreOptions struct {
	PermissionPolicy CredentialPermissionPolicy
	OnWarning        func(error)
	Now              func() time.Time
}

// CredentialPermissionError contains no credential material.
type CredentialPermissionError struct {
	Target string
}

func (e *CredentialPermissionError) Error() string {
	return "credential secret permissions are unsafe: " + e.Target
}

// CredentialStore reads an operator-provisioned secret file and atomically
// publishes immutable snapshots. It never writes or caches credential data.
type CredentialStore struct {
	path      string
	policy    CredentialPermissionPolicy
	onWarning func(error)
	now       func() time.Time

	mu        sync.Mutex
	snapshot  atomic.Pointer[CredentialSnapshot]
	signature credentialFileSignature
	temporary bool
}

// PublishTemporary publishes a parsed credential supplied by an explicitly
// enabled local handoff. It never writes the source file and invalidates the
// file signature so the in-memory overlay cannot be mistaken for file state.
func (s *CredentialStore) PublishTemporary(data []byte) (*CredentialSnapshot, error) {
	if s == nil {
		return nil, &CredentialError{Code: CredentialMissingMaterial}
	}
	credential, err := ParseCredential(data)
	if err != nil {
		return nil, err
	}
	snapshot := &CredentialSnapshot{
		credential: credential,
		version:    credentialVersion(credential),
		loadedAt:   s.now().UTC(),
		sourceSize: int64(len(data)),
		temporary:  true,
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.snapshot.Load()
	s.snapshot.Store(snapshot)
	s.signature = credentialFileSignature{}
	s.temporary = true
	return previous, nil
}

// Restore publishes the previous opaque snapshot after a failed temporary
// bootstrap. It does not expose or mutate credential fields.
func (s *CredentialStore) Restore(snapshot *CredentialSnapshot) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot.Store(snapshot)
	s.signature = credentialFileSignature{}
	s.temporary = snapshot != nil && snapshot.temporary
}

// Clear removes the in-memory credential snapshot. The operator source file
// is untouched and can be loaded explicitly by ReloadCredentials.
func (s *CredentialStore) Clear() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot.Store(nil)
	s.signature = credentialFileSignature{}
	s.temporary = false
}

type credentialFileSignature struct {
	modTime time.Time
	size    int64
	valid   bool
}

func NewCredentialStore(path string, options CredentialStoreOptions) (*CredentialStore, error) {
	if path == "" {
		return nil, fmt.Errorf("credential file path is required")
	}
	policy := options.PermissionPolicy
	if policy == "" {
		policy = CredentialPermissionsStrict
	}
	if policy != CredentialPermissionsStrict && policy != CredentialPermissionsWarn {
		return nil, fmt.Errorf("unknown credential permission policy")
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &CredentialStore{
		path:      path,
		policy:    policy,
		onWarning: options.OnWarning,
		now:       now,
	}, nil
}

// Load force-loads the current file. A failed load leaves the previously
// published snapshot untouched.
func (s *CredentialStore) Load() (*CredentialSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// ReloadIfChanged only re-reads when the file's mtime or size changes. The
// returned boolean reports whether a new snapshot was published.
func (s *CredentialStore) ReloadIfChanged() (*CredentialSnapshot, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.temporary {
		return s.snapshot.Load(), false, nil
	}

	info, err := os.Stat(s.path)
	if err != nil {
		return s.snapshot.Load(), false, fmt.Errorf("stat credential file: %w", err)
	}
	signature := signatureFor(info)
	if current := s.snapshot.Load(); current != nil && s.signature.valid && signaturesEqual(s.signature, signature) {
		return current, false, nil
	}
	snapshot, err := s.loadLockedWithInfo(info)
	if err != nil {
		return s.snapshot.Load(), false, err
	}
	return snapshot, true, nil
}

// Snapshot is lock-free and safe for an in-flight request to retain until it
// completes. No mutation occurs after the pointer is published. The snapshot's
// credential material stays package-private.
func (s *CredentialStore) Snapshot() (*CredentialSnapshot, bool) {
	snapshot := s.snapshot.Load()
	return snapshot, snapshot != nil
}

// PublishRotatedPSIDTS records a rotation result only in memory. The operator
// secret source is never overwritten, and compare-and-swap ensures a rotation
// cannot replace a newer file-backed snapshot that arrived concurrently.
func (s *CredentialStore) PublishRotatedPSIDTS(expected *CredentialSnapshot, rawValue string) (*CredentialSnapshot, bool, error) {
	if expected == nil {
		return nil, false, &CredentialError{Code: CredentialMissingMaterial}
	}
	pairs, err := parseCookieHeader(expected.credentialValue().cookieHeaderValue())
	if err != nil {
		return nil, false, err
	}
	delete(pairs, cookieSecure1PSIDTS)
	if err := mergeNamedCookie(pairs, cookieSecure1PSIDTS, rawValue); err != nil {
		return nil, false, err
	}
	updatedCredential, err := credentialFromValues(
		canonicalCookieHeader(pairs),
		"",
		"",
		"",
		expected.credentialValue().authUserValue(),
		expected.credentialValue().proxyValue(),
	)
	if err != nil {
		return nil, false, err
	}
	updated := &CredentialSnapshot{
		credential:    updatedCredential,
		version:       credentialVersion(updatedCredential),
		loadedAt:      s.now().UTC(),
		sourceModTime: expected.sourceModTime,
		sourceSize:    expected.sourceSize,
	}
	if expected.version == updated.version {
		return expected, false, nil
	}
	if s.snapshot.CompareAndSwap(expected, updated) {
		return updated, true, nil
	}
	current := s.snapshot.Load()
	return current, false, nil
}

func (s *CredentialStore) loadLocked() (*CredentialSnapshot, error) {
	info, err := os.Stat(s.path)
	if err != nil {
		return nil, fmt.Errorf("stat credential file: %w", err)
	}
	return s.loadLockedWithInfo(info)
}

func (s *CredentialStore) loadLockedWithInfo(info os.FileInfo) (*CredentialSnapshot, error) {
	if err := s.validatePermissions(info); err != nil {
		if s.policy == CredentialPermissionsStrict {
			return nil, err
		}
		if s.onWarning != nil {
			s.onWarning(err)
		}
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, fmt.Errorf("read credential file: %w", err)
	}
	// Do not publish a snapshot assembled across a concurrent secret-file
	// replacement. A later reload will safely retry from the new complete file.
	afterReadInfo, err := os.Stat(s.path)
	if err != nil {
		return nil, fmt.Errorf("stat credential file after read: %w", err)
	}
	if !signaturesEqual(signatureFor(info), signatureFor(afterReadInfo)) {
		return nil, fmt.Errorf("credential file changed during read")
	}
	credential, err := ParseCredential(data)
	if err != nil {
		return nil, err
	}
	snapshot := &CredentialSnapshot{
		credential:    credential,
		version:       credentialVersion(credential),
		loadedAt:      s.now().UTC(),
		sourceModTime: afterReadInfo.ModTime().UTC(),
		sourceSize:    afterReadInfo.Size(),
	}
	s.snapshot.Store(snapshot)
	s.signature = signatureFor(afterReadInfo)
	s.temporary = false
	return snapshot, nil
}

func (s *CredentialStore) validatePermissions(info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return &CredentialPermissionError{Target: "file must be regular"}
	}
	// Windows does not expose POSIX 0600/0700 semantics through os.FileMode.
	// The file is still parsed atomically; deployment policy enforces the ACL.
	if runtime.GOOS == "windows" {
		return nil
	}
	if info.Mode().Perm() != 0o600 {
		return &CredentialPermissionError{Target: "file must be mode 0600"}
	}
	directory, err := os.Stat(filepath.Dir(s.path))
	if err != nil {
		return fmt.Errorf("stat credential directory: %w", err)
	}
	if !directory.IsDir() || directory.Mode().Perm() != 0o700 {
		return &CredentialPermissionError{Target: "directory must be mode 0700"}
	}
	return nil
}

func signatureFor(info os.FileInfo) credentialFileSignature {
	return credentialFileSignature{
		modTime: info.ModTime().UTC(),
		size:    info.Size(),
		valid:   true,
	}
}

func signaturesEqual(left, right credentialFileSignature) bool {
	return left.valid && right.valid && left.size == right.size && left.modTime.Equal(right.modTime)
}
