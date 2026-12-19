package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	perl "github.com/goccy/go-perl"
	goperlfs "github.com/goccy/go-perl/fs"
)

// Run runs a whole perl command line with the environment, the streams and
// the directory it is given.
func TestRun(t *testing.T) {
	stdlib, err := perl.ExtractStdlib()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "in.txt"), []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		args   []string
		env    []string
		stdin  string
		status int
		stdout string
		stderr string
	}{
		{name: "program and arguments", args: []string{"perl", "-e", `print "@ARGV\n"`, "a", "b"},
			stdout: "a b\n"},
		{name: "the directory", args: []string{"perl", "-ne", "print uc", "in.txt"},
			stdout: "A\nB\n"},
		{name: "standard input", args: []string{"perl", "-pe", "s/x/y/"}, stdin: "x\n",
			stdout: "y\n"},
		{name: "the environment", args: []string{"perl", "-e", `print "$ENV{GREETING}\n"`}, env: []string{"GREETING=hi"},
			stdout: "hi\n"},
		{name: "PERL5OPT", args: []string{"perl", "-e", `print sum(1, 2), "\n"`}, env: []string{"PERL5OPT=-MList::Util=sum"},
			stdout: "3\n"},
		{name: "$^X", args: []string{"perl", "-le", `print $^X`},
			stdout: "/opt/bin/perl\n"},
		{name: "exit status", args: []string{"perl", "-e", "exit 3"},
			status: 3},
		{name: "-h names the command", args: []string{"myperl", "-h"},
			stdout: Usage("myperl")},
		{name: "a refused command line", args: []string{"perl", "-z"},
			status: 255, stderr: "Unrecognized switch: -z  (-h will show valid options).\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status, err := Run(context.Background(), tc.args, Options{
				Config: perl.Config{
					FS:        goperlfs.NewHostFS(),
					StdlibDir: stdlib,
					Env:       tc.env,
					Stdin:     strings.NewReader(tc.stdin),
					Stdout:    &stdout,
					Stderr:    &stderr,
				},
				Dir:        dir,
				Executable: "/opt/bin/perl",
			})
			if err != nil {
				t.Fatalf("Run(%q): %v", tc.args, err)
			}
			if status != tc.status || stdout.String() != tc.stdout || stderr.String() != tc.stderr {
				t.Fatalf("Run(%q)\n got status=%d stdout=%q stderr=%q\nwant status=%d stdout=%q stderr=%q",
					tc.args, status, stdout.String(), stderr.String(), tc.status, tc.stdout, tc.stderr)
			}
		})
	}
}
