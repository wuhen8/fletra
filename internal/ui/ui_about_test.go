package ui

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/updatecheck"
)

func TestAboutShowsVersionAndNewRelease(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.updateVersion = "0.3.78"
	d.settings.GitHubMirror = "https://mirror.test/"
	if !d.saveSettings(true) {
		t.Fatalf("save mirror: %s", d.settingsErr)
	}
	d.settingsTab = "about"

	assetName := "fletra-0.3.79-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	assetURL := "https://github.com/wuhen8/fletra/releases/download/v0.3.79/" + assetName
	pageURL := "https://github.com/wuhen8/fletra/releases/tag/v0.3.79"
	var gotMirror, gotUA string
	d.updateFetcher = func(_ context.Context, mirror, userAgent string) (updatecheck.FetchResult, error) {
		gotMirror, gotUA = mirror, userAgent
		return updatecheck.FetchResult{UsedMirror: true, Release: updatecheck.Release{
			TagName: "v0.3.79",
			Name:    "Fletra 0.3.79",
			HTMLURL: pageURL,
			Body:    "新增关于界面",
			Assets:  []updatecheck.Asset{{Name: assetName, BrowserDownloadURL: assetURL}},
		}}, nil
	}
	var opened []string
	d.openExternal = func(u string) { opened = append(opened, u) }

	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	for _, want := range []string{"关于", "关于 Fletra", "软件版本", "v0.3.78", "检查更新", "GitHub 加速地址", "加速地址", "更新源为 GitHub 发布的 Releases"} {
		if !tt.HasText(want) {
			t.Fatalf("about page missing %q: %v", want, tt.Texts())
		}
	}
	if err := clickT(d, tt, "检查更新"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
		return d.updateState.checked
	})
	frameT(d, tt)
	if gotMirror != "https://mirror.test" || gotUA != "Fletra/0.3.78" {
		t.Fatalf("fetch used mirror=%q ua=%q", gotMirror, gotUA)
	}
	for _, want := range []string{"发现新版本", "v0.3.79", "Fletra 0.3.79", "更新说明", "新增关于界面", "下载当前平台安装包", "打开发布页面"} {
		if !tt.HasText(want) {
			t.Fatalf("update result missing %q: %v", want, tt.Texts())
		}
	}
	if err := clickT(d, tt, "下载当前平台安装包"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "https://mirror.test/"+assetURL {
		t.Fatalf("download opened %v", opened)
	}
	if err := clickT(d, tt, "打开发布页面"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 2 || opened[1] != "https://mirror.test/"+pageURL {
		t.Fatalf("release page opened %v", opened)
	}
}

func TestAboutReportsLatestAndFailedCheck(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.updateVersion = "v0.3.78"
	d.settingsTab = "about"
	d.updateFetcher = func(context.Context, string, string) (updatecheck.FetchResult, error) {
		return updatecheck.FetchResult{Release: updatecheck.Release{TagName: "v0.3.78", HTMLURL: "https://github.com/wuhen8/fletra/releases/tag/v0.3.78"}}, nil
	}
	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	if err := clickT(d, tt, "检查更新"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
		return d.updateState.checked
	})
	frameT(d, tt)
	for _, want := range []string{"当前已是最新版本", "最新版本：v0.3.78", "打开发布页面"} {
		if !tt.HasText(want) {
			t.Fatalf("latest result missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("发现新版本") {
		t.Fatal("same version reported as an update")
	}

	// A failed request is shown in place instead of leaving the page blank.
	d.updateFetcher = func(context.Context, string, string) (updatecheck.FetchResult, error) {
		return updatecheck.FetchResult{}, errors.New("network down")
	}
	clickT(d, tt, "检查更新")
	waitFor(t, func() bool {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
		return d.updateState.checked && d.updateState.err != "" && !d.updateState.checking
	})
	frameT(d, tt)
	if !tt.HasText("检查更新失败：network down") {
		t.Fatalf("failed check not shown: %v", tt.Texts())
	}
}

func TestAboutAcceleratorValidatedAndSaved(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.settings.GitHubMirror = "gh-proxy.com"
	if d.saveSettings(true) {
		t.Fatal("invalid accelerator URL was saved")
	}
	if !strings.Contains(d.settingsErr, "http://") {
		t.Fatalf("validation error = %q", d.settingsErr)
	}

	d.settingsErr = ""
	d.settings.GitHubMirror = " https://gh-proxy.com/ "
	if !d.saveSettings(true) {
		t.Fatalf("valid accelerator was rejected: %s", d.settingsErr)
	}
	if got := d.app.Store.Settings().GitHubMirror; got != "https://gh-proxy.com" {
		t.Fatalf("saved mirror = %q", got)
	}

	// Inline validation on the About page blocks a request with a bad draft.
	calls := 0
	d.updateFetcher = func(context.Context, string, string) (updatecheck.FetchResult, error) {
		calls++
		return updatecheck.FetchResult{}, nil
	}
	d.settings.GitHubMirror = "not-a-url"
	d.checkForUpdates()
	if calls != 0 || d.updateState.err == "" {
		t.Fatalf("bad mirror calls=%d state=%+v", calls, d.updateState)
	}
}

func TestAboutAheadAndDirectFallback(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.updateVersion = "0.3.79"
	d.settings.GitHubMirror = "https://broken-mirror.test/"
	if !d.saveSettings(true) {
		t.Fatalf("save mirror: %s", d.settingsErr)
	}
	pageURL := "https://github.com/wuhen8/fletra/releases/tag/v0.3.74"
	d.updateFetcher = func(context.Context, string, string) (updatecheck.FetchResult, error) {
		return updatecheck.FetchResult{UsedMirror: false, Release: updatecheck.Release{TagName: "v0.3.74", HTMLURL: pageURL}}, nil
	}
	var opened []string
	d.openExternal = func(u string) { opened = append(opened, u) }
	d.settingsTab = "about"
	d.openSettings()
	tt := ui.NewTester(d.rootView, 1358, 900)
	frameT(d, tt)
	if err := clickT(d, tt, "检查更新"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		d.uiMu.Lock()
		defer d.uiMu.Unlock()
		return d.updateState.checked
	})
	frameT(d, tt)
	for _, want := range []string{"当前版本高于 GitHub 最新发布", "最新版本：v0.3.74", "GitHub 加速地址不可用，已回退为直连"} {
		if !tt.HasText(want) {
			t.Fatalf("ahead/fallback result missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText("发现新版本") {
		t.Fatal("older release reported as an update")
	}
	if err := clickT(d, tt, "打开发布页面"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != pageURL {
		t.Fatalf("fallback release page opened %v, want direct %q", opened, pageURL)
	}
}
