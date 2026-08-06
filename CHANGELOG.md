# Changelog

All notable changes to this project are documented here. Versions follow the
`vMAJOR.MINOR.PATCH` git tags that drive the release pipeline.

## v0.1.0

Supported Easypanel versions: **2.32.0 .. 2.33.1**, both bounds backed by pinned
route surfaces in `internal/easypanel/testdata/`.

### Breaking

- `GetServiceStatus` no longer returns environment variable values by default.
  Keys are kept and values become `<redacted>`. Set `include_env: true` on the
  request to get clear text. Easypanel stores secrets in the same env blob its
  inspect routes return, and a `GRPC_AUTH_TOKENS` entry can read every project.

### Features

- `GetServiceStatus` now reports runtime state alongside stored configuration:
  `status` (`running` / `stopped` / `unknown`), `running_containers`,
  `containers[]` (id, name, image, state, status, created) and, for compose
  services, `compose_services[]`. Compose services fall back to the running
  container's image, which the panel's inspect route never provides.
- `GetLogs` gained the panel's remaining Loki filters: `stream`, `levels`,
  `search`, `start` and `end`. `limit` is clamped to the panel's maximum of 1000
  instead of being rejected as a validation error.
- Panel version support window is now explicit (`MinSupportedVersion`,
  `MaxTestedVersion`). The gRPC server probes the live panel at startup and logs
  whether it is inside that window. Skip with `EASYPANEL_SKIP_VERSION_CHECK=1`.
- New CLI commands: `settings panel-version` (panel version + supported range)
  and `settings logs` (log aggregation status).
- `scripts/panel-surface.sh` + `scripts/extract-panel-surface.py` re-pin the panel
  route surface from the official `easypanel/easypanel` images.

### Fixes

- `GetLogs` no longer surfaces the panel's opaque `[BAD_REQUEST] fetch failed`.
  Easypanel serves logs only from its own Loki deployment, which exists only when
  log aggregation is enabled (Settings -> Logs, licensed feature). The RPC now
  prechecks `logs.getSettings` and returns `FailedPrecondition` naming the cause
  and the fix; an unreachable-but-enabled log store is reported separately.
- Invalid `stream` values are rejected locally with `InvalidArgument` rather than
  producing a panel validation error.
- A failed container query no longer fails the whole `GetServiceStatus` call; it
  degrades to `status: "unknown"` with configuration intact.

### Internal

- Every panel route is declared in `internal/easypanel/routes.go` instead of being
  spread across string literals.
- Pinned panel route surfaces for 2.32.0, 2.32.2, 2.33.0 and 2.33.1 with tests
  asserting every route used still exists, that its input shape is unchanged across
  the supported range, and that the declared window matches the pinned files.
- New unit tests cover log filter forwarding, limit clamping, precondition
  mapping, runtime status assembly, env redaction, version parsing and the panel
  version probe. New live test `TestGRPC_RuntimeStatusAndLogs`.
- Enabling log aggregation now takes effect on the next `GetLogs` call: the
  disabled precheck invalidates the cached settings instead of waiting out the TTL.
- `EASYPANEL_SKIP_VERSION_CHECK` is parsed as a boolean, so `=0` no longer skips
  the probe.

## v0.0.2

- Apply Easypanel config changes via redeploy.
- Full resource limits (CPU/memory reservation) plus `UpdateDeploy` RPC.
- Docker images and release pipeline with `dev` / release tagging.
- Deployment guide.

## v0.0.1

- Initial release: Easypanel tRPC CLI and gRPC PaaS adapter with bearer token
  auth, container and compose deployments, domain management.
