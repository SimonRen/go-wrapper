//go:build darwin && cgo

package main

import (
	"debug/buildinfo"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func wrapperNames(args []string) ([]string, error) {
	var names []string
	seen := make(map[string]bool)
	for _, arg := range args {
		for _, raw := range strings.Split(arg, ",") {
			label := strings.TrimPrefix(strings.TrimSpace(raw), "go-")
			if !validName.MatchString(label) || label == "wrapper" {
				return nil, fmt.Errorf("invalid wrapper name %q", raw)
			}
			if !seen[label] {
				names = append(names, "go-"+label)
				seen[label] = true
			}
		}
	}
	return names, nil
}

func install(self string, args []string) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	flags := flag.NewFlagSet("go-wrapper", flag.ContinueOnError)
	dir := flags.String("dir", filepath.Join(home, ".local", "bin"), "installation directory")
	force := flags.Bool("force", false, "replace existing regular files from other tools")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: go-wrapper [-dir PATH] [-force] ai,gpt,ego,sg")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() == 0 {
		flags.Usage()
		return 2
	}
	names, err := wrapperNames(flags.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := installCopies(self, *dir, names, *force); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	for _, name := range names {
		fmt.Println(filepath.Join(*dir, name))
	}
	return 0
}

func installCopies(self, dir string, names []string, force bool) error {
	// Check the full list before changing any existing commands.
	for _, name := range names {
		dest := filepath.Join(dir, name)
		info, err := os.Lstat(dest)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace %s: not a regular file", dest)
		}
		if !force {
			build, err := buildinfo.ReadFile(dest)
			if err != nil || build.Path != "github.com/simonren/go-wrapper" {
				return fmt.Errorf("%s already exists (use -force to replace it)", dest)
			}
		}
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".go-wrapper-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	// Each copy needs its own executable path for Surge's PROCESS-NAME.
	for _, name := range names {
		if err := copyExecutable(self, filepath.Join(stage, name)); err != nil {
			return err
		}
	}
	for _, name := range names {
		if err := os.Rename(filepath.Join(stage, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

func copyExecutable(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	return errors.Join(err, closeErr)
}
