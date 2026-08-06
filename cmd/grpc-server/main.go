package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/igun997/deploy-everything/internal/auth"
	"github.com/igun997/deploy-everything/internal/easypanel"
	"github.com/igun997/deploy-everything/internal/server"
	"github.com/igun997/deploy-everything/internal/version"
	pb "github.com/igun997/deploy-everything/proto"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	_ = godotenv.Load()

	if len(os.Args) > 1 && (os.Args[1] == "version" || os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Println(version.String())
		return
	}

	// Config from env
	endpoint := mustEnv("EASYPANEL_ENDPOINT")
	token := mustEnv("EASYPANEL_API_KEY")
	grpcPort := getEnv("GRPC_PORT", "50051")
	grpcTokens := mustEnv("GRPC_AUTH_TOKENS")   // comma-separated tokens
	defaultDomain := mustEnv("DEFAULT_DOMAIN")  // e.g. cv911b.easypanel.host
	customDomain := getEnv("CUSTOM_DOMAIN", "") // e.g. srv-opc.ciptadusa.com

	// Easypanel client
	ep := easypanel.NewClient(endpoint, token)

	// Probe the panel version so route drift shows up at boot instead of on the
	// first failing RPC. Never fatal: a slow or briefly unreachable panel should
	// not stop the server from serving.
	if !envBool("EASYPANEL_SKIP_VERSION_CHECK") {
		reportPanelVersion(ep, endpoint)
	}

	// Auth tokens
	tokens := strings.Split(grpcTokens, ",")
	for i := range tokens {
		tokens[i] = strings.TrimSpace(tokens[i])
	}

	// gRPC server with auth interceptor
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(auth.Interceptor(tokens)),
		grpc.StreamInterceptor(auth.StreamInterceptor(tokens)),
	)

	// Register PaaS service
	paasServer := server.NewPaaSServer(ep, defaultDomain, customDomain)
	pb.RegisterPaaSServer(grpcServer, paasServer)

	// Enable reflection for debugging (grpcurl, etc)
	reflection.Register(grpcServer)

	// Listen
	lis, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	fmt.Printf("grpc-server %s\n", version.String())
	fmt.Printf("gRPC PaaS server listening on :%s\n", grpcPort)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

// envBool reads a boolean switch. Anything Go's parser rejects (including an
// unset value) counts as false, so EASYPANEL_SKIP_VERSION_CHECK=0 keeps the
// probe enabled.
func envBool(key string) bool {
	v, err := strconv.ParseBool(os.Getenv(key))
	return err == nil && v
}

// reportPanelVersion logs the panel version and whether it falls inside the
// verified support window. Set EASYPANEL_SKIP_VERSION_CHECK to skip the probe.
func reportPanelVersion(ep *easypanel.Client, endpoint string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ver, err := ep.PanelVersion(ctx)
	if err != nil {
		log.Printf("warning: could not read Easypanel version from %s: %v", endpoint, err)
		return
	}

	tooOld, untested := easypanel.SupportRange(ver)
	switch {
	case tooOld:
		log.Printf("warning: Easypanel %s is older than the supported minimum %s; routes may be missing",
			ver, easypanel.MinSupportedVersion)
	case untested:
		log.Printf("warning: Easypanel %s is newer than the newest tested release %s; run scripts/panel-surface.sh to refresh the pinned route surface",
			ver, easypanel.MaxTestedVersion)
	default:
		log.Printf("Easypanel %s (supported range %s..%s)", ver, easypanel.MinSupportedVersion, easypanel.MaxTestedVersion)
	}
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("%s not set", key)
	}
	return v
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
