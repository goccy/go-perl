//go:build unix

package internal

import "syscall"

// hostSignals maps the guest's signal numbers — Linux's on every host, as
// wasi-libc defines them — to the host's signals.
var hostSignals = map[int]syscall.Signal{
	1:  syscall.SIGHUP,
	2:  syscall.SIGINT,
	3:  syscall.SIGQUIT,
	4:  syscall.SIGILL,
	5:  syscall.SIGTRAP,
	6:  syscall.SIGABRT,
	7:  syscall.SIGBUS,
	8:  syscall.SIGFPE,
	9:  syscall.SIGKILL,
	10: syscall.SIGUSR1,
	11: syscall.SIGSEGV,
	12: syscall.SIGUSR2,
	13: syscall.SIGPIPE,
	14: syscall.SIGALRM,
	15: syscall.SIGTERM,
	17: syscall.SIGCHLD,
	18: syscall.SIGCONT,
	19: syscall.SIGSTOP,
	20: syscall.SIGTSTP,
	21: syscall.SIGTTIN,
	22: syscall.SIGTTOU,
	23: syscall.SIGURG,
	24: syscall.SIGXCPU,
	25: syscall.SIGXFSZ,
	26: syscall.SIGVTALRM,
	27: syscall.SIGPROF,
	28: syscall.SIGWINCH,
	29: syscall.SIGIO,
	31: syscall.SIGSYS,
}

// HostSignal returns the host's signal for the guest's signal Signal. ok
// is false when the host has no such signal.
func (e *SignalError) HostSignal() (sig syscall.Signal, ok bool) {
	sig, ok = hostSignals[e.Signal]
	return sig, ok
}
