//go:build !windows

package node

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPrivateDirRefusesAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := privateDir(file); errText(err) != file+" is not a directory" {
		t.Fatalf("privateDir on a file = %v", err)
	}
}

func TestPrivateDirFixesTheMode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := privateDir(dir); err != nil {
		t.Fatal(err)
	}
	checkMode(t, dir, 0o700)
}

func TestPrivateDirRefusesAnotherUsersFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	saved := currentUID
	t.Cleanup(func() { currentUID = saved })
	currentUID = func() int { return os.Getuid() + 1 }
	if err := privateDir(dir); errText(err) != dir+" is not owned by the current user" {
		t.Fatalf("privateDir on another user's folder = %v", err)
	}
	checkMode(t, dir, 0o755)
}

func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
		t.Fatalf("%s: %v, %v; want mode %o", path, info, err, want)
	}
}

// The socket is created for its owner only, before ownerOnly runs, and the
// process's umask is put back.
func TestListenPrivateMode(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	path := filepath.Join(socketRoot(t), "sock")
	l, err := listenPrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	checkMode(t, path, 0o700)
	if got := syscall.Umask(0o022); got != 0o022 {
		t.Fatalf("umask after the bind = %o, want 022", got)
	}
}

// The account database and its WAL and SHM files are created owner-only (0600)
// regardless of the process umask, and an existing world-readable file is
// tightened to 0600 before WAL and SHM are reopened.
func TestAccountDBMode(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	for _, tc := range []struct {
		name string
		mask int
	}{
		{"umask022", 0o022},
		{"umask000", 0o000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			syscall.Umask(tc.mask)
			path := filepath.Join(t.TempDir(), "accounts.db")
			var db accountDB
			if _, err := db.open(path); err != nil {
				t.Fatal(err)
			}
			checkMode(t, path, 0o600)
			checkMode(t, path+"-wal", 0o600)
			checkMode(t, path+"-shm", 0o600)
			db.close()
			if got := syscall.Umask(tc.mask); got != tc.mask {
				t.Fatalf("umask after open = %o, want %o", got, tc.mask)
			}
		})
	}
	syscall.Umask(0o022)
	path := filepath.Join(t.TempDir(), "existing.db")
	var db accountDB
	if _, err := db.open(path); err != nil {
		t.Fatal(err)
	}
	db.close()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := db.open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.close()
	if err := s.OpenSession(make([]byte, 32), "acct", 1); err != nil {
		t.Fatal(err)
	}
	checkMode(t, path, 0o600)
	checkMode(t, path+"-wal", 0o600)
	checkMode(t, path+"-shm", 0o600)
}
