package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// stopForSetupCommand is -stop-for-setup <folder>: the installer's
// (app/windows/packaging/nushi.iss) before it replaces or removes the
// install in folder, whose running programs Windows won't let it touch.
// It stops every nushid.exe that runs from there, as the app does (ADR
// 0134), by the daemon's stop event, so its chats and terminals close as on
// Restart daemon, and waits for them to go: the daemon's bridges and
// agents end with it. Nothing is stopped while that folder's nushi.exe is
// open, since the app would start its daemon again: quitting it is the
// user's to do. Its exit code says which: setupStopped, setupStillRunning,
// setupAppOpen, or 2 for a wrong argument.
func stopForSetupCommand(args []string) int {
	if len(args) != 1 || !filepath.IsAbs(args[0]) {
		fmt.Fprintln(os.Stderr, "usage: nushid -stop-for-setup <the install's folder>")
		return 2
	}
	return stopForSetup(args[0], setupWait)
}

// The exit codes of -stop-for-setup that the installer reads.
const (
	setupStopped      = 0 // no nushid runs from the folder (any that did stopped)
	setupStillRunning = 1 // one still runs after setupWait, or the list of processes failed
	setupAppOpen      = 3 // the folder's nushi.exe is open, so nothing was stopped
)

// setupWait is how long -stop-for-setup waits for the daemons to go: a
// daemon's chats close first, each agent given its own time to end.
const setupWait = 30 * time.Second

// stopForSetup stops the nushid processes running from folder and waits
// up to wait for them to exit, saying on stderr what it couldn't stop. It
// looks again once they've gone, for one a daemon started meanwhile (the
// daemon starts again with its console hidden, console_windows.go).
func stopForSetup(folder string, wait time.Duration) int {
	deadline := time.Now().Add(wait)
	for {
		ps, err := runningFrom(folder)
		if err != nil {
			fmt.Fprintln(os.Stderr, "nushid: the processes couldn't be listed:", err)
			return setupStillRunning
		}
		if ps.app {
			closeAll(ps.daemons)
			fmt.Fprintln(os.Stderr, "nushid: Nushi is open from", folder+": quit it first")
			return setupAppOpen
		}
		if len(ps.daemons) == 0 {
			return setupStopped
		}
		for _, d := range ps.daemons {
			setStopEvent(d.pid)
		}
		left := time.Until(deadline)
		gone := true
		for _, d := range ps.daemons {
			ms := uint32(max(left, 0) / time.Millisecond) //nolint:gosec // setupWait at most
			if s, err := windows.WaitForSingleObject(d.handle, ms); err != nil || s != windows.WAIT_OBJECT_0 {
				gone = false
				fmt.Fprintf(os.Stderr, "nushid: nushid.exe (pid %d) is still running\n", d.pid)
			}
			left = time.Until(deadline)
		}
		closeAll(ps.daemons)
		if !gone {
			return setupStillRunning
		}
	}
}

// running is what runs from the install's folder: its nushid.exe
// processes, each with a handle to wait on, and whether its nushi.exe does.
type running struct {
	daemons []process
	app     bool
}

// process is one of the folder's nushid.exe processes, by its pid and a
// handle the caller closes.
type process struct {
	pid    uint32
	handle windows.Handle
}

// runningFrom lists the processes of this user's whose program is folder's
// nushid.exe or nushi.exe, this one aside. A process this user can't open
// isn't one of theirs and is passed over.
func runningFrom(folder string) (running, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return running{}, fmt.Errorf("snapshot: %w", err)
	}
	defer windows.CloseHandle(snap) //nolint:errcheck // a snapshot only read
	daemon := filepath.Join(folder, "nushid.exe")
	app := filepath.Join(folder, "nushi.exe")
	var r running
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		isDaemon, isApp := strings.EqualFold(name, "nushid.exe"), strings.EqualFold(name, "nushi.exe")
		if (!isDaemon && !isApp) || entry.ProcessID == uint32(os.Getpid()) { //nolint:gosec // a Windows pid is a DWORD
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, entry.ProcessID)
		if err != nil {
			continue // gone, or not this user's
		}
		path, err := imagePath(h)
		switch {
		case err == nil && isDaemon && strings.EqualFold(path, daemon):
			r.daemons = append(r.daemons, process{pid: entry.ProcessID, handle: h})
			continue
		case err == nil && isApp && strings.EqualFold(path, app):
			r.app = true
		}
		_ = windows.CloseHandle(h)
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		closeAll(r.daemons)
		return running{}, fmt.Errorf("processes: %w", err)
	}
	return r, nil
}

// imagePath is the full path of the program h's process runs.
func imagePath(h windows.Handle) (string, error) {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf)) //nolint:gosec // MAX_LONG_PATH fits
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "", err
	}
	return filepath.Clean(windows.UTF16ToString(buf[:n])), nil
}

// setStopEvent sets the stop event of the daemon whose process is pid, if
// it has one (a bridge or an agent run by nushid has none, and ends with
// its daemon).
func setStopEvent(pid uint32) {
	name, err := windows.UTF16PtrFromString(stopEventName(int(pid)))
	if err != nil {
		return
	}
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if err != nil {
		return
	}
	_ = windows.SetEvent(event)
	_ = windows.CloseHandle(event)
}

// closeAll closes the processes' handles.
func closeAll(ps []process) {
	for _, p := range ps {
		_ = windows.CloseHandle(p.handle)
	}
}
