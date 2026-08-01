# Gemini Web Runtime

Internal Go runtime foundation for the fixed gemini_web_reverse engine.

Phase 0 and Phase 1 are complete. The repository currently provides
reverse-only guardrails, canonical domain contracts, an internal OpenAPI
contract, unit tests, and CI scans. It does not make Gemini network requests,
load credentials, or expose inference endpoints.

## Local verification

- go test ./...
- go vet ./...
- bash scripts/check-forbidden-deps.sh
- bash scripts/check-forbidden-hosts.sh
- go build ./cmd/runtime

The Phase 0 configuration loader accepts JSON. It rejects alternate engines,
provider configuration, and official-provider key fields before startup.
