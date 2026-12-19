//go:build darwin || linux

package internal

import (
	"os"
	"os/signal"
	"strconv"
	"syscall"
)

// DieOfSignal ends the host process the way the guest's signal sig ends a
// process: by that signal, so that whoever waits for the process sees a
// signal death. It returns only when that is not possible — the host has no
// such signal, the process was started with it ignored, or there is no
// shell — and the caller then falls back to an exit status.
//
// A Go program cannot simply send itself the signal: the Go runtime keeps
// its own handler installed for most signals and carries on after them,
// and offers no way back to the default action. An exec does restore the
// default action of every caught signal, and keeps the process — its pid,
// its parent, its open files. So the process becomes a shell whose only
// act is to send itself the signal (and, should it survive that, to exit
// with the status shells report for the signal). SIGKILL, which no process
// can catch, the process sends itself, and needs no shell.
func DieOfSignal(sig int) {
	hostSig, known := hostSignals[sig]
	if !known || signal.Ignored(hostSig) {
		return
	}
	if hostSig == syscall.SIGKILL {
		// kill(2) returns only when the signal could not be sent; the
		// shell is the way left then.
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	}
	const shell = "/bin/sh"
	number := strconv.Itoa(int(hostSig))
	script := "kill -" + number + " $$; exit " + strconv.Itoa(128+int(hostSig))
	_ = syscall.Exec(shell, []string{"sh", "-c", script}, os.Environ())
}
