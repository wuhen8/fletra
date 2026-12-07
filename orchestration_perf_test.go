package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"testing"
	"time"
)

// TestFlowPerf1000 is an opt-in load test. It uses one local SSH fixture and
// registers many independent host records against it, so the orchestration
// scheduler, connection setup, SFTP, exec and result packaging all run for
// every host. Run with:
//
//	FLETRA_PERF=1 go test -run TestFlowPerf1000 -v -timeout 15m
func TestFlowPerf1000(t *testing.T) {
	if os.Getenv("FLETRA_PERF") == "" {
		t.Skip("set FLETRA_PERF=1 to run the 1000-host load test")
	}
	hostCount := envInt("FLETRA_PERF_HOSTS", 1000)
	concurrencies := []int{8, 16, 32, 64, 128}
	rttMs := envInt("FLETRA_PERF_RTT_MS", 0)
	if v := os.Getenv("FLETRA_PERF_CONCURRENCY"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			concurrencies = []int{n}
		}
	}
	var srv *testSSH
	if os.Getenv("FLETRA_PERF_REAL_EXEC") != "" {
		srv = startTestSSHQuiet(t, "pw", true)
	} else {
		srv = startTestSSHFast(t, "pw")
	}
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestDefaultCredential(t, d.app, testDefaultCredentialInput{Username: "perf", Password: "pw", PasswordChanged: true})
	if os.Getenv("FLETRA_PERF_LOG") != "" {
		st := d.app.store.Settings()
		st.LogEnabled = true
		st.LogDir = t.TempDir()
		if err := d.app.store.SetSettings(st); err != nil {
			t.Fatal(err)
		}
	}

	port := srv.port()
	if rttMs > 0 {
		proxy := startLatencyProxy(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Duration(rttMs)*time.Millisecond)
		port = proxy.port()
	}
	setupStart := time.Now()
	ids := make([]string, 0, hostCount)
	for i := 0; i < hostCount; i++ {
		h := saveHost(t, d.app, HostInput{
			Name:     fmt.Sprintf("perf-%04d", i),
			Address:  "127.0.0.1",
			Port:     port,
			Username: "perf",
			AuthMode: AuthAuto,
		})
		ids = append(ids, h.ID)
	}
	d.reloadHosts()
	mode := "client-fast"
	if os.Getenv("FLETRA_PERF_REAL_EXEC") != "" {
		mode = "real-shell"
	}
	t.Logf("setup hosts=%d elapsed=%s mode=%s rtt=%dms", hostCount, time.Since(setupStart).Round(time.Millisecond), mode, rttMs)

	var results []perfResult
	for _, conc := range concurrencies {
		d.newFlow()
		d.flowArtifactText = ""
		d.flowDraft.Name = fmt.Sprintf("perf-%d", conc)
		d.flowDraft.RemoteDir = filepath.Join(t.TempDir(), fmt.Sprintf("remote-%d", conc))
		d.flowDraft.Script = "echo perf-ok\n"
		d.flowDraft.ArtifactPaths = nil
		if !d.saveFlowDraft(true) {
			t.Fatalf("save perf flow: %s", d.settingsErr)
		}
		d.newTaskForFlow(d.flowDraft.ID)
		d.taskDraft.Name = fmt.Sprintf("perf-task-%d", conc)
		d.taskDraft.HostIDs = append([]string(nil), ids...)
		d.taskDraft.Concurrency = conc
		if !d.saveTaskDraft(true) {
			t.Fatalf("save perf task: %s", d.settingsErr)
		}

		var peakFD int
		fdStop := make(chan struct{})
		fdDone := make(chan struct{})
		go func() {
			defer close(fdDone)
			tick := time.NewTicker(20 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-fdStop:
					return
				case <-tick.C:
					if ents, err := os.ReadDir("/proc/self/fd"); err == nil && len(ents) > peakFD {
						peakFD = len(ents)
					}
				}
			}
		}()
		start := time.Now()
		d.startTaskRun()
		deadline := time.Now().Add(10 * time.Minute)
		var hostsDone time.Duration
		for d.taskRunning && time.Now().Before(deadline) {
			if hostsDone == 0 && d.taskDone >= d.taskTotal {
				hostsDone = time.Since(start)
			}
			time.Sleep(10 * time.Millisecond)
		}
		elapsed := time.Since(start)
		close(fdStop)
		<-fdDone
		if d.taskRunning {
			t.Fatalf("flow with concurrency %d did not finish", conc)
		}
		var done, failed int
		for _, id := range d.taskOrder {
			st := d.taskHosts[id]
			if st == nil {
				failed++
				continue
			}
			if st.Status == "done" && st.ExitCode == 0 {
				done++
			} else {
				failed++
			}
		}
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		var durs []int64
		for _, id := range d.taskOrder {
			if st := d.taskHosts[id]; st != nil && st.DurationMs > 0 {
				durs = append(durs, st.DurationMs)
			}
		}
		sort.Slice(durs, func(i, j int) bool { return durs[i] < durs[j] })
		result := perfResult{Concurrency: conc, Elapsed: elapsed, Done: done, Failed: failed, PeakFD: peakFD, HeapMB: float64(m.HeapAlloc) / (1 << 20)}
		if len(durs) > 0 {
			result.P50 = time.Duration(durs[len(durs)*50/100]) * time.Millisecond
			result.P95 = time.Duration(durs[min(len(durs)-1, len(durs)*95/100)]) * time.Millisecond
			result.Max = time.Duration(durs[len(durs)-1]) * time.Millisecond
		}
		if d.taskResult != "" {
			if info, err := os.Stat(d.taskResult); err == nil {
				result.ZipMB = float64(info.Size()) / (1 << 20)
			}
		}
		results = append(results, result)
		t.Logf("run concurrency=%d elapsed=%s hostsDone=%s pack=%s done=%d failed=%d host p50=%s p95=%s max=%s peakFD=%d zip=%.2fMB heap=%.1fMB",
			conc, elapsed.Round(time.Millisecond), hostsDone.Round(time.Millisecond),
			(elapsed - hostsDone).Round(time.Millisecond), done, failed, result.P50.Round(time.Millisecond),
			result.P95.Round(time.Millisecond), result.Max.Round(time.Millisecond), result.PeakFD,
			result.ZipMB, result.HeapMB)
	}

	sort.Slice(results, func(i, j int) bool { return results[i].Elapsed < results[j].Elapsed })
	t.Logf("fastest concurrency=%d elapsed=%s", results[0].Concurrency, results[0].Elapsed.Round(time.Millisecond))
	// Keep the benchmark from silently turning into a zero-host smoke test.
	if results[0].Done == 0 {
		t.Fatalf("no host completed: %+v", results[0])
	}
}

type perfResult struct {
	Concurrency int
	Elapsed     time.Duration
	Done        int
	Failed      int
	P50         time.Duration
	P95         time.Duration
	Max         time.Duration
	PeakFD      int
	ZipMB       float64
	HeapMB      float64
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}
