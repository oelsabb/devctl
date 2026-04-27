//go:build !windows

package cmd

import (
	"os"
	"syscall"
)

func checkRunningClean(proc *os.Process) bool {
	return proc.Signal(syscall.Signal(0)) == nil
}
