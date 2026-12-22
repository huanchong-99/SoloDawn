//go:build unix

package host

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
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

// The search goes on past a folder it may not read, and follows no link: what
// a link leads to is not in the folder, or is found where it is.
func TestListDocsPassesByClosedFoldersAndLinks(t *testing.T) {
	folder := t.TempDir()
	closed := filepath.Join(folder, "closed")
	if err := errors.Join(
		os.Mkdir(closed, 0),
		os.WriteFile(filepath.Join(folder, "open.md"), nil, 0o600),
		os.Symlink("open.md", filepath.Join(folder, "link.md")),
	); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(closed, 0o700) })
	assertEqual(t, slices.Sorted(maps.Keys(listDocs(folder, nil))), []string{"open.md"})
}
