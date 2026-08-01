# Kubernetes deployment boundary

These manifests are intentionally fail-closed.

- The runtime is a one-replica Deployment with Recreate strategy and the static
  primary account shard. It is not safe to horizontally scale this account
  configuration without mutually exclusive account shards or a reviewed
  distributed lease.
- The Service is ClusterIP only. The runtime is not an ingress, LoadBalancer,
  NodePort, or public API.
- The pod runs as UID/GID 10001 with no service-account token, no privilege
  escalation, no capabilities, RuntimeDefault seccomp, read-only rootfs, an
  in-memory /tmp, bounded resources, and read-only Secret/ConfigMap mounts.
- Create the Secret gemini-web-runtime-secrets outside this repository with
  keys runtime-inference-token, runtime-admin-token, and gemini-primary.json.
  Do not put values in this directory, a ConfigMap, an image, or environment
  variables.

The standard NetworkPolicy establishes default deny and allows only designated
backend runtime-client pods to call TCP 4982. The backend-network-policy.yaml
is deliberately separate because it belongs in the backend namespace; it
selects only pods labelled gwr.openai/egress-profile: runtime-only and grants
them DNS plus the private runtime Service. Selected backend pods therefore have
no direct Gemini Web, official Gemini/Vertex, or other external egress path.

Kubernetes NetworkPolicy has no FQDN allowlist primitive. Production requires
Cilium with DNS proxy and CiliumNetworkPolicy enforcement. The Cilium policy
permits DNS resolution and TCP 443 only for the exact hosts used by the concrete
reverse transport, supporting account rotation, content upload, and trusted
generated media. It is an allowlist: every official Gemini/Vertex endpoint and
other destination is denied by absence. On a cluster without Cilium FQDN
enforcement, the standard default-deny policy leaves runtime egress unavailable;
do not weaken it or deploy this configuration as production.

## Mandatory release image injection

The base Deployment uses the logical image name `gemini-web-runtime`. It is
not a publishable registry reference and must never be applied unchanged.
Before rendering, an authorized release operator supplies the actual scanned
image by immutable digest using the Kustomize image transformer:

```sh
kustomize edit set image gemini-web-runtime="${GWR_RELEASE_IMAGE_DIGEST}"
kustomize build .
```

`GWR_RELEASE_IMAGE_DIGEST` must be a real approved registry image with an
`@sha256:` digest, produced by the release pipeline after build, SBOM/image
scan, and provenance checks. Do not substitute a mutable tag, a fake registry,
or a credential-bearing URL. Kustomize render, `kubectl apply`, policy
inspection, image scan, and runtime health checks remain Phase 12 evidence.
