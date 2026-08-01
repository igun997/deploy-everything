package main

import (
	"os"

	"github.com/igun997/deploy-everything/cmd"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
