# Docker delivery boundary

The Compose service is intentionally internal-only: it uses expose rather than
ports and attaches to an internal backend network plus an operator-provisioned
controlled-egress network. A backend that needs this runtime joins
gwr-runtime-private; do not publish the runtime port to a production host.

The controlled-egress network is a mandatory platform control, not a normal
Docker bridge. It must allow only the runtime's concrete reverse, supporting
account, upload, and trusted media hosts on TCP 443, and must deny official
Gemini/Vertex endpoints and every other AI provider. If that firewall or egress
gateway is not present, do not use this Compose file for production.

Provide three operator-managed files only through the required Compose secret
variables:

- GWR_INFERENCE_TOKEN_FILE
- GWR_ADMIN_TOKEN_FILE
- GWR_PRIMARY_CREDENTIAL_FILE

The files are mounted read-only under /run/secrets. Do not put their values in
environment variables, compose overrides, command history, image layers, or
the runtime JSON template. The template has one account shard, gwr-01. Horizontal
scaling requires mutually exclusive account shards or a separately approved
distributed lease design.

Docker build, Compose configuration validation, and container scans are deferred
to Phase 12.
