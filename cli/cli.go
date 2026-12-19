// Package cli is the perl command over the embedded interpreter, for a
// program that offers a perl command of its own: Parse reads perl's command
// line (perlrun's switches, PERL5OPT, the program and its arguments) into
// a perl.Program, and Run runs a whole command line on a new interpreter,
// the way the perl command runs it.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	perl "github.com/goccy/go-perl"
)

// Options configures Run.
type Options struct {
	// Config configures the interpreter. Its Env is the environment of the
	// command line (PERL5OPT, and PATH for -S) and of the program, and its
	// Stdin, Stdout and Stderr are the streams of the program and of Run's
	// own messages: the text of -h, and a command line perl refuses.
	Config perl.Config
	// Dir is the directory the program starts in, a path in Config.FS.
	// Empty is the working directory of the process.
	Dir string
	// Executable is the path that runs this perl command again, for $^X.
	// Empty leaves $^X as the interpreter has it.
	Executable string
}

// Run runs the perl command line args, whose first word is the name of the
// command, on a new interpreter, and returns the exit status of the perl
// process: 0 when the program ran to its end, the argument of exit(), and
// perl's die status for an uncaught die, whose message perl has already
// written to standard error. A command line that perl refuses writes
// perl's message to Config.Stderr and returns 255.
//
// err reports what kept the program from running, or the end of the run
// that perl.Perl.RunProgram reports: a *perl.SignalError when a signal
// ended the program, which a caller whose program is the host process
// (Config.HostProcess) ends the process with.
func Run(ctx context.Context, args []string, opts Options) (status int, err error) {
	name := "perl"
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	cfg := opts.Config
	stdout, stderr := writerOrDiscard(cfg.Stdout), writerOrDiscard(cfg.Stderr)
	cmd, err := Parse(args, cfg.Env)
	if err != nil {
		msg := err.Error()
		if !strings.HasSuffix(msg, ".") {
			msg += "."
		}
		fmt.Fprintln(stderr, msg)
		return 255, nil
	}
	prog := cmd.Program
	switch cmd.Action {
	case ActionUsage:
		_, err := io.WriteString(stdout, Usage(name))
		return 0, err
	case ActionVersion:
		prog = VersionProgram()
	}
	for _, note := range cmd.Notes {
		fmt.Fprintln(stderr, note)
	}
	cfg.Env = append(cfg.Env[:len(cfg.Env):len(cfg.Env)], cmd.Env...)

	dir := opts.Dir
	if dir == "" {
		if dir, err = workingDirectory(); err != nil {
			return 255, err
		}
	}
	p, err := perl.New(cfg)
	if err != nil {
		return 255, err
	}
	defer p.Close()
	if err := start(ctx, p, dir, opts.Executable); err != nil {
		return 255, err
	}
	return p.RunProgram(ctx, prog)
}

// writerOrDiscard returns w, or io.Discard for nil.
func writerOrDiscard(w io.Writer) io.Writer {
	if w == nil {
		return io.Discard
	}
	return w
}

// workingDirectory returns the working directory of the process.
func workingDirectory() (string, error) {
	dir, err := os.Getwd()
	if err == nil {
		return dir, nil
	}
	// os.Getwd looks at "." when PWD is set, which a directory the user may
	// not search refuses; getcwd(2) names it (on Linux), and perl runs
	// there.
	if wd, werr := syscall.Getwd(); werr == nil {
		return wd, nil
	}
	return "", fmt.Errorf("the working directory: %w", err)
}

// startGlue puts a new interpreter where the process around a perl command
// would have it: in the directory it was started in, which it may not
// search, and with the path it knows itself by ($^X).
const startGlue = `sub {
    my ($dir, $exe) = @_;
    Internals::start_directory($dir) or die "chdir $dir: $!\n";
    $^X = $exe if defined $exe;
    return;
}`

// start applies startGlue to p; an empty exe leaves $^X as it is.
func start(ctx context.Context, p *perl.Perl, dir, exe string) error {
	r, err := p.Eval(ctx, startGlue)
	if err != nil {
		return err
	}
	if r.Error != nil {
		return fmt.Errorf("install the startup routine: %w", r.Error)
	}
	ref, err := perl.As[perl.RefValue](r.Value)
	if err != nil {
		return fmt.Errorf("install the startup routine: %w", err)
	}
	routine, err := ref.Deref(ctx)
	if err != nil {
		return fmt.Errorf("install the startup routine: %w", err)
	}
	code, err := perl.As[perl.CodeValue](routine)
	if err != nil {
		return fmt.Errorf("install the startup routine: %w", err)
	}
	var exeValue perl.Value = perl.Undef()
	if exe != "" {
		exeValue = perl.ValueOf(exe)
	}
	_, err = code.CallScalar(ctx, perl.ValueOf(dir), exeValue)
	return err
}

// envValue reads key from an environ-shaped slice (last assignment wins,
// like the environment itself).
func envValue(env []string, key string) string {
	v := ""
	for _, kv := range env {
		if strings.HasPrefix(kv, key+"=") {
			v = kv[len(key)+1:]
		}
	}
	return v
}
