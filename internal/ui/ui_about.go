package ui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/updatecheck"
)

type updateFetcherFunc func(ctx context.Context, mirror, userAgent string) (updatecheck.FetchResult, error)

// updateState is the About page's last GitHub Releases check.
type updateState struct {
	checking      bool
	checked       bool
	err           string
	mirror        string
	checkedMirror string
	fellBack      bool
	release       updatecheck.Release
	hasUpdate     bool
	ahead         bool
	checkedAt     time.Time
}

func (d *desk) currentVersion() string {
	v := strings.TrimSpace(d.updateVersion)
	if v == "" && mygo.App != nil {
		v = strings.TrimSpace(mygo.App.Version())
	}
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return "dev"
	}
	return v
}

func (d *desk) checkForUpdates() {
	if d.updateState.checking {
		return
	}
	mirror, err := updatecheck.NormalizeMirror(d.settings.GitHubMirror)
	if err != nil {
		d.updateState = updateState{
			checked:   true,
			err:       L("GitHub 加速地址需以 http:// 或 https:// 开头"),
			checkedAt: time.Now(),
		}
		d.bumpSettingsContent()
		return
	}
	version := d.currentVersion()
	d.updateSeq++
	seq := d.updateSeq
	d.updateState = updateState{checking: true, mirror: mirror, checkedMirror: mirror}
	d.bumpSettingsContent()

	fetcher := d.updateFetcher
	if fetcher == nil {
		fetcher = func(ctx context.Context, mirror, userAgent string) (updatecheck.FetchResult, error) {
			return updatecheck.Latest(ctx, mirror, userAgent)
		}
	}
	userAgent := "Fletra/" + version
	go func() {
		defer d.recoverBackground("ui_about.update")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, fetchErr := fetcher(ctx, mirror, userAgent)
		d.updateSettingsPage(func() {
			if d.updateSeq != seq {
				return
			}
			st := updateState{checked: true, checkedMirror: mirror, checkedAt: time.Now()}
			if fetchErr != nil {
				st.err = fetchErr.Error()
			} else {
				st.release = res.Release
				st.hasUpdate = updatecheck.IsNewer(version, res.TagName)
				st.ahead = updatecheck.IsNewer(res.TagName, version)
				if mirror != "" && res.UsedMirror {
					st.mirror = mirror
				} else if mirror != "" {
					st.fellBack = true
				}
			}
			d.updateState = st
		})
	}()
}

func (d *desk) openAboutURL(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || !ui.SafeToOpen(raw) {
		d.toastErr(L("不打开不安全的链接：") + raw)
		return
	}
	if d.openExternal != nil {
		d.openExternal(raw)
		return
	}
	if c := ui.Current(); c != nil {
		c.OpenURL(raw)
	}
}

func releasePageURL(rel updatecheck.Release) string {
	if u := strings.TrimSpace(rel.HTMLURL); u != "" {
		return u
	}
	if tag := strings.TrimSpace(rel.TagName); tag != "" {
		return "https://github.com/" + updatecheck.Repo + "/releases/tag/" + tag
	}
	return updatecheck.ReleasesPageURL
}

func (d *desk) settingsAboutPanel() {
	card(func() {
		settingsCardHeader(iconInfo, L("关于 Fletra"), L("本地终端优先的 SSH 工作台"), nil)
		divider()
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("软件版本")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				ui.Text("v"+d.currentVersion()).Style(s.FontSize(20), s.FontWeight(s.Bold)).Selectable()
			})
			ui.Badge(runtime.GOOS+" · "+runtime.GOARCH).Style(s.Background(s.Palette.Accent.Alpha(0.10)), s.TextColor(s.Palette.Accent))
		})
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			btn := primaryIconButton(iconRefresh, L("检查更新")).OnClick(func() { d.checkForUpdates() })
			btn.Disabled(d.updateState.checking)
			if !d.updateState.checkedAt.IsZero() && !d.updateState.checking {
				ui.Text(fmt.Sprintf(L("最后检查：%s"), d.updateState.checkedAt.Format("2006-01-02 15:04"))).
					Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
		})
		st := d.updateState
		switch {
		case st.checking:
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Spinner().Style(s.Width(13), s.Height(13)).Label(L("正在检查更新…"))
				ui.Text(L("正在检查更新…")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		case st.err != "":
			ui.Text(fmt.Sprintf(L("检查更新失败：%s"), st.err)).
				Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Selectable()
		case st.checked:
			d.aboutUpdateResult(st)
		default:
			ui.Text(L("更新源为 GitHub 发布的 Releases")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
	})

	card(func() {
		settingsCardHeader(iconGlobe, L("GitHub 加速地址"), L("用于检查更新、打开发布页和下载安装包；留空则直连 GitHub"), nil)
		ui.Field(L("加速地址"), func() {
			d.textField(&d.settings.GitHubMirror).Placeholder("https://gh-proxy.com/").
				Style(s.Height(34)).Label(L("加速地址"))
		}).Description(L("支持 http(s) 前缀或包含 {url} 的模板。设置会随配置保存；加速地址不可用时会自动回退直连 GitHub。"))
	})
}

func (d *desk) aboutUpdateResult(st updateState) {
	rel := st.release
	mirror := st.mirror
	pageURL := updatecheck.ApplyMirror(mirror, releasePageURL(rel))
	if st.fellBack {
		ui.Text(L("GitHub 加速地址不可用，已回退为直连")).Style(s.FontSize(10), s.TextColor(s.Palette.Warning))
	}
	if !st.hasUpdate {
		title := L("当前已是最新版本")
		if st.ahead {
			title = L("当前版本高于 GitHub 最新发布")
		}
		ui.Column().Style(s.Gap(6), s.Padding(12), s.Radius(10), s.Background(s.Palette.Success.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.Success.Alpha(0.25))).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(iconCheck).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Success))
				ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Success), s.Grow(1))
			})
			ui.Text(fmt.Sprintf(L("最新版本：%s"), rel.TagName)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Selectable()
			if !rel.PublishedAt.IsZero() {
				ui.Text(fmt.Sprintf(L("发布日期：%s"), rel.PublishedAt.Format("2006-01-02"))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button(L("打开发布页面")).OnClick(func() { d.openAboutURL(pageURL) })
			})
		})
		return
	}

	ui.Column().Style(s.Gap(10), s.Padding(14), s.Radius(12), s.Background(s.Palette.Accent.Alpha(0.07)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.25))).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Badge(L("发现新版本")).Style(s.Background(s.Palette.Accent.Alpha(0.14)), s.TextColor(s.Palette.Accent))
			ui.Text(rel.TagName).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1)).Selectable()
		})
		if name := strings.TrimSpace(rel.Name); name != "" && name != rel.TagName {
			ui.Text(name).Style(s.FontSize(12), s.TextColor(s.Palette.Text)).Selectable()
		}
		if !rel.PublishedAt.IsZero() {
			ui.Text(fmt.Sprintf(L("发布日期：%s"), rel.PublishedAt.Format("2006-01-02"))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		if notes := strings.TrimSpace(rel.Body); notes != "" {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(L("更新说明")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
				ui.Text(notes).Style(s.FontSize(11), s.TextColor(s.Palette.Text), s.LineHeight(1.45), s.MaxLines(12)).Selectable()
			})
		}
		if asset, ok := rel.AssetFor(runtime.GOOS, runtime.GOARCH); ok {
			ui.Text(asset.Name).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted)).Selectable()
			primaryIconButton(iconDownload, L("下载当前平台安装包")).OnClick(func() {
				d.openAboutURL(updatecheck.ApplyMirror(mirror, asset.BrowserDownloadURL))
			})
		} else {
			ui.Text(L("未找到当前平台的安装包，可打开发布页面手动选择")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(L("打开发布页面")).OnClick(func() { d.openAboutURL(pageURL) })
		})
	})
}
