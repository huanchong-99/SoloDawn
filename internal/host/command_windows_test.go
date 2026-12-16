package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// DSH's dsh.cmd lies in "DeepSeek Harness", and the folder of its patch file has
// a space where the user's name has one.
func TestBatchFileStartsWithSpacesInItsPathAndArguments(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a folder", "args.cmd")
	codexNoErr(t, os.Mkdir(filepath.Dir(file), 0o700))
	codexNoErr(t, os.WriteFile(file, []byte("@echo %~1^|%~2\r\n"), 0o600))
	cmd := exec.CommandContext(t.Context(), file, "--patch", `C:\a b\patch.yml`)
	detachTerminal(cmd)
	out, err := cmd.CombinedOutput()
	codexNoErr(t, err)
	codexEqual(t, string(out), "--patch|C:\\a b\\patch.yml\r\n")
}
