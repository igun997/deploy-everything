package server

import (
	"encoding/json"
	"testing"
)

// The panel returns log data grouped by label set, Loki style.
const panelLogResponse = `{
  "entries": [
    {
      "stream": {"stream": "stderr", "detected_level": "error"},
      "values": [
        ["1700000000000000200", "boom"],
        ["1700000000000000100", "warming up"]
      ]
    },
    {
      "stream": {"stream": "stdout", "detected_level": "info"},
      "values": [
        ["1700000000000000150", "listening on :3000"]
      ]
    }
  ]
}`

func TestFlattenLogsOrdersOldestFirst(t *testing.T) {
	var l lokiLogs
	if err := json.Unmarshal([]byte(panelLogResponse), &l); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	entries := flattenLogs(l)
	if len(entries) != 3 {
		t.Fatalf("want 3 entries, got %d", len(entries))
	}

	wantLines := []string{"warming up", "listening on :3000", "boom"}
	for i, want := range wantLines {
		if entries[i].Line != want {
			t.Errorf("entry %d: want line %q, got %q", i, want, entries[i].Line)
		}
	}

	if got := entries[2].Level; got != "error" {
		t.Errorf("want level error on last entry, got %q", got)
	}
	if got := entries[2].Stream; got != "stderr" {
		t.Errorf("want stream stderr on last entry, got %q", got)
	}
	if got := entries[0].Timestamp; got != "1700000000000000100" {
		t.Errorf("want first timestamp 1700000000000000100, got %q", got)
	}
}

func TestFlattenLogsAcceptsNumericTimestamps(t *testing.T) {
	var l lokiLogs
	body := `{"entries":[{"stream":{},"values":[[1700000000000000100,"one"]]}]}`
	if err := json.Unmarshal([]byte(body), &l); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	entries := flattenLogs(l)
	if len(entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(entries))
	}
	if entries[0].Timestamp != "1700000000000000100" {
		t.Errorf("want numeric timestamp preserved, got %q", entries[0].Timestamp)
	}
}

func TestFlattenLogsFallsBackToLabelsKey(t *testing.T) {
	// The panel UI reads labels from `stream`, but its own helper names the
	// same map `labels` after flattening. Accept both.
	var l lokiLogs
	body := `{"entries":[{"labels":{"detected_level":"warn"},"values":[["1","careful"]]}]}`
	if err := json.Unmarshal([]byte(body), &l); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	entries := flattenLogs(l)
	if len(entries) != 1 || entries[0].Level != "warn" {
		t.Fatalf("want one warn entry, got %+v", entries)
	}
}

func TestFlattenLogsSkipsMalformedPairs(t *testing.T) {
	var l lokiLogs
	body := `{"entries":[{"stream":{},"values":[["only-timestamp"],["1","kept"]]}]}`
	if err := json.Unmarshal([]byte(body), &l); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	entries := flattenLogs(l)
	if len(entries) != 1 || entries[0].Line != "kept" {
		t.Fatalf("want only the well formed pair, got %+v", entries)
	}
}

func TestFlattenLogsEmpty(t *testing.T) {
	if entries := flattenLogs(lokiLogs{}); len(entries) != 0 {
		t.Fatalf("want no entries, got %d", len(entries))
	}
	if got := joinLogLines(nil); got != "" {
		t.Fatalf("want empty string, got %q", got)
	}
}

func TestJoinLogLines(t *testing.T) {
	var l lokiLogs
	if err := json.Unmarshal([]byte(panelLogResponse), &l); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	want := "warming up\nlistening on :3000\nboom"
	if got := joinLogLines(flattenLogs(l)); got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestRequireDeployConfigSupportOnlyAllowsApp(t *testing.T) {
	if err := requireDeployConfigSupport("app", "scale"); err != nil {
		t.Fatalf("want app supported, got %v", err)
	}
	for _, svcType := range []string{"compose", "mysql", "wordpress"} {
		if err := requireDeployConfigSupport(svcType, "scale"); err == nil {
			t.Errorf("want error for %s, got nil", svcType)
		}
	}
}
