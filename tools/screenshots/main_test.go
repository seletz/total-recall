package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestWorkDir: without -work every run gets a directory of its own and
// removes it; a directory named with -work is used and kept (#616).
func TestWorkDir(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	first, removeFirst, err := workDir("")
	if err != nil {
		t.Fatal(err)
	}
	second, removeSecond, err := workDir("")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("two runs share %s", first)
	}
	if err := os.WriteFile(filepath.Join(first, "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	removeFirst()
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Errorf("%s is still there: %v", first, err)
	}
	if _, err := os.Stat(second); err != nil {
		t.Errorf("the other run's directory is gone: %v", err)
	}
	removeSecond()

	named := filepath.Join(t.TempDir(), "work")
	got, remove, err := workDir(named)
	if err != nil {
		t.Fatal(err)
	}
	remove()
	if got != named {
		t.Errorf("work directory %s, want %s", got, named)
	}
	if _, err := os.Stat(named); err != nil {
		t.Errorf("a named directory is kept: %v", err)
	}
}

// TestWorkDirInterrupted: an interrupted run removes its directory too.
// The test starts itself as the run to interrupt.
func TestWorkDirInterrupted(t *testing.T) {
	if os.Getenv("WORKDIR_CHILD") != "" {
		dir, _, err := workDir("")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println("dir=" + dir)
		self, err := os.FindProcess(os.Getpid())
		if err != nil {
			t.Fatal(err)
		}
		if err := self.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		return
	}
	tmp := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestWorkDirInterrupted$")
	cmd.Env = append(os.Environ(), "WORKDIR_CHILD=1", "TMPDIR="+tmp)
	out, err := cmd.Output()
	if err == nil {
		t.Errorf("an interrupted run succeeds:\n%s", out)
	}
	if !strings.Contains(string(out), "dir="+tmp) {
		t.Fatalf("no work directory below %s:\n%s", tmp, out)
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
