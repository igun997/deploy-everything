package easypanel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Supported panel range. The route surface this project depends on
// (services.app.*, services.compose.*, domains.*, logs.*, projects.*) is
// identical across 2.32.0 through 2.33.1. Both bounds are backed by pinned
// route surfaces in testdata, and MinSupportedVersion must match the oldest one.
const (
	MinSupportedVersion = "2.32.0"
	MaxTestedVersion    = "2.33.1"
)

// versionCacheTTL keeps the version probe cheap without pinning a stale value
// across a panel upgrade.
const versionCacheTTL = 10 * time.Minute

// Version is a parsed panel version.
type Version struct {
	Raw   string
	Major int
	Minor int
	Patch int
}

func (v Version) String() string {
	if v.Raw != "" {
		return v.Raw
	}
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare returns -1, 0 or 1 comparing v against o by major, minor, patch.
func (v Version) Compare(o Version) int {
	for _, pair := range [][2]int{{v.Major, o.Major}, {v.Minor, o.Minor}, {v.Patch, o.Patch}} {
		if pair[0] < pair[1] {
			return -1
		}
		if pair[0] > pair[1] {
			return 1
		}
	}
	return 0
}

// AtLeast reports whether v >= other.
func (v Version) AtLeast(other Version) bool { return v.Compare(other) >= 0 }

// ParseVersion accepts "2.33.0", "v2.33.0" and "2.33.0-canary".
func ParseVersion(raw string) (Version, error) {
	v := Version{Raw: raw}
	s := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || parts[0] == "" {
		return Version{}, fmt.Errorf("parse version %q", raw)
	}
	nums := make([]int, 3)
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return Version{}, fmt.Errorf("parse version %q: %w", raw, err)
		}
		nums[i] = n
	}
	v.Major, v.Minor, v.Patch = nums[0], nums[1], nums[2]
	return v, nil
}

// SupportRange reports whether ver is inside the verified support window.
// tooOld services get rejected by callers; newer-than-tested only warns.
func SupportRange(ver Version) (tooOld, untested bool) {
	minV, _ := ParseVersion(MinSupportedVersion)
	maxV, _ := ParseVersion(MaxTestedVersion)
	return ver.Compare(minV) < 0, ver.Compare(maxV) > 0
}

// PanelVersion reads the panel version from its OpenAPI document. That route
// exists in every release this project supports, unlike /api/cli.json which
// was only added in 2.33.
func (c *Client) PanelVersion(ctx context.Context) (Version, error) {
	c.versionMu.Lock()
	defer c.versionMu.Unlock()
	if c.version.Raw != "" && time.Now().Before(c.versionExpiry) {
		return c.version, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/openapi.json", nil)
	if err != nil {
		return Version{}, fmt.Errorf("panel version request: %w", err)
	}
	req.Header.Set("Authorization", c.token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Version{}, fmt.Errorf("panel version: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return Version{}, fmt.Errorf("panel version: HTTP %d", resp.StatusCode)
	}

	// The document is large; only info.version is needed.
	var doc struct {
		Info struct {
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return Version{}, fmt.Errorf("panel version decode: %w", err)
	}
	if doc.Info.Version == "" {
		return Version{}, fmt.Errorf("panel version missing from OpenAPI document")
	}

	ver, err := ParseVersion(doc.Info.Version)
	if err != nil {
		return Version{}, err
	}
	c.version = ver
	c.versionExpiry = time.Now().Add(versionCacheTTL)
	return ver, nil
}

// LogSettings mirrors the panel's `settings.logs` record. A nil result means log
// aggregation was never configured, so Loki is not deployed.
type LogSettings struct {
	Enabled        bool   `json:"enabled"`
	RetentionType  string `json:"retentionType"`
	RetentionValue int    `json:"retentionValue"`
}

// logSettingsTTL is short: operators can toggle log aggregation at any time.
const logSettingsTTL = 30 * time.Second

// LogAggregation reports the panel's log aggregation settings. It returns nil
// when the panel has no log settings at all, which is how an unconfigured
// panel presents itself.
func (c *Client) LogAggregation(ctx context.Context) (*LogSettings, error) {
	c.logsMu.Lock()
	defer c.logsMu.Unlock()
	if time.Now().Before(c.logsExpiry) {
		return c.logs, nil
	}

	var resp Response[*LogSettings]
	if err := c.Call(ctx, RouteLogsGetSettings, nil, &resp); err != nil {
		return nil, err
	}
	c.logs = resp.JSON
	c.logsExpiry = time.Now().Add(logSettingsTTL)
	return c.logs, nil
}

// InvalidateLogAggregation drops the cached log settings. Callers use this after
// acting on a "disabled" result so that enabling aggregation in the panel takes
// effect on the next call instead of after the cache TTL.
func (c *Client) InvalidateLogAggregation() {
	c.logsMu.Lock()
	defer c.logsMu.Unlock()
	c.logs = nil
	c.logsExpiry = time.Time{}
}

// versionState is embedded in Client; kept here so the cache fields live next
// to the code that uses them.
type versionState struct {
	versionMu     sync.Mutex
	version       Version
	versionExpiry time.Time

	logsMu     sync.Mutex
	logs       *LogSettings
	logsExpiry time.Time
}
