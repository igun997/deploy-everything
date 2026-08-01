# deploy-everything

A Go toolkit for managing [Easypanel](https://easypanel.io) deployments — both a CLI for direct tRPC control and a gRPC server that exposes Easypanel as a multi-tenant PaaS.

## Architecture

```
┌─────────────────────────────────────────────────────┐
│  Clients (grpcurl, your app, SDKs)                  │
│  Auth: Bearer token in "authorization" metadata     │
└──────────────────┬──────────────────────────────────┘
                   │ gRPC (port 50051)
┌──────────────────▼──────────────────────────────────┐
│  gRPC PaaS Server (cmd/grpc-server)                 │
│  • Auth interceptor (constant-time token compare)   │
│  • 15 RPC methods                                   │
│  • Compose port sanitization                        │
│  • Auto-domain provisioning                         │
└──────────────────┬──────────────────────────────────┘
                   │ HTTP POST (tRPC)
┌──────────────────▼──────────────────────────────────┐
│  Easypanel (76 tRPC routes)                         │
│  • Docker/Compose orchestration                     │
│  • Traefik reverse proxy + HTTPS                    │
│  • Let's Encrypt auto-certs                         │
└─────────────────────────────────────────────────────┘
```

## Features

- **CLI** — Direct Easypanel tRPC control (projects, services, domains, users, certs, settings)
- **gRPC Server** — Multi-tenant PaaS adapter with bearer token authentication
- **Container Deployments** — Deploy Docker images with auto-assigned domains
- **Compose Stacks** — Deploy docker-compose with per-service domain routing (ports auto-stripped for security)
- **Domain Management** — Default subdomains + custom domains with HTTPS
- **Lifecycle Control** — Start, stop, restart, scale, update env/resources
- **Resource Limits** — CPU and memory constraints per service

## Quick Start

### Prerequisites

- Go 1.21+
- Access to an Easypanel instance with API key
- (Optional) `protoc` + `protoc-gen-go` + `protoc-gen-go-grpc` for proto regeneration

### Setup

```bash
git clone git@github.com:igun997/deploy-everything.git
cd deploy-everything
cp .env.example .env
# Edit .env with your credentials
```

### Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `EASYPANEL_ENDPOINT` | Yes | Easypanel panel URL (e.g. `https://panel.example.com`) |
| `EASYPANEL_API_KEY` | Yes | Easypanel API key |
| `GRPC_PORT` | No | gRPC listen port (default: `50051`) |
| `GRPC_AUTH_TOKENS` | Yes* | Comma-separated bearer tokens for gRPC clients |
| `DEFAULT_DOMAIN` | Yes* | Easypanel wildcard domain (e.g. `xyz.easypanel.host`) |
| `CUSTOM_DOMAIN` | No | Your custom wildcard domain (e.g. `apps.example.com`) |

*Required for gRPC server only.

---

## CLI Usage

```bash
# Build
go build -o deploy-everything .

# Load env
source .env
export EASYPANEL_ENDPOINT EASYPANEL_API_KEY
```

### Projects

```bash
./deploy-everything projects list
./deploy-everything projects inspect <project>
./deploy-everything projects create <project>
./deploy-everything projects destroy <project>
```

### Services

```bash
# Create services (types: app, mysql, mariadb, postgres, mongo, redis, compose)
./deploy-everything services create <project> <service> <type>
./deploy-everything services destroy <project> <service> <type>

# Docker image management
./deploy-everything services set-image <project> <service> <image>
./deploy-everything services deploy <project> <service> <type>

# Lifecycle
./deploy-everything services start <project> <service> <type>
./deploy-everything services stop <project> <service> <type>
./deploy-everything services restart <project> <service> <type>
./deploy-everything services inspect <project> <service> <type>

# Environment
./deploy-everything services set-env <project> <service> <type> "KEY1=val1\nKEY2=val2"

# Compose
./deploy-everything services compose-set <project> <service> <docker-compose.yml>
./deploy-everything services compose-deploy <project> <service>

# WordPress
./deploy-everything wordpress create <project> <service>
./deploy-everything wordpress deploy <project> <service>
```

### Domains

```bash
./deploy-everything domains list <project> <service>
./deploy-everything domains create <project> <service> <host> [--port 80] [--https]
./deploy-everything domains delete <id>
```

### Other Commands

```bash
./deploy-everything whoami
./deploy-everything users list
./deploy-everything actions list
./deploy-everything certs list
./deploy-everything settings ip
./deploy-everything settings domain
./deploy-everything license info
```

---

## gRPC Server

### Build & Run

```bash
go build -o grpc-server ./cmd/grpc-server/
./grpc-server
# Output: gRPC PaaS server listening on :50051
```

### Authentication

All gRPC calls require the `authorization` metadata header with a valid token:

```bash
grpcurl -plaintext -H "authorization: your-token" \
  localhost:50051 paas.PaaS/ListServices
```

Tokens are configured via `GRPC_AUTH_TOKENS` (comma-separated for multi-tenant).

### RPC Methods

| Method | Description |
|--------|-------------|
| `DeployContainer` | Deploy Docker image → create service + set image + env + deploy + auto-domain |
| `DeployCompose` | Deploy docker-compose stack (strips `ports:`, routes via `composeService`) |
| `DestroyService` | Remove service and all associated domains |
| `GetServiceStatus` | Service details: name, type, image, env, domains, deploy URL |
| `ListServices` | All services in a project |
| `AddDomain` | Attach domain to service (supports compose sub-services) |
| `RemoveDomain` | Detach domain by ID |
| `ListDomains` | List all domains for a service |
| `UpdateEnv` | Set environment variables |
| `RestartService` | Restart service |
| `StopService` | Stop service |
| `StartService` | Start service |
| `GetLogs` | Fetch service logs |
| `ScaleService` | Set replica count |
| `UpdateResources` | Set CPU/memory limits |

### Examples

#### Deploy a container

```bash
grpcurl -plaintext -H "authorization: your-token" -d '{
  "project": "myproject",
  "service": "webapp",
  "image": "nginx:alpine",
  "env": {"NODE_ENV": "production"},
  "port": 80
}' localhost:50051 paas.PaaS/DeployContainer
```

Response:
```json
{
  "serviceId": "myproject/webapp",
  "defaultDomain": "myproject-webapp.xyz.easypanel.host",
  "deployUrl": "http://...",
  "status": "deploying"
}
```

#### Deploy a compose stack

```bash
grpcurl -plaintext -H "authorization: your-token" -d '{
  "project": "myproject",
  "service": "stack",
  "composeContent": "services:\n  web:\n    image: wordpress:6\n    expose:\n      - \"80\"\n  db:\n    image: mysql:8\n    environment:\n      MYSQL_ROOT_PASSWORD: secret\n",
  "domains": [
    {"composeService": "web", "port": 80}
  ]
}' localhost:50051 paas.PaaS/DeployCompose
```

#### Add a custom domain

```bash
grpcurl -plaintext -H "authorization: your-token" -d '{
  "project": "myproject",
  "service": "webapp",
  "host": "app.yourdomain.com",
  "port": 80,
  "https": true
}' localhost:50051 paas.PaaS/AddDomain
```

#### Scale service

```bash
grpcurl -plaintext -H "authorization: your-token" -d '{
  "project": "myproject",
  "service": "webapp",
  "serviceType": "app",
  "replicas": 3
}' localhost:50051 paas.PaaS/ScaleService
```

---

## Project Structure

```
.
├── main.go                     # CLI entrypoint
├── cmd/
│   ├── root.go                 # Cobra root command
│   ├── panel_client.go         # Direct Easypanel tRPC HTTP client
│   ├── projects.go             # CLI: project commands
│   ├── services.go             # CLI: service commands (app/db/compose)
│   ├── domains.go              # CLI: domain commands
│   ├── actions.go              # CLI: deployment actions
│   ├── users.go                # CLI: user management
│   ├── settings.go             # CLI: panel settings
│   ├── certs.go                # CLI: certificates
│   ├── license.go              # CLI: license info
│   ├── wordpress.go            # CLI: WordPress shortcuts
│   ├── whoami.go               # CLI: auth check
│   └── grpc-server/
│       └── main.go             # gRPC server entrypoint
├── internal/
│   ├── auth/
│   │   └── interceptor.go     # gRPC auth interceptor (unary + stream)
│   ├── easypanel/
│   │   └── client.go          # Reusable Easypanel HTTP client
│   └── server/
│       └── paas.go            # PaaS gRPC service implementation
├── proto/
│   ├── paas.proto             # Protobuf service definition
│   ├── paas.pb.go             # Generated message types
│   └── paas_grpc.pb.go        # Generated gRPC stubs
├── grpc_e2e_test.go           # E2E tests (live panel)
├── .env.example               # Environment template
├── .gitignore
├── go.mod
└── go.sum
```

## Domain Routing

### Default Domains
Services automatically get a subdomain: `{project}-{service}.{DEFAULT_DOMAIN}`

For compose services: `{project}-{service}-{composeService}.{DEFAULT_DOMAIN}`

### Custom Domains
Point a wildcard DNS (`*.apps.example.com`) to your Easypanel server IP, then attach domains via `AddDomain`.

HTTPS is auto-provisioned via Let's Encrypt through Easypanel's Traefik.

### Compose Port Security
The gRPC server **automatically strips `ports:` directives** from compose content. Only `expose:` is allowed — Traefik handles external routing. This prevents containers from binding directly to host ports.

---

## Testing

```bash
# Run E2E tests (requires live Easypanel instance)
go test -v -run "TestGRPC_" -timeout 180s

# Individual tests
go test -v -run TestGRPC_AuthReject -timeout 30s
go test -v -run TestGRPC_DeployContainerE2E -timeout 120s
go test -v -run TestGRPC_DeployComposeE2E -timeout 120s
go test -v -run TestGRPC_UpdateResources -timeout 60s
```

Tests create real services on the panel, verify HTTP reachability, and clean up after themselves.

---

## Regenerating Proto

```bash
protoc --go_out=. --go_opt=paths=source_relative \
       --go-grpc_out=. --go-grpc_opt=paths=source_relative \
       proto/paas.proto
```

## License

MIT
