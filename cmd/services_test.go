package cmd

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestFlattenLogLinesPreservesNanosecondTimestampOrdering(t *testing.T) {
	// These timestamps differ beyond float64's exact integer range. Decoding
	// through any would collapse precision and can reverse cross-stream order.
	body := `{"entries":[
		{"stream":{},"values":[[1700000000000000200,"third"],[1700000000000000001,"first"]]},
		{"stream":{},"values":[[1700000000000000100,"second"]]}
	]}`
	var result logQueryResult
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	got := flattenLogLines(result)
	want := []string{"first", "second", "third"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("want %v, got %v", want, got)
	}
}
