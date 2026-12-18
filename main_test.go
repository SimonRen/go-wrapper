//go:build darwin && cgo

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNames(t *testing.T) {
	got, err := wrapperNames([]string{"ai,gpt,ego,sg", "go-ai", "test-1"})
	if err != nil || !slices.Equal(got, []string{"go-ai", "go-gpt", "go-ego", "go-sg", "go-test-1"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, s := range []string{"../etc", "a/b", "go-", "wrapper", "go-wrapper", "a,,b", "a;echo"} {
		if _, err := wrapperNames([]string{s}); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestConflicts(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "go-old")
	if err := os.WriteFile(file, []byte("keep"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(dir, "go-link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go-old", "go-link"} {
		if err := installCopies(file, dir, []string{"go-new", name}, name == "go-link"); err == nil {
			t.Errorf("overwrote %s", name)
		}
		if _, err := os.Lstat(filepath.Join(dir, "go-new")); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("installed a partial list")
		}
	}
}

func TestWrappers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	tool := filepath.Join(dir, "go-wrapper")
	if out, err := exec.Command("go", "build", "-o", tool, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	for i := 0; i < 2; i++ {
		if out, err := exec.Command(tool, "-dir", dir, "ai,gpt").CombinedOutput(); err != nil {
			t.Fatalf("install: %v: %s", err, out)
		}
	}
	var prev os.FileInfo
	for _, name := range []string{"go-wrapper", "go-ai", "go-gpt"} {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !info.Mode().IsRegular() || (prev != nil && os.SameFile(info, prev)) {
			t.Fatalf("%s is not a separate executable: %v", name, err)
		}
		prev = info
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	wrapper := filepath.Join(dir, "go-ai")
	command := func(args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, wrapper, args...)
		c.Dir = dir
		return c
	}
	// The child must inherit the wrapper's responsibility, not the terminal's.
	cmd := command("/bin/sh", "-c", "echo $$; read line")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var buf [64]byte
	n, readErr := stdout.Read(buf[:])
	pid, parseErr := strconv.Atoi(strings.TrimSpace(string(buf[:n])))
	if readErr != nil || parseErr != nil || responsiblePID(pid) != cmd.Process.Pid {
		t.Errorf("child %d was not attributed to wrapper %d: %v, %v", pid, cmd.Process.Pid, readErr, parseErr)
	}
	_ = cmd.Process.Signal(os.Interrupt)
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 130 {
		t.Fatalf("interrupt: %v", err)
	}

	var stderr bytes.Buffer
	cmd = command("sh", "-c", `cat; printf %s "$1" >&2; exit 42`, "sh", "a b $HOME *")
	cmd.Stdin = strings.NewReader("stdin")
	cmd.Stderr = &stderr
	if out, err := cmd.Output(); err == nil || cmd.ProcessState.ExitCode() != 42 ||
		string(out) != "stdin" || stderr.String() != "a b $HOME *" {
		t.Fatalf("passthrough: %v, stdout %q, stderr %q", err, out, stderr.String())
	}
	for arg, code := range map[string]int{"./": 126, "./missing": 127} {
		cmd := command(arg)
		if err := cmd.Run(); err == nil || cmd.ProcessState.ExitCode() != code {
			t.Errorf("running %q: %v, expected %d", arg, err, code)
		}
	}
}

func TestCommandEnvironment(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("TEST_MODE", "original")
	configDir := filepath.Join(dir, "go-wrapper")
	if err := os.Mkdir(configDir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, "go-ai.json")
	if err := os.WriteFile(path, []byte(`{"sh":{"TEST_MODE":"foreground"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ wrapper, command, want string }{
		{"go-ai", "sh", "foreground"},
		{"go-ai", "/bin/sh", "foreground"},
		{"go-ai", "/bin/bash", "original"},
		{"go-jp", "/bin/sh", "original"},
	} {
		cmd := exec.Command(tc.command, "-c", `printf %s "$TEST_MODE"`)
		if err := configureCommand(tc.wrapper, cmd); err != nil {
			t.Fatal(err)
		}
		if out, err := cmd.Output(); err != nil || string(out) != tc.want {
			t.Errorf("%s %s got %q, %v", tc.wrapper, tc.command, out, err)
		}
	}
	for _, data := range []string{`{`, `{"sh":{"bad=key":"value"}}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := configureCommand("go-ai", exec.Command("sh")); err == nil {
			t.Errorf("accepted invalid configuration %q", data)
		}
	}
}
