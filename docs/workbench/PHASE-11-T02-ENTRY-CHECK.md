# Phase 11 P11-T02 Entry Check

Date: 2026-07-31

Status: implemented_unverified

## Requirements and scope

Requirements: REV-008, SEC-009, and SEC-010.

Owned files are deploy/kubernetes/network-policy.yaml,
backend-network-policy.yaml, deployment.yaml, service.yaml, namespace.yaml,
configmap.yaml, kustomization.yaml, deployment tests, and supporting
documentation. Direct host evidence is the concrete runtime source:
internal/geminiweb/transport.go, client.go, upload.go, and
internal/security/media_hosts.go. Cilium's official DNS/FQDN policy
documentation is consulted only for CRD syntax and its stated DNS-proxy
prerequisite.

Standard Kubernetes NetworkPolicy cannot enforce an FQDN allowlist. The
manifests therefore fail closed with standard default-deny policy and require
Cilium FQDN enforcement for the exact concrete reverse/upload/media host list.
A cluster without that capability must not deploy this runtime as production.
The backend template selects only explicitly labelled runtime-client pods and
allows DNS plus the private runtime service; it does not make a claim about
unrelated backend egress.

Tests will be written but neither tests nor cluster policy application will run
until Phase 12.

## Implementation result

Implemented a default-deny runtime policy, designated backend-client ingress,
ClusterIP-only Service, and Cilium DNS/FQDN policy limited to the five hosts
directly evidenced by the reverse/upload/media source. A separate scoped
backend policy limits intentionally labelled runtime clients to DNS and the
private Service. No cluster policy has been applied or exercised yet.

## Phase 12 verification update

`kubectl kustomize deploy/kubernetes` and the focused deployment regression
passed. The output was not applied to a cluster, so Cilium DNS/FQDN enforcement
remains a production-environment verification item.
