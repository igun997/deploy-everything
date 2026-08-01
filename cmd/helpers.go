package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}

func mustInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid integer: %s\n", s)
		os.Exit(1)
	}
	return n
}

func mustFloat(s string) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid number: %s\n", s)
		os.Exit(1)
	}
	return f
}

func mustParseJSON(s string) any {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		fmt.Fprintf(os.Stderr, "invalid JSON: %s\n", err)
		os.Exit(1)
	}
	return v
}
