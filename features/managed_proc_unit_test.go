//go:build acceptance

package features

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	managedProcModeEnv = "SOLODAWN_MANAGED_PROC_MODE"
	managedProcAddrEnv = "SOLODAWN_MANAGED_PROC_ADDR"
)

var managedProcHelperModes = map[string]func(addr string){
	"exit-fail": func(string) {
		fmt.Fprintln(os.Stderr, "fatal: bind failed")
		os.Exit(2)
	},
	"exit-zero": func(string) {
		os.Exit(0)
	},
	"exit-long": func(string) {
		fmt.Fprint(os.Stderr, strings.Repeat("x", childOutputTail+64)+"TAIL-END")
		os.Exit(1)
	},
	"listen-late": func(addr string) {
		time.Sleep(150 * time.Millisecond)
		serveUntilKilled("tcp", addr)
	},
	"listen-unix": func(addr string) {
		time.Sleep(80 * time.Millisecond)
		serveUntilKilled("unix", addr)
	},
	"hang-output": func(string) {
		fmt.Fprintln(os.Stderr, "still warming up")
		// A bare select{} with no timer is a runtime deadlock (exit 2),
		// not a hang; the pending timer keeps the child alive.
		<-time.After(time.Hour)
	},
	"grandchild-hold": func(string) {
		<-time.After(time.Hour)
	},
	"spawn-grandchild": func(pidFile string) {
		grand := managedProcChildCmd("grandchild-hold", "")
		grand.Stdout = os.Stdout
		grand.Stderr = os.Stderr
		if err := grand.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(4)
		}
		tmp := pidFile + ".tmp"
		if err := os.WriteFile(tmp, []byte(strconv.Itoa(grand.Process.Pid)), 0o600); err != nil {
			_ = grand.Process.Kill()
			fmt.Fprintln(os.Stderr, err)
			os.Exit(5)
		}
		if err := os.Rename(tmp, pidFile); err != nil {
			_ = grand.Process.Kill()
			fmt.Fprintln(os.Stderr, err)
			os.Exit(6)
		}
		<-time.After(time.Hour)
	},
}

// TestManagedProcHelper is the child process entry point for managedProc tests.
func TestManagedProcHelper(t *testing.T) {
	if fn := managedProcHelperModes[os.Getenv(managedProcModeEnv)]; fn != nil {
		fn(os.Getenv(managedProcAddrEnv))
	}
}

func serveUntilKilled(network, addr string) {
	l, err := net.Listen(network, addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	defer l.Close()
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		_ = c.Close()
	}
}

func managedProcChildCmd(mode, addr string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestManagedProcHelper$")
	cmd.Env = append(os.Environ(),
		"GORACE=atexit_sleep_ms=0",
		managedProcModeEnv+"="+mode,
		managedProcAddrEnv+"="+addr,
	)
	return cmd
}

func reserveTCPAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

func requireContainsAll(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("got nil error; want %v", parts)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("error %q missing %q", err.Error(), part)
		}
	}
}

func TestManagedProcFailsFastOnEarlyExit(t *testing.T) {
	addr := reserveTCPAddr(t)
	start := time.Now()
	proc, err := killManagedProc(t, nil, managedProcChildCmd("exit-fail", ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = proc.waitTCP(addr, "test child")
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("waitTCP took %v on early exit; want fast failure", elapsed)
	}
	if !errors.Is(err, errChildExited) {
		t.Fatalf("got %v, want errChildExited", err)
	}
	requireContainsAll(t, err, "exit status 2", "fatal: bind failed")
}

func TestManagedProcEarlyExitZero(t *testing.T) {
	proc, err := killManagedProc(t, nil, managedProcChildCmd("exit-zero", ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = proc.waitReady(10*time.Millisecond, 5*time.Second, "zero", func() error { return errors.New("not ready") })
	if !errors.Is(err, errChildExited) {
		t.Fatalf("got %v, want errChildExited", err)
	}
	requireContainsAll(t, err, "exit status 0")
}

func TestManagedProcEarlyExitTruncatesLongOutput(t *testing.T) {
	addr := reserveTCPAddr(t)
	proc, err := killManagedProc(t, nil, managedProcChildCmd("exit-long", ""), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = proc.waitTCP(addr, "long child")
	if !errors.Is(err, errChildExited) {
		t.Fatalf("got %v, want errChildExited", err)
	}
	requireContainsAll(t, err, "...", "TAIL-END")
}

func TestManagedProcPassesOnLateTCPAndUnixListen(t *testing.T) {
	addr := reserveTCPAddr(t)
	tcpProc, err := killManagedProc(t, nil, managedProcChildCmd("listen-late", addr), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := tcpProc.waitTCP(addr, "late tcp"); err != nil {
		t.Fatalf("late TCP listen failed: %v", err)
	}
	root, err := shortTempRoot(t, nil, "sdp")
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(root, "s.sock")
	unixProc, err := startManagedProc(t, nil, managedProcChildCmd("listen-unix", sock))
	if err != nil {
		t.Fatal(err)
	}
	if err := unixProc.waitUnix(sock); err != nil {
		t.Fatalf("late Unix listen failed: %v", err)
	}
}

func TestManagedProcTimeoutIncludesOutputAndTee(t *testing.T) {
	var mirror bytes.Buffer
	cmd := managedProcChildCmd("hang-output", "")
	cmd.Stderr = &mirror
	extraCalled := false
	proc, err := killManagedProc(t, nil, cmd, func() { extraCalled = true })
	if err != nil {
		t.Fatal(err)
	}
	err = proc.waitReady(15*time.Millisecond, 150*time.Millisecond, "hanging child", func() error {
		return errors.New("refused")
	})
	requireContainsAll(t, err, "; saw ", "still warming up")
	proc.stop()
	if !extraCalled || !strings.Contains(mirror.String(), "still warming up") {
		t.Fatalf("extraCalled=%v mirror=%q", extraCalled, mirror.String())
	}
}

func TestManagedProcStartErrorsAndStoppedStartProc(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := startManagedProc(t, nil, exec.Command(bad)); err == nil {
		t.Fatal("startManagedProc on missing binary succeeded")
	}
	if _, err := killManagedProc(t, nil, exec.Command(bad), nil); err == nil {
		t.Fatal("killManagedProc on missing binary succeeded")
	}
	proc, err := startManagedProc(t, nil, managedProcChildCmd("exit-zero", ""))
	if err != nil {
		t.Fatal(err)
	}
	<-proc.done
	proc.stop()
}

func TestManagedProcStopReturnsWhenGrandchildHoldsOutput(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	proc, err := startManagedProc(t, nil, managedProcChildCmd("spawn-grandchild", pidFile))
	if err != nil {
		t.Fatal(err)
	}
	var grandPID int
	t.Cleanup(func() {
		if grandPID == 0 {
			if raw, err := os.ReadFile(pidFile); err == nil {
				grandPID, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
			}
		}
		if grandPID > 0 {
			if p, err := os.FindProcess(grandPID); err == nil {
				_ = p.Kill()
			}
		}
	})
	if err := proc.waitReady(25*time.Millisecond, childListenTimeout, "grandchild pid file", func() error {
		raw, err := os.ReadFile(pidFile)
		if err != nil {
			return err
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			return err
		}
		grandPID = pid
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	stopped := make(chan struct{})
	go func() {
		proc.stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(6 * time.Second):
		t.Fatal("proc.stop() hung while grandchild held output pipes open")
	}
}
