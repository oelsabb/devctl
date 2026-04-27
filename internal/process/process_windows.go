//go:build windows

package process

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func prepareCmd(cmd *exec.Cmd) {
	// Windows doesn't support Unix-style process groups.
}

func killProcess(pid int, force bool) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return fmt.Errorf("finding process %d: %w", pid, err)
	}
	return proc.Kill()
}

func checkRunning(proc *os.Process) bool {
	cmd := exec.Command("tasklist", "/FI",
		fmt.Sprintf("PID eq %d", proc.Pid), "/NH")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), strconv.Itoa(proc.Pid))
}
