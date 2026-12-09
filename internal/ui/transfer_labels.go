package ui

import (
	"fmt"
	"time"
)

// transferSpeedLabel is shared by the queue row and tests.
func transferSpeedLabel(bytesPerSecond int64) string {
	if bytesPerSecond <= 0 {
		return ""
	}
	return humanBytes(bytesPerSecond) + "/s"
}

func transferETALabel(remaining int64, bytesPerSecond int64) string {
	if bytesPerSecond <= 0 || remaining <= 0 {
		return ""
	}
	sec := float64(remaining) / float64(bytesPerSecond)
	if sec < 1 {
		return L("即将完成")
	}
	if sec < 60 {
		return fmt.Sprintf(L("约 %d 秒"), int(sec+0.5))
	}
	if sec < 3600 {
		return fmt.Sprintf(L("约 %d 分钟"), int(sec/60+0.5))
	}
	return fmt.Sprintf(L("约 %.1f 小时"), sec/3600)
}

func humanBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	for _, unit := range units {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.1f %s", v, unit)
		}
	}
	return fmt.Sprintf("%.1f PB", v/1024)
}

// transferDurationText keeps the start/finish line compact.
func transferDurationText(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}
