package main

/*
#include <crt_externs.h>
#include <errno.h>
#include <limits.h>
#include <mach-o/dyld.h>
#include <spawn.h>

// Private macOS functions exported by libSystem.
extern pid_t responsibility_get_pid_responsible_for_pid(pid_t);
extern int responsibility_spawnattrs_setdisclaim(posix_spawnattr_t *, int);

static int relaunch(void) {
	char path[PATH_MAX];
	uint32_t size = sizeof(path);
	if (_NSGetExecutablePath(path, &size) != 0)
		return ENAMETOOLONG;

	posix_spawnattr_t attr;
	int err = posix_spawnattr_init(&attr);
	if (err) return err;
	err = posix_spawnattr_setflags(&attr, POSIX_SPAWN_SETEXEC);
	if (!err) err = responsibility_spawnattrs_setdisclaim(&attr, 1);
	if (!err) err = posix_spawn(NULL, path, NULL, &attr, *_NSGetArgv(), *_NSGetEnviron());
	posix_spawnattr_destroy(&attr);
	return err;
}
*/
import "C"

import (
	"errors"
	"os"
	"syscall"
)

func responsiblePID(pid int) int {
	return int(C.responsibility_get_pid_responsible_for_pid(C.pid_t(pid)))
}

// Surge's include-children checks responsibility, which normally belongs to
// the terminal. Re-exec this wrapper once so its children inherit its identity.
func becomeResponsible() error {
	const marker = "_GO_WRAPPER_REEXEC"
	if responsiblePID(os.Getpid()) == os.Getpid() {
		return os.Unsetenv(marker)
	}
	if _, retried := os.LookupEnv(marker); retried {
		return errors.New("macOS did not attribute this process to the wrapper")
	}
	if err := os.Setenv(marker, "1"); err != nil {
		return err
	}
	return os.NewSyscallError("re-exec", syscall.Errno(C.relaunch()))
}
