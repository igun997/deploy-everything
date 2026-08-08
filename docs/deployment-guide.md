# Deployment Guide

This guide covers deploying the `deploy-everything` gRPC server and using both interfaces:

- **gRPC API** — deploy prebuilt container images or complete Compose stacks.
- **CLI** — deploy images, inline Dockerfiles, Git/GitHub sources, and Compose sources.

Examples use release `0.2.0`.

Supported Easypanel versions: `2.32.0` .. `2.33.1`. Check what you are pointed at with
`deploy-everything settings panel-version`.

## 1. Prerequisites

- Easypanel endpoint and API key.
- A wildcard/default domain configured in Easypanel.
- Docker for the packaged gRPC server, or Go 1.25+ for local builds.
- `grpcurl` for gRPC examples.
- `jq` for safely embedding Compose YAML into JSON.

Never commit `.env` or print API keys/tokens in CI logs.

## 2. Configuration

```bash
cp .env.example .env
```

```dotenv
EASYPANEL_ENDPOINT=https://panel.example.com
EASYPANEL_API_KEY=replace-with-panel-api-key
EASYPANEL_HTTP_TIMEOUT=5m
# Optional: skip the startup panel version / support-range probe.
# EASYPANEL_SKIP_VERSION_CHECK=1

GRPC_PORT=50051
GRPC_AUTH_TOKENS=replace-with-long-random-client-token

DEFAULT_DOMAIN=example.easypanel.host
```

`GRPC_AUTH_TOKENS` accepts comma-separated tokens. Every gRPC call must send one as `authorization` metadata.

Tokens are **panel-wide credentials**, not tenant/project-scoped credentials. Any valid token can operate on any project name accepted by the connected Easypanel instance. Keep tokens limited to trusted operators/services. Add a project-authorization gateway or use separate Easypanel instances when strict tenant isolation is required.

`EASYPANEL_HTTP_TIMEOUT` accepts a Go duration such as `90s`, `5m`, or `10m`. Deploy calls can block while Docker pulls/builds images, so the default is `5m`.

### Create the example project

Every deployment request expects its Easypanel project to exist. This guide uses project `demo`. Create it once in the Easypanel UI or with the CLI:

```bash
set -a; source .env; set +a
go run . projects create demo
```

The gRPC deployment RPCs create services inside projects; they do not create projects.

## 3. Run the gRPC server

### Docker

```bash
docker pull ghcr.io/igun997/deploy-everything:0.2.0

docker run -d \
  --name deploy-everything \
  --restart unless-stopped \
  -p 50051:50051 \
  --env-file .env \
  ghcr.io/igun997/deploy-everything:0.2.0
```

Verify:

```bash
docker logs deploy-everything
docker run --rm ghcr.io/igun997/deploy-everything:0.2.0 version
```

### Docker Compose

```yaml
# compose.grpc-server.yml
services:
  deploy-everything:
    image: ghcr.io/igun997/deploy-everything:0.2.0
    restart: unless-stopped
    ports:
      - "50051:50051"
    environment:
      EASYPANEL_ENDPOINT: ${EASYPANEL_ENDPOINT}
      EASYPANEL_API_KEY: ${EASYPANEL_API_KEY}
      EASYPANEL_HTTP_TIMEOUT: ${EASYPANEL_HTTP_TIMEOUT:-5m}
      GRPC_PORT: "50051"
      GRPC_AUTH_TOKENS: ${GRPC_AUTH_TOKENS}
      DEFAULT_DOMAIN: ${DEFAULT_DOMAIN}
```

```bash
docker compose --env-file .env -f compose.grpc-server.yml up -d
docker compose -f compose.grpc-server.yml logs -f
```

### Local binary

```bash
make build
set -a; source .env; set +a
./dist/grpc-server
```

### Network security

The server currently listens with plaintext gRPC. Keep port `50051` private (VPN, private network, firewall) or terminate TLS at a gRPC-capable proxy before exposing it publicly. Bearer tokens authenticate calls but do not encrypt traffic.

## 4. Configure `grpcurl`

```bash
export GRPC_ADDR=127.0.0.1:50051
export GRPC_TOKEN='replace-with-client-token'

# Reflection is enabled. Auth metadata is still required.
grpcurl -plaintext \
  -H "authorization: $GRPC_TOKEN" \
  "$GRPC_ADDR" list paas.PaaS
```

Reusable shell function:

```bash
paas_call() {
  local method="$1"
  grpcurl -plaintext \
    -H "authorization: $GRPC_TOKEN" \
    -d @ \
    "$GRPC_ADDR" "paas.PaaS/$method"
}
```

Usage:

```bash
echo '{"project":"demo"}' | paas_call ListServices
```

## 5. gRPC: deploy a prebuilt Docker image

`DeployContainer` accepts an existing registry image. It creates an app service, applies env/resources, deploys, creates domains, then redeploys to apply proxy routing.

### Minimal image

```bash
cat <<'JSON' | paas_call DeployContainer
{
  "project": "demo",
  "service": "web",
  "image": "nginx:alpine",
  "port": 80
}
JSON
```

The response contains `defaultDomain`, `serviceId`, and `deployUrl`.

### Image with env, resources, and custom domain

```bash
cat <<'JSON' | paas_call DeployContainer
{
  "project": "demo",
  "service": "api",
  "image": "ghcr.io/acme/api:1.4.0",
  "port": 3000,
  "customDomain": "api.example.com",
  "env": {
    "NODE_ENV": "production",
    "PORT": "3000"
  },
  "resources": {
    "cpuLimit": 2,
    "cpuReservation": 0.5,
    "memoryLimit": 1024,
    "memoryReservation": 256
  }
}
JSON
```

Use registry credentials configured in Easypanel for private images.

### Dockerfile limitation in gRPC

The gRPC `DeployContainer` RPC deploys **prebuilt images**; it does not accept Dockerfile source. For Dockerfile builds, either:

1. Build/push the image in CI, then call `DeployContainer`; or
2. Use the CLI Dockerfile workflow in section 9.

## 6. gRPC: deploy Compose

### Compose rules

- Do not publish host HTTP ports. Use `expose` and Easypanel domains.
- The gRPC server structurally removes `ports` from submitted Compose YAML.
- `network_mode: host` is rejected.
- Each public Compose service needs a `domains` mapping with its internal service name and container port.
- Compose deploy runs twice when domains exist: first for service discovery, second to apply generated Traefik routing.

### Single-service Compose

Create `docker-compose.yml`:

```yaml
services:
  web:
    image: traefik/whoami
    restart: unless-stopped
    expose:
      - 80
```

Build a safe JSON request and submit it:

```bash
jq -n --rawfile compose docker-compose.yml '{
  project: "demo",
  service: "whoami-stack",
  composeContent: $compose,
  domains: [
    {composeService: "web", port: 80}
  ]
}' > /tmp/deploy-compose.json

paas_call DeployCompose < /tmp/deploy-compose.json
```

Without `customDomain`, generated host format is:

```text
{project}-{service}-{composeService}.{DEFAULT_DOMAIN}
```

### Update an existing Compose stack

`DeployCompose` creates. It calls the panel's `createService` first, so a second call
for the same service fails:

```text
create compose: [BAD_REQUEST] Service already exists.
```

Use `UpdateComposeSource` to replace the content of a stack that is already running:

```bash
jq -n --rawfile compose docker-compose.yml '{
  project: "demo",
  service: "whoami-stack",
  composeContent: $compose
}' > /tmp/update-compose.json

paas_call UpdateComposeSource < /tmp/update-compose.json
```

```json
{
  "deployed": true,
  "status": "deploying"
}
```

| Field | Meaning |
|-------|---------|
| `composeContent` | Full replacement. Not merged with the stored content |
| `skipDeploy` | Store the content without redeploying, to batch several edits |
| `deployed` | `false` when `skipDeploy` was set |

The Compose rules above still apply: invalid YAML and `network_mode: host` are
rejected, host `ports:` are stripped, `expose:` survives. A service that does not
exist, or exists under a different type, returns `NotFound`.

Domains are not touched by this RPC. Use `AddDomain` / `RemoveDomain` for routing
changes, and note that adding a domain to a Compose stack needs a redeploy to take
effect.

### Multi-service WordPress + MySQL + Adminer

```yaml
# wordpress.compose.yml
services:
  wordpress:
    image: wordpress:6-apache
    restart: unless-stopped
    expose:
      - 80
    environment:
      WORDPRESS_DB_HOST: db:3306
      WORDPRESS_DB_USER: wp
      WORDPRESS_DB_PASSWORD: ${DB_PASSWORD}
      WORDPRESS_DB_NAME: wordpress
    depends_on:
      - db
    volumes:
      - wordpress_data:/var/www/html

  db:
    image: mysql:8
    restart: unless-stopped
    environment:
      MYSQL_DATABASE: wordpress
      MYSQL_USER: wp
      MYSQL_PASSWORD: ${DB_PASSWORD}
      MYSQL_ROOT_PASSWORD: ${DB_ROOT_PASSWORD}
    volumes:
      - db_data:/var/lib/mysql

  # Kept private: no domain mapping and no published host port.
  adminer:
    image: adminer:5
    restart: unless-stopped

volumes:
  wordpress_data:
  db_data:
```

Read secrets without placing them in shell history or process arguments, then store temporary request files with owner-only permissions:

```bash
umask 077
read -rsp 'WordPress DB password: ' DB_PASSWORD; echo
read -rsp 'MySQL root password: ' DB_ROOT_PASSWORD; echo
printf '%s' "$DB_PASSWORD" > /tmp/wordpress-db-password
printf '%s' "$DB_ROOT_PASSWORD" > /tmp/wordpress-root-password
unset DB_PASSWORD DB_ROOT_PASSWORD

jq -n \
  --rawfile compose wordpress.compose.yml \
  --rawfile dbPassword /tmp/wordpress-db-password \
  --rawfile rootPassword /tmp/wordpress-root-password '{
    project: "demo",
    service: "wordpress",
    composeContent: $compose,
    env: {
      DB_PASSWORD: $dbPassword,
      DB_ROOT_PASSWORD: $rootPassword
    },
    domains: [
      {
        composeService: "wordpress",
        port: 80,
        customDomain: "blog.example.com"
      }
    ]
  }' > /tmp/deploy-wordpress.json

paas_call DeployCompose < /tmp/deploy-wordpress.json
rm -f /tmp/deploy-wordpress.json /tmp/wordpress-db-password /tmp/wordpress-root-password
```

Keep databases and administration UIs private unless external access is explicitly required and protected with authentication/IP restrictions.

## 7. gRPC: inspect and operate services

### Status and listing

```bash
cat <<'JSON' | paas_call GetServiceStatus
{"project":"demo","service":"api","serviceType":"app"}
JSON

cat <<'JSON' | paas_call ListServices
{"project":"demo"}
JSON
```

`GetServiceStatus` returns stored configuration plus live runtime state:

| Field | Meaning |
|-------|---------|
| `status` | `running`, `stopped`, or `unknown` when the panel refuses the container query |
| `runningContainers` | Count of running containers backing the service |
| `containers[]` | `id`, `name`, `image`, `state`, `status` ("Up 2 hours"), `created` |
| `composeServices[]` | Internal compose service names (compose only) |
| `env` | Keys with `<redacted>` values unless the request sets `includeEnv` |

The panel lists only running containers, so an empty `containers` list means the
service is stopped. Compose services carry no configured image, so `image` falls
back to the running container's image.

#### Reading env values

Env holds secrets and every `GRPC_AUTH_TOKENS` entry can read every project, so
values are redacted by default. Ask for them explicitly:

```bash
cat <<'JSON' | paas_call GetServiceStatus
{"project":"demo","service":"api","serviceType":"app","includeEnv":true}
JSON
```

### Environment

`UpdateEnv` replaces the saved env content and automatically deploys app/compose services.

```bash
cat <<'JSON' | paas_call UpdateEnv
{
  "project": "demo",
  "service": "api",
  "serviceType": "app",
  "env": {
    "NODE_ENV": "production",
    "LOG_LEVEL": "info"
  }
}
JSON
```

### Domains

Add app domain:

```bash
cat <<'JSON' | paas_call AddDomain
{
  "project": "demo",
  "service": "api",
  "serviceType": "app",
  "host": "api.example.com",
  "port": 3000,
  "https": true
}
JSON
```

Add Compose domain:

```bash
cat <<'JSON' | paas_call AddDomain
{
  "project": "demo",
  "service": "wordpress",
  "serviceType": "compose",
  "composeService": "adminer",
  "host": "db-admin.example.com",
  "port": 8080,
  "https": true
}
JSON
```

List domains:

```bash
cat <<'JSON' | paas_call ListDomains
{"project":"demo","service":"api"}
JSON
```

Remove domain using ID from `ListDomains`:

```bash
cat <<'JSON' | paas_call RemoveDomain
{
  "domainId": "domain-id",
  "project": "demo",
  "service": "api",
  "serviceType": "app"
}
JSON
```

Legacy clients may send only `domainId`; server resolves its destination before deleting and redeploying.

### Logs

App logs:

```bash
cat <<'JSON' | paas_call GetLogs
{
  "project": "demo",
  "service": "api",
  "serviceType": "app",
  "limit": 200
}
JSON
```

Compose logs for one internal service:

```bash
cat <<'JSON' | paas_call GetLogs
{
  "project": "demo",
  "service": "wordpress",
  "serviceType": "compose",
  "composeService": "wordpress",
  "limit": 200
}
JSON
```

Response includes flat `logs` text and structured `entries` (`timestamp`, `line`, `level`, `stream`).

Optional filters map onto the panel's Loki query:

| Field | Meaning |
|-------|---------|
| `limit` | Max lines, default 200, clamped to the panel maximum of 1000 |
| `stream` | `stdout` or `stderr` |
| `levels` | Keep only these detected levels, e.g. `["warn","error"]` |
| `search` | Case-insensitive substring filter applied by the log store |
| `start` / `end` | Window bounds (unix nanoseconds or RFC3339). `start` switches to oldest-first |

```bash
cat <<'JSON' | paas_call GetLogs
{
  "project": "demo",
  "service": "api",
  "serviceType": "app",
  "stream": "stderr",
  "levels": ["error"],
  "search": "timeout",
  "limit": 100
}
JSON
```

**Logs require panel log aggregation.** Easypanel serves logs only from its own
Loki service and exposes no other log source. Loki and Promtail are deployed only
when log aggregation is enabled under **Settings -> Logs**, which the panel gates
behind a license with advanced monitoring. Without it, `GetLogs` returns
`FailedPrecondition` explaining exactly that. Check the current state with:

```bash
$CLI settings logs
```

### Scale and deploy settings

Only app services expose deploy/replica settings. Compose replicas belong in Compose YAML.

```bash
cat <<'JSON' | paas_call ScaleService
{"project":"demo","service":"api","serviceType":"app","replicas":2}
JSON

cat <<'JSON' | paas_call UpdateDeploy
{
  "project": "demo",
  "service": "api",
  "serviceType": "app",
  "replicas": 2,
  "zeroDowntime": true,
  "command": "./server"
}
JSON
```

Existing deploy settings are fetched and merged before changing replicas, preventing unrelated settings from being reset.

### Resources

```bash
cat <<'JSON' | paas_call UpdateResources
{
  "project": "demo",
  "service": "api",
  "serviceType": "app",
  "resources": {
    "cpuLimit": 2,
    "cpuReservation": 0.5,
    "memoryLimit": 1024,
    "memoryReservation": 256
  }
}
JSON
```

Compose resources belong under each service in Compose YAML because Easypanel has no `services.compose.updateResources` route.

### Lifecycle

```bash
for method in RestartService StopService StartService; do
  printf '%s\n' '{"project":"demo","service":"api","serviceType":"app"}' | paas_call "$method"
done
```

Destroy app:

```bash
cat <<'JSON' | paas_call DestroyService
{"project":"demo","service":"api","serviceType":"app"}
JSON
```

Destroy Compose:

```bash
cat <<'JSON' | paas_call DestroyService
{"project":"demo","service":"wordpress","serviceType":"compose"}
JSON
```

Destroy attempts to remove attached domains first, then destroys the service. Domain cleanup is best-effort; if panel domain APIs fail, verify with `ListDomains` and remove any stale records manually.

## 8. Configure the CLI

Use the release binary:

```bash
# Download archive from:
# https://github.com/igun997/deploy-everything/releases/tag/v0.2.0
```

Or run the CLI image:

```bash
docker run --rm --env-file .env \
  ghcr.io/igun997/deploy-everything-cli:0.2.0 version
```

For local commands:

```bash
set -a; source .env; set +a
export CLI=./deploy-everything
# Or: export CLI='./dist/deploy-everything' after `make build`.
```

Examples below use `$CLI`. If using Docker for every command, replace `$CLI` with:

```bash
docker run --rm --env-file .env \
  ghcr.io/igun997/deploy-everything-cli:0.2.0
```

## 9. CLI: normal app deployment cases

### Existing Docker image

```bash
$CLI services create demo web app
$CLI services set-image demo web nginx:alpine
$CLI domains create demo web web.example.com --type app --port 80 --https
```

`set-image` and `domains create` automatically deploy after saving changes.

### Inline Dockerfile

Create `Dockerfile`:

```dockerfile
FROM nginx:alpine
RUN printf '<h1>Deployed from Dockerfile</h1>' > /usr/share/nginx/html/index.html
EXPOSE 80
```

Deploy:

```bash
$CLI services create demo dockerfile-web app
$CLI services set-dockerfile demo dockerfile-web "$(cat Dockerfile)"
$CLI domains create demo dockerfile-web dockerfile.example.com \
  --type app \
  --port 80 \
  --https
```

If a project requires a build type explicitly:

```bash
$CLI services set-build demo dockerfile-web dockerfile
```

Source/build changes automatically deploy.

### Generic Git repository

```bash
$CLI services create demo git-app app
$CLI services set-git demo git-app git@github.com:acme/app.git main \
  --path / \
  --auto-deploy
$CLI domains create demo git-app git-app.example.com --type app --port 3000 --https
```

For private repositories, add Easypanel's service deploy key to the Git provider.

### GitHub source

```bash
$CLI services create demo github-app app
$CLI services set-github demo github-app acme app main \
  --path / \
  --auto-deploy
$CLI domains create demo github-app github-app.example.com --type app --port 3000 --https
```

### Environment and resources

```bash
$CLI services set-env demo github-app app \
  NODE_ENV=production \
  PORT=3000

$CLI services update-resources demo github-app app 2 1024
$CLI services update-deploy demo github-app app 2
```

App env/resource/deploy mutations are applied automatically. Database resource routes apply their own restart behavior.

## 10. CLI: Compose deployment cases

### Inline Compose

```yaml
# docker-compose.yml
services:
  web:
    image: nginx:alpine
    restart: unless-stopped
    expose:
      - 80
```

```bash
$CLI services create demo stack compose
$CLI services set-source-inline demo stack "$(cat docker-compose.yml)"
$CLI domains create demo stack stack.example.com \
  --type compose \
  --compose-service web \
  --port 80 \
  --https
```

Both source and domain commands automatically redeploy. Direct CLI Compose source is sent to Easypanel as written, so use `expose` rather than host `ports`.

Re-running `set-source-inline` on the same service replaces the stored content, so
this is also the update path. The gRPC equivalent is
[`UpdateComposeSource`](#update-an-existing-compose-stack).

### Compose from Git

```bash
$CLI services create demo git-stack compose
$CLI services set-source-git-compose \
  demo git-stack \
  git@github.com:acme/stack.git \
  main \
  docker-compose.yml \
  --root-path /deploy \
  --auto-deploy

$CLI domains create demo git-stack app.example.com \
  --type compose \
  --compose-service web \
  --port 3000 \
  --https
```

`--root-path` must begin with `/` and points to the repository directory containing the Compose file.

### Compose env and logs

```bash
$CLI services set-env demo git-stack compose \
  APP_TAG=1.4.0 \
  DATABASE_PASSWORD=demo-only-placeholder

$CLI services logs demo git-stack \
  --type compose \
  --compose-service web \
  --limit 200
```

CLI env values are command arguments and can appear in shell history/process listings. Use placeholders for local demos. For production secrets, prefer Easypanel's protected environment editor or a private gRPC request supplied through stdin.

### Compose lifecycle

```bash
$CLI services inspect demo git-stack compose
$CLI services restart demo git-stack compose
$CLI services stop demo git-stack compose
$CLI services start demo git-stack compose
$CLI services deploy demo git-stack compose
$CLI services destroy demo git-stack compose
```

## 11. CLI: domains and cleanup

List domains:

```bash
$CLI domains list demo web
```

Create app domain:

```bash
$CLI domains create demo web web.example.com \
  --type app --port 80 --https
```

Create Compose domain:

```bash
$CLI domains create demo stack stack.example.com \
  --type compose --compose-service web --port 80 --https
```

Delete domain and apply routing removal:

```bash
$CLI domains delete demo stack compose DOMAIN_ID
```

Domain deletion requires project/service/type because runtime routing must be redeployed after deletion.

## 12. Redeploy behavior

Easypanel's `update*` routes save configuration. Running containers and generated Traefik/Compose overrides change only when the service is deployed again.

This project automatically applies that rule:

| Change | Automatic action |
|---|---|
| App image, Git/GitHub, Dockerfile, build config | Deploy app |
| App/Compose env | Deploy app/Compose |
| App resources/deploy settings | Deploy app |
| App/Compose domain add | Deploy target service |
| App/Compose domain delete | Resolve target, delete, deploy target service |
| Initial Compose with domains | Initial deploy, create domains, second deploy |

If a domain exists but Traefik returns `502` while container logs show a healthy application, redeploy the target service once:

```bash
$CLI services deploy demo stack compose
```

## 13. Troubleshooting

### `content: Required`

Old callers sent `composeContent` directly to Easypanel's `updateSourceInline`. Correct panel field is `content`. Current CLI/gRPC server handles this correctly.

### `path: Required` or `ref: Required`

Use `ref`, not `branch`, and provide a build path:

```bash
$CLI services set-git demo app <repo> main --path /
```

### `rootPath: Required`

Compose Git sources require:

```bash
--root-path /
```

### Compose deploy fails because port is already allocated

Remove host `ports:` for HTTP services and use `expose:` plus an Easypanel domain. Ports 80/443 belong to Traefik.

### Domain returns `502`

1. Confirm application listens on `0.0.0.0`, not only `127.0.0.1`.
2. Confirm Compose domain uses correct `composeService` and internal port.
3. Redeploy after adding/changing the domain.
4. Poll until application initialization finishes.

### Deploy times out

Increase timeout:

```dotenv
EASYPANEL_HTTP_TIMEOUT=10m
```

Large Compose pulls/builds can take several minutes.

### Logs return `fetch failed`

The panel could not reach its Loki service. Logs come from Easypanel's own log
aggregation stack (`easypanel-loki` + `easypanel-promtail`), which is only deployed
when log aggregation is enabled under **Settings -> Logs** (requires a license with
advanced monitoring). There is no `docker logs` fallback in the panel API.

```bash
$CLI settings logs
# log aggregation: not configured (Loki is not deployed, so service logs are unavailable)
```

The gRPC `GetLogs` prechecks this and returns `FailedPrecondition` with the reason
instead of the panel's raw `fetch failed`.

### Panel route missing or unexpected `NOT_FOUND`

Check the panel version against the supported window:

```bash
$CLI settings panel-version
# Easypanel 2.33.0 (supported 2.32.0..2.33.1)
```

After a panel upgrade past the tested maximum, re-pin the route surface and run the
compatibility test:

```bash
scripts/panel-surface.sh 2.32.0 2.32.2 2.33.0 <new-version>
go test ./internal/easypanel/ -run TestRequiredRoutes -v
```

### gRPC `Unauthenticated`

Send exact token configured in `GRPC_AUTH_TOKENS`:

```bash
-H "authorization: $GRPC_TOKEN"
```

### Check versions

```bash
./deploy-everything version
./grpc-server version
docker run --rm ghcr.io/igun997/deploy-everything-cli:0.2.0 version

# Easypanel version + supported range
./deploy-everything settings panel-version
```
