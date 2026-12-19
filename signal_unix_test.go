//go:build unix

package perl_test

import (
	"errors"
	"syscall"
	"testing"

	perl "github.com/goccy/go-perl"
)

// A *SignalError gives the host's signal for the number the program knows
// the signal by, which is Linux's on every host: SIGUSR1 is 10 to the
// program, and 30 on darwin.
func TestSignalErrorHostSignal(t *testing.T) {
	_, err, _ := signalRun(t, perl.Config{}, perl.Program{Code: code(`kill USR1 => $$;`)})
	var killed *perl.SignalError
	if !errors.As(err, &killed) || killed.Signal != 10 {
		t.Fatalf("RunProgram error = %v, want death by signal 10 (SIGUSR1)", err)
	}
	if sig, ok := killed.HostSignal(); !ok || sig != syscall.SIGUSR1 {
		t.Fatalf("HostSignal() = %v, %v; want %v (%d), true", sig, ok, syscall.SIGUSR1, int(syscall.SIGUSR1))
	}
	if sig, ok := (&perl.SignalError{Signal: 64}).HostSignal(); ok {
		t.Fatalf("HostSignal() of signal 64 = %v, true; want no signal", sig)
	}
}
