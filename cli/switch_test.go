package cli

import (
	"reflect"
	"strings"
	"testing"

	perl "github.com/goccy/go-perl"
)

func ptr[T any](v T) *T { return &v }

// Each case is a perl command line and the program it describes.
func TestParse(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		env  []string
		want perl.Program
	}{
		{"script and arguments", []string{"a.pl", "-x", "y"},
			nil, perl.Program{File: "a.pl", Args: []string{"-x", "y"}}},
		{"no arguments reads standard input", nil,
			nil, perl.Program{Stdin: true}},
		{"dash reads standard input", []string{"-", "a"},
			nil, perl.Program{Stdin: true, Args: []string{"a"}}},
		{"switches end at --", []string{"-w", "--", "-n.pl", "a"},
			nil, perl.Program{File: "-n.pl", Args: []string{"a"}, Warnings: perl.WarningsOn}},
		{"-e joined and separate, repeated", []string{"-eprint 1", "-e", "print 2", "a"},
			nil, perl.Program{Code: []string{"print 1", "print 2"}, Args: []string{"a"}}},
		{"-e with an empty program", []string{"-e", ""},
			nil, perl.Program{Code: []string{""}}},
		{"-E enables features", []string{"-E", "say 1"},
			nil, perl.Program{Code: []string{"say 1"}, Features: true}},
		{"clustered switches", []string{"-wnle", "print"},
			nil, perl.Program{Code: []string{"print"}, Warnings: perl.WarningsOn, Loop: perl.LoopRead, LineEnd: ptr("\n")}},
		{"-p wins over -n", []string{"-p", "-n", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Loop: perl.LoopPrint}},
		{"-a implies -n", []string{"-ae", "1"},
			nil, perl.Program{Code: []string{"1"}, Loop: perl.LoopRead, AutoSplit: true}},
		{"-F takes the rest and implies -a -n", []string{"-F:", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Loop: perl.LoopRead, AutoSplit: true, SplitPattern: ptr(":")}},
		{"-I joined and separate", []string{"-Ilib", "-I", "t/lib", "a.pl"},
			nil, perl.Program{File: "a.pl", Inc: []string{"lib", "t/lib"}}},
		{"-M forms", []string{"-MFoo", "-MBar=a,b", "-M-strict", "-mBaz", "-MQux qw(x)", "-M", "Sep", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Preamble: []string{
				"use Foo", "use Bar split(/,/,q\x00a,b\x00)", " no strict", "use Baz ()", "use Qux qw(x)", "use Sep",
			}}},
		{"-0 alone is NUL", []string{"-0", "-e1"},
			nil, perl.Program{Code: []string{"1"}, RecordSeparator: ptr("\x00")}},
		{"-00 is paragraph mode", []string{"-00", "-e1"},
			nil, perl.Program{Code: []string{"1"}, RecordSeparator: ptr("")}},
		{"-0777 slurps", []string{"-0777", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Slurp: true}},
		{"-0 octal byte", []string{"-0351", "-e1"},
			nil, perl.Program{Code: []string{"1"}, RecordSeparator: ptr("\xe9")}},
		{"-0 hexadecimal character", []string{"-0x263a", "-e1"},
			nil, perl.Program{Code: []string{"1"}, RecordSeparator: ptr("☺")}},
		{"-0 then clustered switch", []string{"-072ne", "1"},
			nil, perl.Program{Code: []string{"1"}, RecordSeparator: ptr(":"), Loop: perl.LoopRead}},
		{"-0xDIR is -0 -xDIR", []string{"-0xdir/sub", "a.pl"},
			nil, perl.Program{File: "a.pl", RecordSeparator: ptr("\x00"), Extract: true, ExtractDir: "dir/sub"}},
		{"-g slurps", []string{"-ge", "1"},
			nil, perl.Program{Code: []string{"1"}, Slurp: true}},
		{"-l copies the separator in effect", []string{"-00", "-l", "-e1"},
			nil, perl.Program{Code: []string{"1"}, RecordSeparator: ptr(""), LineEnd: ptr("\n\n")}},
		{"-l before -0 keeps newline", []string{"-l", "-0", "-e1"},
			nil, perl.Program{Code: []string{"1"}, RecordSeparator: ptr("\x00"), LineEnd: ptr("\n")}},
		{"-l with octal", []string{"-l054e", "1"},
			nil, perl.Program{Code: []string{"1"}, LineEnd: ptr(",")}},
		{"-i with and without suffix", []string{"-pi.bak", "-e1", "f"},
			nil, perl.Program{Code: []string{"1"}, Loop: perl.LoopPrint, InPlace: ptr(".bak"), Args: []string{"f"}}},
		{"-i bare", []string{"-i", "-pe1"},
			nil, perl.Program{Code: []string{"1"}, Loop: perl.LoopPrint, InPlace: ptr("")}},
		{"-C forms", []string{"-C0", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Unicode: ptr(uint32(0))}},
		{"-C letters", []string{"-CSA", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Unicode: ptr(uint32(0x27))}},
		{"-C bare", []string{"-C", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Unicode: ptr(uint32(0x5f))}},
		{"warning switches", []string{"-W", "-w", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Warnings: perl.WarningsAll}},
		{"-X", []string{"-X", "-e1"},
			nil, perl.Program{Code: []string{"1"}, Warnings: perl.WarningsNone}},
		{"taint", []string{"-T", "a.pl"},
			nil, perl.Program{File: "a.pl", Taint: perl.TaintOn}},
		{"taint warnings", []string{"-t", "a.pl"},
			nil, perl.Program{File: "a.pl", Taint: perl.TaintWarn}},
		{"-c -U -f", []string{"-cUf", "a.pl"},
			nil, perl.Program{File: "a.pl", SyntaxOnly: true, Unsafe: true}},
		{"-x with directory", []string{"-x/tmp", "a.pl"},
			nil, perl.Program{File: "a.pl", Extract: true, ExtractDir: "/tmp"}},
		{"-s takes leading arguments", []string{"-s", "a.pl", "-v", "-name=x=y", "--", "-kept", "b"},
			nil, perl.Program{File: "a.pl", Defines: []perl.Define{{Name: "v"}, {Name: "name", Value: ptr("x=y")}}, Args: []string{"-kept", "b"}}},
		{"-V reads no program", []string{"-V:osname"},
			nil, perl.Program{File: "/dev/null", Preamble: []string{"use Config; Config::config_vars(qw\x00osname\x00)"}}},
		{"-d", []string{"-d", "a.pl"},
			nil, perl.Program{File: "a.pl", Debug: true}},
		{"PERL5OPT", []string{"-Ilib", "a.pl"}, []string{"PERL5OPT=-Mstrict -w -Iopt"},
			perl.Program{File: "a.pl", Inc: []string{"opt", "lib"}, Preamble: []string{"use strict"}, Warnings: perl.WarningsOn}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd, err := Parse(tc.argv, tc.env)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tc.argv, err)
			}
			if cmd.Action != ActionRun {
				t.Fatalf("action = %d, want a run", cmd.Action)
			}
			got := cmd.Program
			if len(got.Args) == 0 {
				got.Args = nil
			}
			// The command line is kept as it was given, whatever it means.
			if !reflect.DeepEqual(got.CommandLine, append([]string{}, tc.argv...)) {
				t.Fatalf("command line kept = %q, want %q", got.CommandLine, tc.argv)
			}
			got.CommandLine = nil
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Parse(%q)\n got %+v\nwant %+v", tc.argv, describe(got), describe(tc.want))
			}
		})
	}
}

// describe renders a Program with its pointer fields dereferenced.
func describe(p perl.Program) map[string]any {
	m := map[string]any{}
	v := reflect.ValueOf(p)
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.IsZero() {
			continue
		}
		if f.Kind() == reflect.Pointer {
			f = f.Elem()
		}
		m[v.Type().Field(i).Name] = f.Interface()
	}
	return m
}

func TestParseDebuggerModule(t *testing.T) {
	cmd, err := Parse([]string{"-d:NYTProf=start=no", "a.pl"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !cmd.Program.Debug || !reflect.DeepEqual(cmd.Env, []string{"PERL5DB=use Devel::NYTProf split(/,/,q{start=no});"}) {
		t.Fatalf("Debug=%v env=%q", cmd.Program.Debug, cmd.Env)
	}
}

func TestParseActions(t *testing.T) {
	for argv, want := range map[string]Action{
		"-v": ActionVersion, "--version": ActionVersion,
		"-h": ActionUsage, "--help": ActionUsage, "-w -?": ActionUsage,
	} {
		cmd, err := Parse(strings.Fields(argv), nil)
		if err != nil || cmd.Action != want {
			t.Fatalf("%s: action=%v err=%v, want %v", argv, cmd, err, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, tc := range []struct {
		argv []string
		env  []string
		want string
	}{
		{[]string{"-e"}, nil, "No code specified for -e"},
		{[]string{"-I"}, nil, "No directory specified for -I"},
		{[]string{"-M"}, nil, "Missing argument to -M"},
		{[]string{"-M=x", "-e1"}, nil, "Module name required with -M option"},
		{[]string{"-mFoo=", "-e1"}, nil, ""},
		{[]string{"-mFoo bar", "-e1"}, nil, "Can't use ' ' after -mname"},
		{[]string{"-z"}, nil, "Unrecognized switch: -z  (-h will show valid options)"},
		{[]string{"--frob"}, nil, "Unrecognized switch: --frob  (-h will show valid options)"},
		{[]string{"-CZ", "-e1"}, nil, "Unknown Unicode option letter 'Z'"},
		{[]string{"-C512", "-e1"}, nil, "Unknown Unicode option value 512"},
		{[]string{"-e1"}, []string{"PERL5OPT=-e1"}, "Illegal switch in PERL5OPT: -e"},
	} {
		_, err := Parse(tc.argv, tc.env)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Errorf("Parse(%q): error %q, want %q", tc.argv, got, tc.want)
		}
	}
}
