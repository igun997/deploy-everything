package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"strings"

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
