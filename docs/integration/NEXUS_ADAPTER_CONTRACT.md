# Nexus Northbound Integration Contract

## Purpose

This document defines how the standalone Zeus orchestration kernel integrates with Project-Nexus. Nexus is the product-level operator platform; Zeus remains the media orchestration and fabric reconciliation system.

## Ownership

- Zeus owns Kubernetes CRDs, reconciliation, MXL resource lifecycle, NMOS/fabric interactions, and media application scheduling.
- Nexus owns operator UX, platform identity, production workspaces, audit presentation, and cross-system workflows.
- The Nexus adapter is the only supported bridge. Nexus must not patch Zeus CRDs or Kubernetes resources directly.

## Northbound operations

| Method | Path | Purpose | Mutability |
|---|---|---|---|
| GET | /api/v1/health | Kernel and dependency health | Read |
| GET | /api/v1/capabilities | Advertised transport and driver capabilities | Read |
| GET | /api/v1/endpoints | Endpoint inventory and reconciled state | Read |
| POST | /api/v1/runbooks | Submit a validated declarative workflow | Write |
| GET | /api/v1/runbooks/{id} | Read reconciliation status | Read |
| POST | /api/v1/routes/salvo | Request a guarded route transaction | Write |
| GET | /api/v1/diagnostics/{endpointId} | Scoped endpoint diagnostics | Read |

## Command envelope

Every mutating request from Nexus must include:

- `request_id`: unique request identifier
- `correlation_id`: end-to-end production workflow identifier
- `idempotency_key`: stable retry key
- `actor`: authenticated Nexus subject
- `role`: mapped Zeus role, never accepted from an untrusted browser payload
- `issued_at`: UTC timestamp
- `operation`: typed operation payload

Zeus must reject expired requests, unknown roles, duplicate IDs with conflicting payloads, and operations outside the actor's node/bus scope.

## State semantics

An accepted command is not an executed media change. Report explicit lifecycle states:

`accepted` → `reconciling` → `live`

Terminal alternatives: `degraded`, `failed`, `rolled_back`.

A route is only `live` after the owning driver/reconciler confirms the effective connection. If a driver is unavailable, return `unsupported` or `unavailable`; do not return a simulated success.

## Events

The event envelope must contain:

- `event_id`, `event_type`, `schema_version`
- `occurred_at` and `observed_at` in UTC
- `correlation_id`, `resource_id`, `node_id`
- `source_component`, `health`, and typed `data`

NATS is an implementation option for delivery. Events are at-least-once and may be replayed. Nexus consumers must deduplicate by `event_id`.

Suggested subjects when NATS is enabled:

- `zeus.nexus.v1.topology.updated`
- `zeus.nexus.v1.runbook.status`
- `zeus.nexus.v1.endpoint.health`
- `zeus.nexus.v1.tally.changed`
- `zeus.nexus.v1.route.result`

## Security

- Service-to-service mTLS is mandatory outside local development.
- Browser/session tokens must not be forwarded to Zeus.
- Map Nexus identities to short-lived service credentials and least-privilege Zeus roles.
- Keep Kubernetes API, NATS monitoring and internal driver ports private.
- Enforce node, endpoint, destination-bus and protected-bus scopes server-side.
- Diagnostics must redact engineering-only telemetry for operator-level roles.

## Hardware safety

A driver capability must be discovered and health-checked before a route can be dispatched. The absence of a driver is not a pass-through condition. Salvo rollback must restore the last confirmed effective state, and any failed restoration must be surfaced as a critical alarm requiring operator acknowledgement.

## Compatibility

The uploaded Zeus Broadcast Orchestrator blueprint describes a Go/NATS state and routing kernel plus edge agents. The current Zeus repository is a Kubernetes controller-runtime kernel built around declarative ZeusRunbook/ZeusApplicationPackage resources and MXL Kubernetes resources. Preserve the current reconciliation model. Implement crosspoint/NATS functionality as a versioned adapter or controller capability after validating ownership and rollback semantics; do not replace the current kernel with an in-memory state store.

## Verification sequence

1. Contract tests for request validation, role mapping and idempotency.
2. Read-only health/capability/inventory integration tests.
3. Fake-driver route and rollback tests.
4. NMOS/MXL integration tests in a disposable cluster.
5. Hardware-in-the-loop tests for each physical driver.
6. Timing and soak tests before making latency or availability claims.
