//go:build darwin || linux

package xs_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	perl "github.com/goccy/go-perl"
)

// A module keeps a scalar of the interpreter's in MY_CXT, as DBI keeps the
// last handle used. Each instance has its own MY_CXT: a copy of the
// instance starts with a copy of the original's, and what one instance
// stores there no other instance sees.
const myCxtModule = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
#define MY_CXT_KEY "MyCxt::_guts" XS_VERSION
typedef struct {
    SV *last;
    IV n;
} my_cxt_t;
START_MY_CXT
/* remember(v): keeps a copy of v */
XS(XS_MyCxt_remember) {
    dXSARGS;
    dMY_CXT;
    if (items != 1) croak_xs_usage(cv, "v");
    if (MY_CXT.last) SvREFCNT_dec(MY_CXT.last);
    MY_CXT.last = newSVsv(ST(0));
    MY_CXT.n++;
    XSRETURN_EMPTY;
}
/* last(): the value remembered last, and how many times one was */
XS(XS_MyCxt_last) {
    dXSARGS;
    dMY_CXT;
    PERL_UNUSED_VAR(items);
    if (!MY_CXT.last) XSRETURN_UNDEF;
    ST(0) = sv_2mortal(newSVpvf("%" SVf ":%" IVdf, SVfARG(MY_CXT.last), MY_CXT.n));
    XSRETURN(1);
}
XS_EXTERNAL(boot_MyCxt) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    {
        MY_CXT_INIT;
    }
    newXS("MyCxt::remember", XS_MyCxt_remember, __FILE__);
    newXS("MyCxt::last", XS_MyCxt_last, __FILE__);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeMyCxtPerInstance(t *testing.T) {
	so := buildModuleSource(t, "MyCxt", myCxtModule)
	libdir := t.TempDir()
	if err := os.WriteFile(filepath.Join(libdir, "MyCxt.pm"),
		[]byte("package MyCxt;\nuse XSLoader;\nXSLoader::load(__PACKAGE__);\n1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	eval := func(t *testing.T, p *perl.Perl, code string) string {
		t.Helper()
		r, err := p.Eval(ctx, code)
		if err != nil {
			t.Fatalf("Eval %q: %v", code, err)
		}
		if r.Error != nil {
			t.Fatalf("Eval %q: died: %v", code, r.Error)
		}
		return resultStr(r)
	}
	load := func(t *testing.T, p *perl.Perl) {
		t.Helper()
		loadXSModule(t, p, "MyCxt", so)
		eval(t, p, `unshift @INC, '`+libdir+`'; require MyCxt; 1`)
	}

	p := newHostPerl(t)
	load(t, p)
	eval(t, p, `MyCxt::remember("original"); 1`)

	a, err := p.Clone()
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	defer a.Close()
	b, err := p.Clone()
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	defer b.Close()
	if got, want := eval(t, a, `MyCxt::last()`), "original:1"; got != want {
		t.Errorf("copy before storing: got %q, want %q", got, want)
	}
	eval(t, a, `MyCxt::remember("a"); 1`)
	eval(t, b, `MyCxt::remember("b"); 1`)
	for _, c := range []struct {
		name string
		p    *perl.Perl
		want string
	}{{"original", p, "original:1"}, {"copy a", a, "a:2"}, {"copy b", b, "b:2"}} {
		if got := eval(t, c.p, `MyCxt::last()`); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}

	// another instance boots the module (MY_CXT_INIT) for itself
	q := newHostPerl(t)
	load(t, q)
	if got, want := eval(t, q, `defined(MyCxt::last()) ? "defined" : "undef"`), "undef"; got != want {
		t.Errorf("new instance: got %q, want %q", got, want)
	}
	if got, want := eval(t, p, `MyCxt::last()`), "original:1"; got != want {
		t.Errorf("original after another instance booted the module: got %q, want %q", got, want)
	}
}
