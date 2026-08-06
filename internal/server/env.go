package server

import "strings"

// redactedValue replaces env values when a caller does not ask for them.
const redactedValue = "<redacted>"

// redactEnvValues keeps env keys but hides their values. The panel stores
// secrets (API keys, tokens, database passwords) in the same env blob it returns
// from its inspect routes, and a gRPC token is panel-wide: any caller can read
// any project. Keys are enough to see how a service is configured, so values are
// only returned when the request explicitly asks for them.
//
// Comments, blank lines and lines without `=` are preserved as-is: they carry no
// values, and dropping them would change the env content a caller round-trips.
func redactEnvValues(env string) string {
	if env == "" {
		return ""
	}
	lines := strings.Split(env, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, _, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		lines[i] = key + "=" + redactedValue
	}
	return strings.Join(lines, "\n")
}
