// Package update checks GitHub for a newer mgrep release.
//
// The check is built to never get in the way of a search:
//   - The result is cached for 24h, so the network is hit at most once a day.
//   - The HTTP request is bounded by a 1s timeout and honours ctx (Ctrl+C).
//   - Every failure is silent: no notice is better than a broken search.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// repo is the GitHub repository releases are checked against.
// It is a var, not a const, so a build can point it elsewhere with
// -ldflags "-X github.com/AhmedAlaa27/go-mgrep/update.repo=owner/name".
var repo = "AhmedAlaa27/go-mgrep"

const (
	cacheTTL = 24 * time.Hour
	timeout  = time.Second
)

// cache is what gets stored on disk between runs.
type cache struct {
	CheckedAt time.Time `json:"checked_at"`
	Latest    string    `json:"latest"`
}

// Check returns a notice if a release newer than current exists, or "" otherwise.
// Dev builds and MGREP_NO_UPDATE_CHECK=1 skip the check entirely.
func Check(ctx context.Context, current string) string {
	if current == "dev" || os.Getenv("MGREP_NO_UPDATE_CHECK") != "" {
		return ""
	}
	latest := latestVersion(ctx)
	if !newer(latest, current) {
		return ""
	}
	return fmt.Sprintf("mgrep %s is available (you have %s). Update: git pull, then re-run the install script.", latest, current)
}

// latestVersion returns the newest release tag, from the cache when it is fresh.
// A failed fetch still refreshes CheckedAt (keeping the old Latest), so being
// offline costs one attempt per day instead of one per run.
func latestVersion(ctx context.Context) string {
	path := cachePath()
	c := readCache(path)
	if time.Since(c.CheckedAt) < cacheTTL {
		return c.Latest
	}
	if latest, err := fetchLatest(ctx); err == nil {
		c.Latest = latest
	}
	c.CheckedAt = time.Now()
	writeCache(path, c)
	return c.Latest
}

// fetchLatest asks the GitHub API for the latest release's tag.
func fetchLatest(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "mgrep-update-check") // GitHub rejects requests without one.

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github: %s", resp.Status) // e.g. 404 before the first release.
	}

	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", err
	}
	return release.TagName, nil
}

// cachePath is ~/.cache/mgrep/update.json on Linux, %LocalAppData%\mgrep\update.json on Windows.
// It returns "" when there is no cache dir; reads and writes then quietly do nothing.
func cachePath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "mgrep", "update.json")
}

// readCache returns the zero cache (CheckedAt in the distant past) when the file is missing or invalid.
func readCache(path string) cache {
	var c cache
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &c)
	}
	return c
}

func writeCache(path string, c cache) {
	if path == "" {
		return
	}
	data, err := json.Marshal(c)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		_ = os.WriteFile(path, data, 0o644)
	}
}

// newer reports whether version latest is greater than current.
// Anything after a "-" is ignored, so a build like v0.1.0-3-gabc123 (from git describe)
// compares as v0.1.0. Unparsable versions are never newer.
func newer(latest, current string) bool {
	l, ok1 := parse(latest)
	c, ok2 := parse(current)
	return ok1 && ok2 && slices.Compare(l, c) > 0
}

// parse turns "v1.2.3" into []int{1, 2, 3}.
func parse(v string) ([]int, bool) {
	core, _, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return nil, false
	}
	nums := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		nums[i] = n
	}
	return nums, true
}
