package geminiweb

import "gemini-web-runtime/internal/geminiweb/protocol"

// ActiveProtocolProfileHealthy exposes only a boolean readiness fact. Private
// profile fields, hostnames, and positional protocol constants remain inside
// geminiweb/protocol.
func ActiveProtocolProfileHealthy() bool {
	return protocol.Current().Validate() == nil
}

// ActiveProtocolProfileName returns the reviewed profile's public version
// label only. It is safe for canonical conversation state and structured
// operational logs; no host, token, field index, or payload fact is exposed.
func ActiveProtocolProfileName() string {
	return protocol.Current().Name()
}
