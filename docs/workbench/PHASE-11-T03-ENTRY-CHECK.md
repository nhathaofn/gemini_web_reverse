# Phase 11 P11-T03 Entry Check

Date: 2026-07-31

Status: implemented_unverified

## Requirements and scope

Requirement: ADR-004.

Owned files are deployment replica strategy, PodDisruptionBudget, deployment
documentation, and focused unexecuted manifest tests. Direct basis is
GWR-ARCH-001 ADR-004 and the current account pool's process-local concurrency
semantics; no reference project supplies a safe cross-replica account lease.

The initial deployment must use one replica and Recreate strategy with one
static account shard. It must document that an operator needs explicit,
mutually-exclusive account shards before horizontal scaling, and that a future
distributed lease requires a separately reviewed design. It must not pretend
the in-process account limiter coordinates multiple replicas.

Tests will be written but neither tests nor deployment rollout will run until
Phase 12.

## Implementation result

Implemented one replica, `Recreate`, a `primary` account-shard label, and a
PodDisruptionBudget. Docker and Kubernetes runbooks state that scaling needs
mutually exclusive account shards or a separately reviewed lease; no manifest
pretends that the in-process limiter is cross-replica coordination.

## Phase 12 verification update

The focused deployment regression passed, confirming the static one-replica,
`Recreate`, primary-shard, and PDB constraints. It is not a live rollout.
