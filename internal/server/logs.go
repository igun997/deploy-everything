package server

import (
	"encoding/json"
	"sort"
	"strings"

	pb "github.com/igun997/deploy-everything/proto"
)

// defaultLogLimit matches what the panel UI requests for an initial log view.
const defaultLogLimit = 200

// maxLogLimit is the panel's zod ceiling on logs.query*ServiceLogs limit.
// Sending more is rejected as a validation error, so clamp instead.
const maxLogLimit = 1000

// validLogStreams are the only stream values the panel accepts.
var validLogStreams = map[string]bool{"stdout": true, "stderr": true}

// lokiStream is one label-set group in a panel log response. The panel proxies
// its log store (Loki-shaped), so each group carries a label map plus
// [timestamp, line] pairs.
type lokiStream struct {
	Stream map[string]string `json:"stream"`
	Values [][]json.RawMessage
}

// UnmarshalJSON accepts the panel's `values: [[ts, line], ...]` shape where
// both elements are strings, tolerating numeric timestamps.
func (l *lokiStream) UnmarshalJSON(b []byte) error {
	var raw struct {
		Stream map[string]string   `json:"stream"`
		Values [][]json.RawMessage `json:"values"`
		Labels map[string]string   `json:"labels"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	l.Stream = raw.Stream
	if l.Stream == nil {
		l.Stream = raw.Labels
	}
	l.Values = raw.Values
	return nil
}

// lokiLogs is the panel log query response envelope.
type lokiLogs struct {
	Entries []lokiStream `json:"entries"`
}

// flattenLogs turns the panel's grouped log response into a flat, oldest-first
// list of entries. Label metadata is preserved where the panel supplies it:
// `detected_level` becomes level and `stream` becomes stream, mirroring how the
// panel UI renders each line.
func flattenLogs(l lokiLogs) []*pb.LogEntry {
	var out []*pb.LogEntry
	for _, group := range l.Entries {
		for _, pair := range group.Values {
			if len(pair) < 2 {
				continue
			}
			out = append(out, &pb.LogEntry{
				Timestamp: rawToString(pair[0]),
				Line:      rawToString(pair[1]),
				Level:     group.Stream["detected_level"],
				Stream:    group.Stream["stream"],
			})
		}
	}
	// Timestamps are nanosecond strings of equal width in practice, so a
	// lexical comparison orders them correctly and avoids overflow concerns.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Timestamp, out[j].Timestamp
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
	return out
}

// rawToString unwraps a JSON string, falling back to the raw token for numbers.
func rawToString(r json.RawMessage) string {
	var s string
	if err := json.Unmarshal(r, &s); err == nil {
		return s
	}
	return strings.Trim(string(r), `"`)
}

// joinLogLines renders entries as newline separated text for clients that only
// read the flat `logs` field.
func joinLogLines(entries []*pb.LogEntry) string {
	if len(entries) == 0 {
		return ""
	}
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		lines = append(lines, e.Line)
	}
	return strings.Join(lines, "\n")
}
