package updatecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// Repo is the public GitHub repository whose Releases are the update source.
	Repo = "wuhen8/fletra"
	// LatestAPIURL is the GitHub REST endpoint for the newest published release.
	LatestAPIURL = "https://api.github.com/repos/" + Repo + "/releases/latest"
	// ReleasesPageURL is the human-readable release list.
	ReleasesPageURL = "https://github.com/" + Repo + "/releases"

	maxReleaseBytes = 4 << 20
	requestTimeout  = 12 * time.Second
)

// Asset is one downloadable file attached to a release.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Release is the subset of the GitHub Releases API the About page needs.
type Release struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []Asset   `json:"assets"`
}

// Version returns the release version without a leading v.
func (r Release) Version() string {
	return strings.TrimPrefix(strings.TrimSpace(r.TagName), "v")
}

// NormalizeMirror trims a configured GitHub accelerator and validates that it
// is an http(s) base URL or a {url} template. An empty value means direct.
func NormalizeMirror(raw string) (string, error) {
	mirror := strings.TrimSpace(raw)
	if mirror == "" {
		return "", nil
	}
	probe := mirror
	if strings.Contains(probe, "{url}") {
		probe = strings.ReplaceAll(probe, "{url}", "https://example.com/a")
	}
	u, err := url.Parse(probe)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("GitHub 加速地址需以 http:// 或 https:// 开头")
	}
	if strings.Contains(mirror, "{url}") {
		return mirror, nil
	}
	return strings.TrimRight(mirror, "/"), nil
}

// ApplyMirror prefixes a GitHub URL with the configured accelerator. A mirror
// containing {url} replaces the placeholder instead of prepending; an empty
// mirror returns the original URL.
func ApplyMirror(mirror, raw string) string {
	mirror = strings.TrimSpace(mirror)
	if mirror == "" || raw == "" {
		return raw
	}
	if strings.Contains(mirror, "{url}") {
		return strings.ReplaceAll(mirror, "{url}", raw)
	}
	return strings.TrimRight(mirror, "/") + "/" + raw
}

// FetchResult is the newest release plus whether the configured accelerator
// actually served the request. Links should only use the accelerator when
// UsedMirror is true; a direct fallback must stay direct.
type FetchResult struct {
	Release
	UsedMirror bool
}

// Latest fetches the newest published GitHub release. When an accelerator is
// configured it is tried first, then direct GitHub is used as a fallback so a
// broken mirror cannot make update checks unusable.
func Latest(ctx context.Context, mirror, userAgent string) (FetchResult, error) {
	mirror, err := NormalizeMirror(mirror)
	if err != nil {
		return FetchResult{}, err
	}
	client := &http.Client{Timeout: requestTimeout}
	return latestWith(ctx, client, LatestAPIURL, mirror, userAgent)
}

func latestWith(ctx context.Context, client *http.Client, apiURL, mirror, userAgent string) (FetchResult, error) {
	if mirror != "" {
		rel, mirrorErr := fetchRelease(ctx, client, ApplyMirror(mirror, apiURL), userAgent)
		if mirrorErr == nil {
			return FetchResult{Release: rel, UsedMirror: true}, nil
		}
		rel, directErr := fetchRelease(ctx, client, apiURL, userAgent)
		if directErr == nil {
			return FetchResult{Release: rel}, nil
		}
		return FetchResult{}, fmt.Errorf("加速地址请求失败：%v；直连 GitHub 失败：%w", mirrorErr, directErr)
	}
	rel, err := fetchRelease(ctx, client, apiURL, userAgent)
	return FetchResult{Release: rel}, err
}

func fetchRelease(ctx context.Context, client *http.Client, endpoint, userAgent string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "Fletra"
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<10))
		return Release{}, fmt.Errorf("GitHub Releases 返回 HTTP %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBytes+1))
	if err != nil {
		return Release{}, err
	}
	if len(body) > maxReleaseBytes {
		return Release{}, fmt.Errorf("GitHub Releases 响应过大")
	}
	var rel Release
	if err := json.Unmarshal(body, &rel); err != nil {
		return Release{}, fmt.Errorf("解析 GitHub Releases 失败：%w", err)
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return Release{}, fmt.Errorf("GitHub Releases 未返回版本号")
	}
	return rel, nil
}

// IsNewer reports whether candidate is a newer version than current. Both may
// carry a leading v; build metadata is ignored and a pre-release sorts before
// the matching final release.
func IsNewer(current, candidate string) bool {
	cmp, ok := CompareVersions(current, candidate)
	return ok && cmp < 0
}

// CompareVersions compares two semantic-ish versions, returning 1 when left
// is newer, -1 when right is newer and 0 when they match. ok is false when
// either side has no numeric version (for example a dev build).
func CompareVersions(left, right string) (int, bool) {
	l := parseVersion(left)
	r := parseVersion(right)
	if len(l.nums) == 0 || len(r.nums) == 0 {
		return 0, false
	}
	limit := len(l.nums)
	if len(r.nums) > limit {
		limit = len(r.nums)
	}
	for i := 0; i < limit; i++ {
		lv, rv := 0, 0
		if i < len(l.nums) {
			lv = l.nums[i]
		}
		if i < len(r.nums) {
			rv = r.nums[i]
		}
		if lv != rv {
			if lv > rv {
				return 1, true
			}
			return -1, true
		}
	}
	if l.pre == r.pre {
		return 0, true
	}
	if l.pre == "" {
		return 1, true
	}
	if r.pre == "" {
		return -1, true
	}
	return comparePre(l.pre, r.pre), true
}

type version struct {
	nums []int
	pre  string
}

func parseVersion(raw string) version {
	v := strings.TrimSpace(raw)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexAny(v, "+"); i >= 0 {
		v = v[:i]
	}
	var out version
	if i := strings.IndexByte(v, '-'); i >= 0 {
		out.pre = v[i+1:]
		v = v[:i]
	}
	hasDigit := false
	for _, r := range v {
		if r >= '0' && r <= '9' {
			hasDigit = true
			break
		}
	}
	if !hasDigit {
		return out
	}
	for _, part := range strings.Split(v, ".") {
		part = strings.TrimSpace(part)
		n := 0
		for _, r := range part {
			if r < '0' || r > '9' {
				break
			}
			n = n*10 + int(r-'0')
		}
		out.nums = append(out.nums, n)
	}
	return out
}

func comparePre(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		ai, aerr := strconv.Atoi(as[i])
		bi, berr := strconv.Atoi(bs[i])
		switch {
		case aerr == nil && berr == nil:
			if ai > bi {
				return 1
			}
			if ai < bi {
				return -1
			}
		case aerr == nil:
			return -1
		case berr == nil:
			return 1
		default:
			return strings.Compare(as[i], bs[i])
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
		return 1
	default:
		return 0
	}
}

// AssetFor picks the release download that matches the current platform. It
// supports both the Fletra archive names and generic goos/goarch asset names.
func (r Release) AssetFor(goos, goarch string) (Asset, bool) {
	target := strings.ToLower(goos + "-" + goarch)
	candidates := make([]Asset, 0, len(r.Assets))
	for _, a := range r.Assets {
		name := strings.ToLower(a.Name)
		if strings.Contains(name, target) || platformAlias(name, goos, goarch) {
			candidates = append(candidates, a)
		}
	}
	if len(candidates) == 0 {
		return Asset{}, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return archiveRank(candidates[i].Name) < archiveRank(candidates[j].Name)
	})
	return candidates[0], true
}

func platformAlias(name, goos, goarch string) bool {
	switch {
	case goos == "darwin" && goarch == "arm64":
		return strings.Contains(name, "macos-arm64") || strings.Contains(name, "darwin-arm64") || strings.Contains(name, "mac-arm64")
	case goos == "darwin" && goarch == "amd64":
		return strings.Contains(name, "macos-amd64") || strings.Contains(name, "macos-x64") || strings.Contains(name, "darwin-amd64")
	case goos == "windows":
		return strings.Contains(name, "windows-"+goarch) || strings.Contains(name, "win-"+goarch)
	case goos == "linux":
		return strings.Contains(name, "linux-"+goarch)
	}
	return false
}

func archiveRank(name string) int {
	name = strings.ToLower(name)
	switch {
	case strings.HasSuffix(name, ".zip"), strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		return 0
	case strings.HasSuffix(name, ".dmg"), strings.HasSuffix(name, ".exe"), strings.HasSuffix(name, ".msi"):
		return 1
	default:
		return 2
	}
}
