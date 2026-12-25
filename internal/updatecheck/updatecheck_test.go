package updatecheck

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeAndApplyMirror(t *testing.T) {
	if got, err := NormalizeMirror("  "); err != nil || got != "" {
		t.Fatalf("empty mirror = %q, %v", got, err)
	}
	if _, err := NormalizeMirror("gh-proxy.com"); err == nil {
		t.Fatal("mirror without scheme accepted")
	}
	if got, err := NormalizeMirror("https://gh-proxy.com/"); err != nil || got != "https://gh-proxy.com" {
		t.Fatalf("mirror = %q, %v", got, err)
	}
	raw := LatestAPIURL
	if got := ApplyMirror("https://gh-proxy.com", raw); got != "https://gh-proxy.com/"+raw {
		t.Fatalf("prefixed = %q", got)
	}
	if got := ApplyMirror("https://mirror.test/{url}?raw=1", raw); got != "https://mirror.test/"+raw+"?raw=1" {
		t.Fatalf("template = %q", got)
	}
	if got := ApplyMirror("", raw); got != raw {
		t.Fatalf("direct = %q", got)
	}
}

func TestIsNewer(t *testing.T) {
	cases := []struct {
		current, candidate string
		want               bool
	}{
		{"0.3.78", "v0.3.79", true},
		{"v0.3.78", "0.3.78", false},
		{"0.3.78", "v0.3.78", false},
		{"0.3.9", "0.3.10", true},
		{"0.4.0", "0.3.99", false},
		{"0.3.78", "v0.3.78-beta.1", false},
		{"0.3.78-beta.1", "v0.3.78", true},
		{"dev", "v0.3.79", false},
		{"0.3.78", "not-a-version", false},
	}
	for _, tc := range cases {
		if got := IsNewer(tc.current, tc.candidate); got != tc.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.current, tc.candidate, got, tc.want)
		}
	}
	if cmp, ok := CompareVersions("0.3.79", "0.3.74"); !ok || cmp != 1 {
		t.Fatalf("CompareVersions ahead = %d,%v", cmp, ok)
	}
	if cmp, ok := CompareVersions("0.3.79", "v0.3.79"); !ok || cmp != 0 {
		t.Fatalf("CompareVersions equal = %d,%v", cmp, ok)
	}
	if _, ok := CompareVersions("dev", "0.3.79"); ok {
		t.Fatal("dev compared as a semantic version")
	}
}

func TestLatestFallsBackToDirectWhenMirrorFails(t *testing.T) {
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/mirror/"):
			hits = append(hits, "mirror")
			http.Error(w, "down", http.StatusBadGateway)
		case r.URL.Path == "/releases/latest":
			hits = append(hits, "direct")
			if r.Header.Get("User-Agent") == "" || r.Header.Get("Accept") == "" {
				t.Errorf("missing GitHub headers: %v", r.Header)
			}
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v0.4.0",
				Name:    "Fletra 0.4.0",
				Assets:  []Asset{{Name: "fletra-0.4.0-macos-arm64.zip", BrowserDownloadURL: "https://github.com/wuhen8/fletra/releases/download/v0.4.0/fletra-0.4.0-macos-arm64.zip"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := &http.Client{Timeout: requestTimeout}
	res, err := latestWith(context.Background(), client, srv.URL+"/releases/latest", srv.URL+"/mirror/{url}", "Fletra/test")
	if err != nil {
		t.Fatal(err)
	}
	rel := res.Release
	if rel.Version() != "0.4.0" || len(hits) != 2 || res.UsedMirror {
		t.Fatalf("result = %+v hits=%v", res, hits)
	}
	asset, ok := rel.AssetFor("darwin", "arm64")
	if !ok || !strings.Contains(asset.Name, "macos-arm64") {
		t.Fatalf("asset = %+v ok=%v", asset, ok)
	}
}

func TestReleaseAssetSelection(t *testing.T) {
	rel := Release{Assets: []Asset{
		{Name: "fletra-0.4.0-windows-amd64.exe"},
		{Name: "fletra-0.4.0-macos-arm64.zip"},
		{Name: "fletra-0.4.0-macos-arm64.sha256"},
		{Name: "fletra-0.4.0-linux-amd64.tar.gz"},
	}}
	for _, tc := range []struct {
		goos, goarch, want string
	}{
		{"darwin", "arm64", "fletra-0.4.0-macos-arm64.zip"},
		{"windows", "amd64", "fletra-0.4.0-windows-amd64.exe"},
		{"linux", "amd64", "fletra-0.4.0-linux-amd64.tar.gz"},
	} {
		asset, ok := rel.AssetFor(tc.goos, tc.goarch)
		if !ok || asset.Name != tc.want {
			t.Errorf("AssetFor(%s,%s) = %q ok=%v, want %q", tc.goos, tc.goarch, asset.Name, ok, tc.want)
		}
	}
	if _, ok := rel.AssetFor("darwin", "amd64"); ok {
		t.Fatal("unexpected macOS amd64 asset")
	}
}

func TestLatestUsesMirrorWithoutTouchingDirect(t *testing.T) {
	var directHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/mirror/") {
			directHits++
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(Release{TagName: "v0.5.0"})
	}))
	defer srv.Close()
	client := &http.Client{Timeout: requestTimeout}
	res, err := latestWith(context.Background(), client, srv.URL+"/releases/latest", srv.URL+"/mirror/{url}", "Fletra/test")
	if err != nil {
		t.Fatal(err)
	}
	if !res.UsedMirror || res.Version() != "0.5.0" || directHits != 0 {
		t.Fatalf("result = %+v directHits=%d", res, directHits)
	}
}
