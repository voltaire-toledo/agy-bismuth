//go:build linux

package main

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func checkDangerouslySkipPermissionsOS() bool {
	pid := os.Getppid()
	for i := 0; i < 4 && pid > 1; i++ {
		cmdPath := fmt.Sprintf("/proc/%d/cmdline", pid)
		if data, err := os.ReadFile(cmdPath); err == nil {
			if bytes.Contains(data, []byte("--dangerously-skip-permissions")) {
				return true
			}
		}
		statPath := fmt.Sprintf("/proc/%d/stat", pid)
		data, err := os.ReadFile(statPath)
		if err != nil {
			break
		}
		// /proc/<pid>/stat format: pid (comm) state ppid ...
		str := string(data)
		closeParen := strings.LastIndex(str, ")")
		if closeParen == -1 || closeParen+2 >= len(str) {
			break
		}
		fields := strings.Fields(str[closeParen+2:])
		if len(fields) < 2 {
			break
		}
		nextPid, err := strconv.Atoi(fields[1])
		if err != nil || nextPid <= 1 || nextPid == pid {
			break
		}
		pid = nextPid
	}
	return false
}

func setTerminalTitleOS(title string) {
	if title == "" {
		return
	}
	seq := fmt.Sprintf("\033]0;%s\a", title)

	if f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
		_, _ = f.WriteString(seq)
		_ = f.Close()
		return
	}

	// Fallback: check /proc/<ppid>/fd/1 or /proc/<ppid>/fd/0
	pid := os.Getppid()
	for i := 0; i < 3 && pid > 1; i++ {
		for _, fd := range []int{0, 1, 2} {
			fdPath := fmt.Sprintf("/proc/%d/fd/%d", pid, fd)
			if target, err := os.Readlink(fdPath); err == nil && strings.HasPrefix(target, "/dev/pts/") || strings.HasPrefix(target, "/dev/tty") {
				if f, err := os.OpenFile(target, os.O_WRONLY, 0); err == nil {
					_, _ = f.WriteString(seq)
					_ = f.Close()
					return
				}
			}
		}
		break
	}
}
