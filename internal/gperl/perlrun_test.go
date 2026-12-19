package gperl

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runCLI runs a perl command line in dir and returns the process's
// status and output.
func runCLI(t *testing.T, dir, stdin string, argv ...string) (status int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	status, err := runPerlCLI(argv, perlRunOpts{
		dir: dir, stdin: strings.NewReader(stdin), stdout: &out, stderr: &errOut,
	})
	if err != nil {
		t.Fatalf("perl %q: %v", argv, err)
	}
	return status, out.String(), errOut.String()
}

// The command lines the CPAN toolchain and its test suites use.
func TestPerlCommandLines(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("caller.pl", "print defined(caller()) ? \"called\\n\" : \"main\\n\"; print \"$0 @ARGV\\n\";\n")
	write("shebang.pl", "#!perl -l\nprint 'x'; print 'y';\n")
	write("taint.t", "#!/usr/bin/perl -T\nprint \"taint ${^TAINT}\\n\";\n")
	write("lines.txt", "b 2\na 1\n")
	write("Mod.pm", "package Mod; sub import { shift; print \"import(@_)\\n\" } 1;\n")

	for _, tc := range []struct {
		name   string
		stdin  string
		argv   []string
		status int
		stdout string
		stderr string
	}{
		{name: "script is the main program", argv: []string{"caller.pl", "a", "b"},
			stdout: "main\ncaller.pl a b\n"},
		{name: "program on standard input", stdin: "print qq(from stdin\\n);",
			stdout: "from stdin\n"},
		{name: "program on standard input, dash", stdin: "print qq(@ARGV\\n);", argv: []string{"-", "x"},
			stdout: "x\n"},
		{name: "-C0", argv: []string{"-C0", "-e", `print "ok ${^UNICODE}\n"`},
			stdout: "ok 0\n"},
		{name: "-n loop", stdin: "a\nb\n", argv: []string{"-ne", "print uc"},
			stdout: "A\nB\n"},
		{name: "-lane over a file", argv: []string{"-lane", "print $F[1]", "lines.txt"},
			stdout: "2\n1\n"},
		{name: "switches on the #! line", argv: []string{"shebang.pl"},
			stdout: "x\ny\n"},
		{name: "-T on the command line and the #! line", argv: []string{"-T", "taint.t"},
			stdout: "taint 1\n"},
		{name: "-T only on the #! line", argv: []string{"taint.t"},
			status: 255, stderr: "\"-T\" is on the #! line, it must also be used on the command line at taint.t line 1.\n"},
		{name: "-M with an import list", argv: []string{"-I.", "-MMod=a,b", "-e", "1"},
			stdout: "import(a b)\n"},
		{name: "-m imports nothing", argv: []string{"-I.", "-mMod", "-e", "print qq(loaded\\n) if $INC{'Mod.pm'}"},
			stdout: "loaded\n"},
		{name: "-s", argv: []string{"-s", "-e", `print "$x $y @ARGV\n"`, "--", "-x", "-y=5", "rest"},
			stdout: "1 5 rest\n"},
		{name: "-c", argv: []string{"-c", "caller.pl"},
			stderr: "caller.pl syntax OK\n"},
		{name: "-V:name", argv: []string{"-V:version"},
			stdout: "version='5.44.0';\n"},
		{name: "exit status", argv: []string{"-e", "exit 3"},
			status: 3},
		{name: "END sets the status", argv: []string{"-e", "END { $? = 9 }"},
			status: 9},
		{name: "unknown switch", argv: []string{"-z"},
			status: 255, stderr: "Unrecognized switch: -z  (-h will show valid options).\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, stdout, stderr := runCLI(t, dir, tc.stdin, tc.argv...)
			if status != tc.status || stdout != tc.stdout || stderr != tc.stderr {
				t.Fatalf("perl %q\n got status=%d stdout=%q stderr=%q\nwant status=%d stdout=%q stderr=%q",
					tc.argv, status, stdout, stderr, tc.status, tc.stdout, tc.stderr)
			}
		})
	}
}

func TestPerlVersionAndUsage(t *testing.T) {
	status, stdout, _ := runCLI(t, t.TempDir(), "", "-v")
	if status != 0 || !strings.HasPrefix(stdout, "\nThis is perl 5, version 44, subversion 0 (v5.44.0) built for ") {
		t.Fatalf("-v: status=%d stdout=%q", status, stdout)
	}
	status, stdout, _ = runCLI(t, t.TempDir(), "", "-h")
	if status != 0 || !strings.HasPrefix(stdout, "\nUsage: gperl run [switches] [--] [programfile] [arguments]\n") {
		t.Fatalf("-h: status=%d stdout=%q", status, stdout)
	}
}
