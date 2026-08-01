# Deployment boundary

Gemini Web Runtime is an internal service. Its only production inference path
is the Gemini Web private reverse protocol implemented by the runtime binary.
This document describes the deployment controls that preserve that boundary;
it does not authorize a browser, an official Gemini API, a provider fallback,
or public exposure of the runtime.

## Required platform controls

Before deploying, the operator must provide all of the following.

- A release image identified by an approved immutable digest, built from the
  repository Dockerfile. The Kubernetes base uses the logical image name
  `gemini-web-runtime`; the release workflow must inject the real digest with
  Kustomize (`kustomize edit set image gemini-web-runtime="$GWR_RELEASE_IMAGE_DIGEST"`)
  before apply. A logical base name is not a published image and is never a
  deployable mutable tag.
- Operator-provisioned credential, inference-token, and admin-token secret
  files. Mount them read-only; never place their values in source, ConfigMaps,
  environment variables, build arguments, image layers, logs, traces, or
  deployment history.
- A private backend-to-runtime network path. The runtime Service is ClusterIP
  only and accepts TCP 4982 only from backend pods labelled
  `gwr.openai/role: runtime-client` in the backend namespace.
- Cilium with DNS proxy and CiliumNetworkPolicy enforcement for Kubernetes.
  Native Kubernetes NetworkPolicy cannot express an FQDN egress allowlist, so
  a cluster without this capability is fail-closed and is not a production
  target for these manifests.

The Docker Compose layout also keeps the runtime un-published. Its external
`controlled-egress` network must terminate at an operator-managed firewall or
egress gateway; an ordinary unrestricted bridge network is not sufficient.

## Exact runtime egress allowlist

The Cilium policy allows DNS and TCP 443 only to the concrete hosts used by the
current reverse transport and trusted media rules. No wildcard is permitted.

| Host | Purpose | Direct code evidence |
| --- | --- | --- |
| `gemini.google.com` | Gemini Web reverse request path | `internal/geminiweb/transport.go` |
| `accounts.google.com` | Session/bootstrap support | `internal/geminiweb/client.go` |
| `content-push.googleapis.com` | Reverse upload flow | `internal/geminiweb/upload.go` |
| `lh3.googleusercontent.com` | Trusted generated-media fetch | `internal/security/media_hosts.go` |
| `work.fife.usercontent.google.com` | Trusted generated-media fetch | `internal/security/media_hosts.go` |

Every other destination, including official Gemini and Vertex endpoints, is
denied by the default-deny and exact-allowlist policies. Selected backend pods
are restricted to DNS plus the private runtime Service and therefore cannot
contact Gemini Web directly.

## Account and replica safety

The supplied deployment has exactly one replica, a `Recreate` strategy, and
the static `primary` account shard. The runtime's account limiter is
process-local; it cannot coordinate the same account across replicas.

Do not increase replicas with this configuration. Scaling requires either
operator-assigned, mutually exclusive account shards or a separately reviewed
distributed lease design. An operator must also keep a single active delivery
for a given account shard during rollback and recovery; two overlapping
versions with the same credentials are not an approved high-availability
strategy.

## Release and rollback checklist

1. Build and scan the image in the authorized release environment, record its
   immutable digest and the active protocol-profile version.
2. Create the Kubernetes Secret outside this repository with the three named
   files required by `deploy/kubernetes/README.md`; verify no secret value was
   rendered into the deployment output.
3. Confirm Cilium DNS/FQDN policy enforcement and the exact egress list before
   applying the manifests. Do not relax default deny to work around a failed
   DNS policy.
4. Deploy one shard only, wait for the private readiness endpoint, and verify
   the selected backend pods can reach the ClusterIP Service while direct
   external egress is denied.
5. For rollback, use the prior approved immutable image digest with the same
   single-shard constraint. Re-check health and policy enforcement; never
   introduce a second replica to accelerate rollback.

Live validation that contacts Gemini Web requires operator-owned credentials
and is recorded separately from repository tests. No request or upstream body
belongs in deployment evidence.
