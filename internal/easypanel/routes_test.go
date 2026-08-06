package easypanel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// panelSurface is the pinned route surface extracted from an Easypanel image.
// Regenerate with scripts/panel-surface.sh.
type panelSurface struct {
	PanelVersion string `json:"panelVersion"`
	Procedures   map[string]struct {
		Kind        string   `json:"kind"`
		OperationID string   `json:"operationId"`
		Required    []string `json:"required"`
		Optional    []string `json:"optional"`
	} `json:"procedures"`
}

func loadSurfaces(t *testing.T) map[string]panelSurface {
	t.Helper()
	paths, err := filepath.Glob("testdata/panel-surface-*.json")
	if err != nil {
		t.Fatalf("glob surfaces: %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("no pinned panel surfaces in testdata")
	}
	out := make(map[string]panelSurface, len(paths))
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		var s panelSurface
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if s.PanelVersion == "" || len(s.Procedures) == 0 {
			t.Fatalf("%s: empty surface", p)
		}
		out[s.PanelVersion] = s
	}
	return out
}

// TestRequiredRoutesExistInEverySupportedPanel is the guard against silent
// panel API drift: every route this project calls must exist in every pinned
// release inside the supported window.
func TestRequiredRoutesExistInEverySupportedPanel(t *testing.T) {
	surfaces := loadSurfaces(t)
	routes := RequiredRoutes()
	if len(routes) == 0 {
		t.Fatal("RequiredRoutes is empty")
	}

	for version, surface := range surfaces {
		for _, route := range routes {
			if _, ok := surface.Procedures[route]; !ok {
				t.Errorf("panel %s does not expose %s", version, route)
			}
		}
	}
}

// TestSupportWindowMatchesPinnedSurfaces keeps the documented support range and
// the pinned fixtures from drifting apart.
func TestSupportWindowMatchesPinnedSurfaces(t *testing.T) {
	surfaces := loadSurfaces(t)
	versions := make([]Version, 0, len(surfaces))
	for raw := range surfaces {
		v, err := ParseVersion(raw)
		if err != nil {
			t.Fatalf("parse pinned version %q: %v", raw, err)
		}
		versions = append(versions, v)
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].Compare(versions[j]) < 0 })

	oldest, newest := versions[0], versions[len(versions)-1]
	minV, err := ParseVersion(MinSupportedVersion)
	if err != nil {
		t.Fatalf("parse MinSupportedVersion: %v", err)
	}
	maxV, err := ParseVersion(MaxTestedVersion)
	if err != nil {
		t.Fatalf("parse MaxTestedVersion: %v", err)
	}

	if oldest.Compare(minV) != 0 {
		// A floor without a fixture would never be exercised by
		// TestRequiredRoutesExistInEverySupportedPanel.
		t.Errorf("oldest pinned surface is %s but MinSupportedVersion is %s", oldest, MinSupportedVersion)
	}
	if newest.Compare(maxV) != 0 {
		t.Errorf("newest pinned surface is %s but MaxTestedVersion is %s", newest, MaxTestedVersion)
	}
}

// TestPinnedSurfacesAgreeOnUsedRoutes documents that the routes this project
// depends on take the same inputs in every supported release. If a future panel
// changes one, this test points at the exact field difference.
func TestPinnedSurfacesAgreeOnUsedRoutes(t *testing.T) {
	surfaces := loadSurfaces(t)
	type shape struct {
		required string
		optional string
	}

	for _, route := range RequiredRoutes() {
		seen := map[shape][]string{}
		for version, surface := range surfaces {
			proc, ok := surface.Procedures[route]
			if !ok {
				continue // reported by TestRequiredRoutesExistInEverySupportedPanel
			}
			key := shape{
				required: join(proc.Required),
				optional: join(proc.Optional),
			}
			seen[key] = append(seen[key], version)
		}
		if len(seen) > 1 {
			t.Errorf("%s input shape differs across panels: %v", route, seen)
		}
	}
}

func join(in []string) string {
	sorted := append([]string(nil), in...)
	sort.Strings(sorted)
	out := ""
	for i, s := range sorted {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}

func TestParseVersion(t *testing.T) {
	cases := map[string]Version{
		"2.33.0":        {Major: 2, Minor: 33, Patch: 0},
		"v2.32.2":       {Major: 2, Minor: 32, Patch: 2},
		"2.33.1-canary": {Major: 2, Minor: 33, Patch: 1},
		"2.34":          {Major: 2, Minor: 34, Patch: 0},
		"3":             {Major: 3, Minor: 0, Patch: 0},
	}
	for raw, want := range cases {
		got, err := ParseVersion(raw)
		if err != nil {
			t.Fatalf("ParseVersion(%q): %v", raw, err)
		}
		if got.Major != want.Major || got.Minor != want.Minor || got.Patch != want.Patch {
			t.Errorf("ParseVersion(%q) = %d.%d.%d, want %d.%d.%d",
				raw, got.Major, got.Minor, got.Patch, want.Major, want.Minor, want.Patch)
		}
	}
	if _, err := ParseVersion("not-a-version"); err == nil {
		t.Error("expected error for non-numeric version")
	}
}

func TestSupportRange(t *testing.T) {
	tooOld, untested := SupportRange(Version{Major: 2, Minor: 31, Patch: 0})
	if !tooOld || untested {
		t.Errorf("2.31.0: tooOld=%v untested=%v, want true/false", tooOld, untested)
	}
	tooOld, untested = SupportRange(Version{Major: 2, Minor: 33, Patch: 0})
	if tooOld || untested {
		t.Errorf("2.33.0: tooOld=%v untested=%v, want false/false", tooOld, untested)
	}
	tooOld, untested = SupportRange(Version{Major: 2, Minor: 34, Patch: 0})
	if tooOld || !untested {
		t.Errorf("2.34.0: tooOld=%v untested=%v, want false/true", tooOld, untested)
	}
}
