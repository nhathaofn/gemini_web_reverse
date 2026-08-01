package protocol

// currentProfile is deliberately a single immutable profile. Adding a
// profile registry, runtime profile selection, or automatic upstream repair
// would violate the reverse-runtime architecture.
var currentProfile ProtocolProfile = profileV1{}

// Current returns the one reviewed protocol profile used by production.
func Current() ProtocolProfile { return currentProfile }
