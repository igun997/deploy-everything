package main

import "testing"

func TestEnvBool(t *testing.T) {
	cases := map[string]bool{
		"":      false,
		"0":     false,
		"false": false,
		"no":    false, // not a Go bool literal, so it stays off
		"1":     true,
		"true":  true,
		"TRUE":  true,
		"t":     true,
	}
	for value, want := range cases {
		t.Setenv("EASYPANEL_SKIP_VERSION_CHECK", value)
		if got := envBool("EASYPANEL_SKIP_VERSION_CHECK"); got != want {
			t.Errorf("envBool(%q) = %v, want %v", value, got, want)
		}
	}
}
