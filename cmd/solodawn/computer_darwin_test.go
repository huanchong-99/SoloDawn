//go:build darwin

package main

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestPairUsesDarwinComputerName(t *testing.T) {
	saved := scutilComputerName
	t.Cleanup(func() { scutilComputerName = saved })

	scutilComputerName = func() ([]byte, error) {
		return []byte("正在缓冲99%的Mac Mini\n"), nil
	}

	l := testListener(t, testDataDir(t))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{
			args: []string{"pair", "secret"},
			want: `{"cmd":"pair","secret":"secret","name":"正在缓冲99%的Mac Mini"}` + "\n",
		},
		{
			args: []string{"pair", "secret", "--name", "custom"},
			want: `{"cmd":"pair","secret":"secret","name":"custom"}` + "\n",
		},
	} {
		received := replyToCommand(l)
		var stdout, stderr bytes.Buffer
		if code := run(tc.args, &stdout, &stderr); code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
			t.Fatalf("run(%v): code=%d stdout=%q stderr=%q", tc.args, code, stdout.String(), stderr.String())
		}
		if got := <-received; got != tc.want {
			t.Errorf("run(%v) sent %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestDefaultComputerNameFallback(t *testing.T) {
	saved := scutilComputerName
	t.Cleanup(func() { scutilComputerName = saved })

	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		out  []byte
		err  error
	}{
		{name: "scutil error", err: errors.New("scutil failed")},
		{name: "whitespace only", out: []byte("  \n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scutilComputerName = func() ([]byte, error) {
				return tc.out, tc.err
			}
			if got := defaultComputerName(); got != host {
				t.Fatalf("defaultComputerName() = %q, want %q", got, host)
			}
		})
	}
}
