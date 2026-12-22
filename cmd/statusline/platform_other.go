//go:build !darwin && !linux && !windows

package main

func checkDangerouslySkipPermissionsOS() bool {
	return false
}

func setTerminalTitleOS(title string) {}
