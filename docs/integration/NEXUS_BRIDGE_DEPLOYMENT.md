# NEXUS read-only bridge deployment

## Design

The NEXUS bridge is a separate process and Deployment. It does not run inside the Zeus controller manager and does not share the manager's broad reconciliation ServiceAccount.

The bridge uses a dedicated ServiceAccount with namespaced `get` and `list` permissions only for:
- `zeusrunbooks.core.zeus.broadcast`
- `zeusapplicationpackages.core.zeus.broadcast`

It does not have `watch`, `create`, `update`, `patch` or `delete` permissions. It exposes no mutation API.

## Endpoints

All endpoints require `Authorization: Bearer <token>` over HTTPS.

| Method | Path | Data |
|---|---|---|
| GET | `/v1/health` | Bridge process status and namespace |
| GET | `/v1/capabilities` | Explicit read-only capability declaration |
| GET | `/v1/runbooks` | Sanitised ZeusRunbook metadata and status |
| GET | `/v1/application-packages` | Sanitised ZeusApplicationPackage metadata and status |

The bridge deliberately does not expose image signatures, SRT passphrases, Kubernetes Secrets, raw manifests, or arbitrary Kubernetes API access. It does not claim to be the NMOS media endpoint inventory; NEXUS must obtain that from an IS-04 registry adapter.

## Deployment

The Helm chart keeps this component disabled by default:

```yaml
nexusBridge:
  enabled: true
  image:
    repository: ghcr.io/zeus-broadcast/zeus-nexus-bridge
    tag: "<commit-sha>"
  secretName: zeus-nexus-bridge
```

Before enabling it, create a Secret in the release namespace named `zeus-nexus-bridge` containing:
- `token`: a randomly generated bearer token of at least 32 characters.
- `tls.crt`: server certificate whose SAN covers the Kubernetes Service DNS name.
- `tls.key`: matching private key.

The Service is ClusterIP only. NEXUS must reach it through an approved private network path. Configure the NEXUS client to validate the bridge certificate and present the bearer token. Do not disable TLS verification.

The bridge uses the in-cluster Kubernetes identity. Do not grant its ServiceAccount cluster-wide permissions.

## Local build

```sh
go build -o bin/zeus-nexus-bridge ./cmd/nexus-bridge
```

The process requires in-cluster Kubernetes configuration plus:
- `NEXUS_BRIDGE_TOKEN` (minimum 32 characters)
- `NEXUS_BRIDGE_NAMESPACE`
- `NEXUS_BRIDGE_TLS_CERT_FILE`
- `NEXUS_BRIDGE_TLS_KEY_FILE`
- optional `NEXUS_BRIDGE_LISTEN_ADDR` (default `:8443`)

## Verification gates

- `go test ./internal/nexusbridge/...`
- `go vet ./...`
- `make build`
- Helm template renders no bridge resources while disabled.
- Helm template renders a separate ServiceAccount, Role, RoleBinding, Deployment and ClusterIP Service while enabled.
- Verify unauthorized requests return 401.
- Verify POST requests return 405.
- Verify the bridge ServiceAccount cannot mutate either CRD.
- Verify NEXUS can read Runbook/NAP state using a valid TLS connection.
