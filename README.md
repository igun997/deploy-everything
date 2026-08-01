# deploy-everything

Easypanel tRPC CLI + gRPC PaaS adapter for container deployment platform.

## CLI

```bash
# Configure
cp .env.example .env
# Edit with your Easypanel endpoint and API key

# Build
go build -o deploy-everything .

# Usage
./deploy-everything projects list
./deploy-everything services create myproject myapp app
./deploy-everything services set-image myproject myapp nginx:alpine
./deploy-everything services deploy myproject myapp app
./deploy-everything domains create myproject myapp app.example.com
```

## gRPC Server

PaaS adapter exposing Easypanel as a gRPC service with bearer token auth.

```bash
# Build
go build -o grpc-server ./cmd/grpc-server/

# Run
export EASYPANEL_ENDPOINT=https://panel.example.com
export EASYPANEL_API_KEY=your-api-key
export GRPC_PORT=50051
export GRPC_AUTH_TOKENS=token1,token2
export DEFAULT_DOMAIN=xyz.easypanel.host
export CUSTOM_DOMAIN=apps.example.com

./grpc-server
```

### gRPC Methods

| Method | Description |
|--------|-------------|
| `DeployContainer` | Deploy Docker image with auto-domain |
| `DeployCompose` | Deploy docker-compose stack (sanitizes ports) |
| `DestroyService` | Remove service + all domains |
| `GetServiceStatus` | Inspect running service |
| `ListServices` | List all services in project |
| `AddDomain` | Attach custom/default domain |
| `RemoveDomain` | Detach domain |
| `ListDomains` | List service domains |
| `UpdateEnv` | Set env vars |
| `RestartService` | Restart |
| `StopService` | Stop |
| `StartService` | Start |
| `GetLogs` | Service logs |
| `ScaleService` | Set replicas |
| `UpdateResources` | Set CPU/memory limits |

### Auth

All requests require `authorization` metadata header with a valid token from `GRPC_AUTH_TOKENS`.

```bash
grpcurl -plaintext -H "authorization: your-token" \
  -d '{"project":"myproj","service":"myapp","image":"nginx:alpine"}' \
  localhost:50051 paas.PaaS/DeployContainer
```

## .env.example

```
EASYPANEL_ENDPOINT=https://panel.example.com
EASYPANEL_API_KEY=your-api-key
GRPC_PORT=50051
GRPC_AUTH_TOKENS=your-grpc-token
DEFAULT_DOMAIN=xyz.easypanel.host
CUSTOM_DOMAIN=apps.example.com
```
