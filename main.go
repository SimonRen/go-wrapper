//go:build darwin && cgo

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(125)
	}
	name := filepath.Base(self)
	if strings.HasPrefix(name, "go-") && name != "go-wrapper" {
		os.Exit(run(name, os.Args[1:]))
	}
	os.Exit(install(self, os.Args[1:]))
}

func run(name string, args []string) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		if len(args) == 0 {
			fmt.Fprintf(os.Stderr, "usage: %s command [args ...]\n", name)
			return 2
		}
		fmt.Printf("usage: %s command [args ...]\n", name)
		return 0
	}
	if err := becomeResponsible(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 125
	}

	// Stay alive as the responsible process until the command exits.
	cmd := exec.Command(args[0], args[1:]...)
	if err := configureCommand(name, cmd); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		return 125
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return 127
		}
		return 126
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case sig := <-signals:
			_ = cmd.Process.Signal(sig)
		case err := <-done:
			if err == nil {
				return 0
			}
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				if status := exit.Sys().(syscall.WaitStatus); status.Signaled() {
					return 128 + int(status.Signal())
				}
				return exit.ExitCode()
			}
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			return 125
		}
	}
}

// Apply environment overrides only to the requested wrapper and command.
// Ignore the working directory so a project can't supply launch settings.
func configureCommand(wrapper string, cmd *exec.Cmd) error {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(dir) {
		home := os.Getenv("HOME")
		if !filepath.IsAbs(home) {
			return nil
		}
		dir = filepath.Join(home, ".config")
	}
	path := filepath.Join(dir, "go-wrapper", wrapper+".json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var commands map[string]map[string]string
	if err := json.Unmarshal(data, &commands); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	overrides := commands[filepath.Base(cmd.Args[0])]
	if len(overrides) == 0 {
		return nil
	}
	cmd.Env = os.Environ()
	for key, value := range overrides {
		if key == "" || strings.ContainsAny(key, "=\x00") || strings.ContainsRune(value, 0) {
			return fmt.Errorf("%s: invalid environment entry %q", path, key)
		}
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	return nil
}
