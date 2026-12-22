//go:build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	processQueryInformation = 0x0400
	processVMRead           = 0x0010
)

type processBasicInformation struct {
	Reserved1                   uintptr
	PebBaseAddress              uintptr
	Reserved2                   [2]uintptr
	UniqueProcessId             uintptr
	InheritedFromUniqueProcessId uintptr
}

type unicodeString struct {
	Length        uint16
	MaximumLength uint16
	Buffer        uintptr
}

var (
	modkernel32                 = syscall.NewLazyDLL("kernel32.dll")
	modntdll                    = syscall.NewLazyDLL("ntdll.dll")
	procOpenProcess             = modkernel32.NewProc("OpenProcess")
	procReadProcessMemory       = modkernel32.NewProc("ReadProcessMemory")
	procCloseHandle             = modkernel32.NewProc("CloseHandle")
	procNtQueryInformationProc  = modntdll.NewProc("NtQueryInformationProcess")
)

func getWinProcInfo(pid uintptr) (string, uintptr) {
	hProc, _, _ := procOpenProcess.Call(processQueryInformation|processVMRead, 0, pid)
	if hProc == 0 {
		return "", 0
	}
	defer procCloseHandle.Call(hProc)

	var pbi processBasicInformation
	var retLen uint32
	status, _, _ := procNtQueryInformationProc.Call(
		hProc,
		0,
		uintptr(unsafe.Pointer(&pbi)),
		unsafe.Sizeof(pbi),
		uintptr(unsafe.Pointer(&retLen)),
	)
	if status != 0 || pbi.PebBaseAddress == 0 {
		return "", 0
	}
	parentPid := pbi.InheritedFromUniqueProcessId

	var procParamsAddr uintptr
	r1, _, _ := procReadProcessMemory.Call(
		hProc,
		pbi.PebBaseAddress+0x20,
		uintptr(unsafe.Pointer(&procParamsAddr)),
		unsafe.Sizeof(procParamsAddr),
		0,
	)
	if r1 == 0 || procParamsAddr == 0 {
		return "", parentPid
	}

	var cmdStr unicodeString
	r2, _, _ := procReadProcessMemory.Call(
		hProc,
		procParamsAddr+0x70,
		uintptr(unsafe.Pointer(&cmdStr)),
		unsafe.Sizeof(cmdStr),
		0,
	)
	if r2 == 0 || cmdStr.Buffer == 0 || cmdStr.Length == 0 {
		return "", parentPid
	}

	buf := make([]uint16, cmdStr.Length/2)
	r3, _, _ := procReadProcessMemory.Call(
		hProc,
		cmdStr.Buffer,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(cmdStr.Length),
		0,
	)
	if r3 == 0 {
		return "", parentPid
	}
	return syscall.UTF16ToString(buf), parentPid
}

func checkDangerouslySkipPermissionsOS() bool {
	pid := uintptr(os.Getppid())
	for i := 0; i < 4 && pid != 0; i++ {
		cmd, parentPid := getWinProcInfo(pid)
		if strings.Contains(cmd, "--dangerously-skip-permissions") {
			return true
		}
		if parentPid == 0 || parentPid == pid {
			break
		}
		pid = parentPid
	}
	return false
}

func setTerminalTitleOS(title string) {
	if title == "" {
		return
	}
	seq := fmt.Sprintf("\033]0;%s\a", title)
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		_, _ = f.WriteString(seq)
		_ = f.Close()
	}
}
