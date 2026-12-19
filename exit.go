package perl

// Guest exit handling.

import (
	"github.com/goccy/go-perl/internal"
)

// ExitCode reports whether err (from Eval, Call, or RunFile) is the guest
// terminating itself with a Perl-level exit(), and returns the exit status.
// An embedder running a whole script typically forwards the status to
// os.Exit after Closing the instance — a Call-surfaced exit leaves the
// interpreter cleanly unwound, so Close still flushes PerlIO and runs END
// blocks. (An exit during Eval reaches the host as a raw wasi proc_exit
// instead; that instance should only be Closed.)
func ExitCode(err error) (int, bool) {
	return internal.WasiExitCode(err)
}

// SignalError is the error of a run that a signal ended: the program
// received a signal it neither handles nor ignores, whose default action is
// to end the process. As with a real signal death, nothing of the program
// ran afterwards — no END blocks, no destructors, no flush of its buffered
// output — and the instance must only be Closed.
//
// Signal is the signal's number as the program knows it, which is Linux's
// numbering on every host (SIGTERM is 15, SIGUSR1 is 10). HostSignal
// returns the host's signal for it (SIGUSR1 is 30 on darwin), for the
// embedder to end its process by that signal or to report the status of
// the signal death. Its ok is false when the host has no such signal, and
// on a host that is not Unix.
type SignalError = internal.SignalError
