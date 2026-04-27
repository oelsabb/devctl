//go:build windows

package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func checkRunningClean(proc *os.Process) bool {
	cmd := exec.Command("tasklist", "/FI",
		fmt.Sprintf("PID eq %d", proc.Pid), "/NH")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), strconv.Itoa(proc.Pid))
}
