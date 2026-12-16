//go:build windows

package host

import (
	"os/exec"
	"strings"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW of the process creation flags.
const createNoWindow = 0x08000000

// detachTerminal starts cmd without a console window, so nothing can prompt
// on one. A stop kills the whole process tree.
func detachTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if strings.HasSuffix(cmd.Args[0], ".cmd") {
		cmd.SysProcAttr.CmdLine = batchCommandLine(cmd.Args)
	}
	cmd.Cancel = func() error {
		return taskkill(cmd.Process.Pid)
	}
}

// batchCommandLine quotes args for a batch file, which Windows runs through
// cmd.exe. That drops the first and the last quote of a command line that starts
// with one and has more than two, and Go does not add a pair for it to drop
// (golang/go#17149): a batch file named by its path could not start with a space
// in both the path and an argument. One found on PATH is named without quotes
// and starts either way.
func batchCommandLine(args []string) string {
	line := make([]string, len(args))
	for i, arg := range args {
		line[i] = syscall.EscapeArg(arg)
	}
	return `"` + strings.Join(line, " ") + `"`
}
