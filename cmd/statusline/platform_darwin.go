//go:build darwin

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

func checkDangerouslySkipPermissionsOS() bool {
	ppid := os.Getppid()

	// Fast sysctl KERN_PROCARGS2 check
	mib := [3]int32{1, 49, int32(ppid)} // CTL_KERN = 1, KERN_PROCARGS2 = 49
	buf := make([]byte, 8192)
	size := uintptr(len(buf))
	_, _, errno := syscall.Syscall6(
		syscall.SYS___SYSCTL,
		uintptr(unsafe.Pointer(&mib[0])),
		3,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
		0,
	)
	if errno == 0 && size > 0 && size <= uintptr(len(buf)) {
		if bytes.Contains(buf[:size], []byte("--dangerously-skip-permissions")) {
			return true
		}
	}

	// Fallback to ps
	out, err := exec.Command("ps", "-p", fmt.Sprintf("%d", ppid), "-o", "command=").Output()
	if err == nil && bytes.Contains(out, []byte("--dangerously-skip-permissions")) {
		return true
	}
	return false
}

func setTerminalTitleOS(title string) {
	if title == "" {
		return
	}
	seq := fmt.Sprintf("\033]0;%s\a", title)

	// 1. Try /dev/tty first (controlling terminal of current process group)
	if f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
		_, _ = f.WriteString(seq)
		_ = f.Close()
		return
	}

	// 2. If Antigravity detached the child from /dev/tty, inspect parent/grandparent tty via ps
	pid := os.Getppid()
	for i := 0; i < 3 && pid > 1; i++ {
		out, err := exec.Command("ps", "-p", fmt.Sprintf("%d", pid), "-o", "tty=,ppid=").Output()
		if err != nil {
			break
		}
		fields := strings.Fields(string(out))
		if len(fields) >= 1 {
			ttyName := fields[0]
			if ttyName != "" && ttyName != "??" && ttyName != "?" {
				devPath := "/dev/" + strings.TrimPrefix(ttyName, "/dev/")
				if f, err := os.OpenFile(devPath, os.O_WRONLY, 0); err == nil {
					_, _ = f.WriteString(seq)
					_ = f.Close()
					return
				}
			}
		}
		if len(fields) >= 2 {
			var nextPid int
			if _, err := fmt.Sscanf(fields[1], "%d", &nextPid); err == nil && nextPid != pid {
				pid = nextPid
				continue
			}
		}
		break
	}
}
