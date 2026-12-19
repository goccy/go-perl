//go:build !unix

package internal

import "syscall"

// HostSignal returns the host's signal for the guest's signal Signal. The
// signals of this platform are not mapped, so ok is false.
func (e *SignalError) HostSignal() (sig syscall.Signal, ok bool) {
	return 0, false
}
