//go:build acceptance && dshlive

package features

import (
	"fmt"
	"maps"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// openWindows adds each visible window of the desktop, with its class and the
// process that it belongs to, to the map its argument points to.
var openWindows = windows.NewCallback(func(window windows.HWND, to unsafe.Pointer) uintptr {
	if windows.IsWindowVisible(window) {
		var class [256]uint16
		var pid uint32
		windows.GetClassName(window, &class[0], int32(len(class)))
		windows.GetWindowThreadProcessId(window, &pid)
		(*(*map[windows.HWND]string)(to))[window] = fmt.Sprintf("%s of %s", windows.UTF16ToString(class[:]), processImage(pid))
	}
	return 1
})

func processImage(pid uint32) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return fmt.Sprintf("process %d", pid)
	}
	defer windows.CloseHandle(process)
	var name [windows.MAX_LONG_PATH]uint16
	size := uint32(len(name))
	_ = windows.QueryFullProcessImageName(process, 0, &name[0], &size)
	return windows.UTF16ToString(name[:size])
}

func init() {
	watchWindows = func(t *testing.T) {
		seen := map[windows.HWND]string{}
		look := func() { _ = windows.EnumWindows(openWindows, unsafe.Pointer(&seen)) }
		look()
		before := maps.Clone(seen)
		// What proves that the watch sees a console here: one that is not hidden.
		shown := exec.Command("ping.exe", "-n", "2", "127.0.0.1")
		shown.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
		if err := shown.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
		look()
		if len(seen) == len(before) {
			t.Fatal("the window of a console program is not seen, so the watch proves nothing")
		}
		t.Logf("the watch sees a console: %v", seen)
		_ = shown.Wait()
		before = maps.Clone(seen)

		stop := make(chan struct{})
		var watch sync.WaitGroup
		watch.Go(func() {
			for {
				select {
				case <-stop:
					return
				case <-time.After(5 * time.Millisecond):
					look()
				}
			}
		})
		t.Cleanup(func() {
			close(stop)
			watch.Wait()
			for window, what := range seen {
				if _, known := before[window]; !known {
					t.Errorf("a window opened: %s", what)
				}
			}
		})
	}
}
