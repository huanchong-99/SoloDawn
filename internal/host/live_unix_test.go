//go:build unix

package host

import (
	"os"
	"path/filepath"
	"testing"
)

// A CLI names a file by the path it was started with, which may go through a
// symbolic link; the folder of a session is resolved.
func TestLiveFileNamesThroughALink(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder, link := filepath.Join(root, "real", "project"), filepath.Join(root, "link")
	if err := os.MkdirAll(filepath.Join(folder, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), link); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		filepath.Join(link, "project", "docs", "a.md"): "docs/a.md",
		filepath.Join(link, "project", "deleted.md"):   "deleted.md",
		filepath.Join(link, "project"):                 ".",
	} {
		if name, inside := liveFile(folder, file); name != want || !inside {
			t.Errorf("liveFile(%q) = %q, %v", file, name, inside)
		}
	}
}
