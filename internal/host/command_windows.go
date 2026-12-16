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
//
// Windows runs a batch file through cmd.exe, which drops the first and the last
// quote of a command line that starts with one and has more than two. Go does
// not add a pair for it to drop (golang/go#17149), so a batch file named by its
// path could not start with a space in both the path and an argument. One found
// on PATH is named without quotes and starts.
func detachTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if strings.HasSuffix(cmd.Args[0], ".cmd") {
		var line []string
		for _, arg := range cmd.Args {
			line = append(line, syscall.EscapeArg(arg))
		}
		cmd.SysProcAttr.CmdLine = `"` + strings.Join(line, " ") + `"`
	}
	cmd.Cancel = func() error {
		return taskkill(cmd.Process.Pid)
	}
}
