//go:build windows

package localshell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// localShellAfterStart puts the ConPTY shell into a Job Object. KILL_ON_JOB_CLOSE
// means closing the application also tears down PowerShell/cmd and every command
// they spawned, matching the Unix process-group semantics.
func localShellAfterStart(s *LocalShell) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(job)
		return err
	}
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(s.pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return err
	}
	defer windows.CloseHandle(process)
	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		_ = windows.CloseHandle(job)
		return err
	}
	s.job.Store(uintptr(job))
	s.jobReady.Store(true)
	return nil
}

func localShellForegroundBusy(s *LocalShell) bool {
	if s.pid <= 0 {
		return false
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if int(entry.ParentProcessID) != s.pid {
			continue
		}
		name := strings.TrimSuffix(strings.ToLower(syscall.UTF16ToString(entry.ExeFile[:])), ".exe")
		switch name {
		case "conhost", "openconsole":
			// These belong to the console plumbing, not to a user command.
			continue
		}
		return true
	}
	return false
}

// terminateWindowsJob terminates the whole tree through the Job Object. It
// reports whether the tree was already handled: either TerminateJobObject
// succeeded, or the handle was already closed after the process exited.
func terminateWindowsJob(s *LocalShell) bool {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	job := s.job.Load()
	if job == 0 {
		return s.jobReady.Load()
	}
	return windows.TerminateJobObject(windows.Handle(job), 1) == nil
}

func localShellTerminate(s *LocalShell) {
	if s.jobReady.Load() && terminateWindowsJob(s) {
		return
	}
	// Fallback when Job Object creation or assignment failed. /T finds the
	// shell's children while the shell is still alive.
	localShellTaskkill(s)
}

func localShellForceKill(s *LocalShell) {
	if s.jobReady.Load() && terminateWindowsJob(s) {
		return
	}
	localShellTaskkill(s)
}

func localShellTaskkill(s *LocalShell) {
	if s.pid <= 0 {
		return
	}
	taskkill := "taskkill.exe"
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		root = `C:\Windows`
	}
	p := filepath.Join(root, "System32", "taskkill.exe")
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		taskkill = p
	}
	cmd := exec.Command(taskkill, "/PID", strconv.Itoa(s.pid), "/T", "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil && s.cmd != nil && s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
}

func localShellReap(s *LocalShell) {
	s.jobMu.Lock()
	job := s.job.Swap(0)
	s.jobMu.Unlock()
	if job != 0 {
		// KILL_ON_JOB_CLOSE takes down any child still alive after the shell
		// itself exited.
		_ = windows.CloseHandle(windows.Handle(job))
	}
}
