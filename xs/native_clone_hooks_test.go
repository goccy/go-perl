//go:build darwin || linux

package xs_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	perl "github.com/goccy/go-perl"
)

// A copy of an instance is to a module what a new thread of perl is: the
// svt_dup of the copy's magic runs (MGf_DUP), giving the copy state of its
// own, and the CLONE methods run in the copy, as DBI's method caches and
// its CLONE need. What the copy then does to its state the original does
// not see, and each releases its own (svt_free).
const cloneHooksModule = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
typedef struct {
    IV n;
    int dups;
} box_t;
static int frees;
static int box_free(pTHX_ SV *sv, MAGIC *mg) {
    PERL_UNUSED_ARG(sv);
    Safefree(mg->mg_ptr);
    frees++;
    return 0;
}
static int box_dup(pTHX_ MAGIC *mg, CLONE_PARAMS *param) {
    box_t *b;
    PERL_UNUSED_ARG(param);
    Newx(b, 1, box_t);
    *b = *(box_t *)mg->mg_ptr;
    b->dups++;
    mg->mg_ptr = (char *)b;
    return 0;
}
static MGVTBL box_vtbl = {0, 0, 0, 0, box_free, 0, box_dup, 0};
static box_t *box_of(pTHX_ SV *sv) {
    MAGIC *mg = mg_findext(sv, PERL_MAGIC_ext, &box_vtbl);
    if (!mg) croak("no box");
    return (box_t *)mg->mg_ptr;
}
/* attach(sv): gives sv a box, which a copy of the instance duplicates */
XS(XS_MyClone_attach) {
    dXSARGS;
    box_t *b;
    MAGIC *mg;
    if (items != 1) croak_xs_usage(cv, "sv");
    Newxz(b, 1, box_t);
    mg = sv_magicext(SvRV(ST(0)), NULL, PERL_MAGIC_ext, &box_vtbl, (char *)b, 0);
    mg->mg_flags |= MGf_DUP;
    XSRETURN_EMPTY;
}
/* bump(sv): adds one to the box's count */
XS(XS_MyClone_bump) {
    dXSARGS;
    if (items != 1) croak_xs_usage(cv, "sv");
    box_of(aTHX_ SvRV(ST(0)))->n++;
    XSRETURN_EMPTY;
}
/* state(sv): "count/dups" */
XS(XS_MyClone_state) {
    dXSARGS;
    box_t *b;
    if (items != 1) croak_xs_usage(cv, "sv");
    b = box_of(aTHX_ SvRV(ST(0)));
    ST(0) = sv_2mortal(newSVpvf("%" IVdf "/%d", b->n, b->dups));
    XSRETURN(1);
}
XS(XS_MyClone_frees) {
    dXSARGS;
    PERL_UNUSED_VAR(items);
    XSRETURN_IV(frees);
}
XS_EXTERNAL(boot_MyClone) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    newXS_deffile("MyClone::attach", XS_MyClone_attach);
    newXS_deffile("MyClone::bump", XS_MyClone_bump);
    newXS_deffile("MyClone::state", XS_MyClone_state);
    newXS_deffile("MyClone::frees", XS_MyClone_frees);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeCloneRunsDupAndCLONE(t *testing.T) {
	so := buildModuleSource(t, "MyClone", cloneHooksModule)
	libdir := t.TempDir()
	if err := os.WriteFile(filepath.Join(libdir, "MyClone.pm"),
		[]byte("package MyClone;\nuse XSLoader;\nXSLoader::load(__PACKAGE__);\n"+
			"our @cloned;\nsub CLONE { push @cloned, $_[0] }\n"+
			"package MyClone::Sub;\nour @ISA = ('MyClone');\n1;\n"), 0o644); err != nil {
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
	p := newHostPerl(t)
	loadXSModule(t, p, "MyClone", so)
	eval(t, p, `unshift @INC, '`+libdir+`'; require MyClone; our $obj = []; MyClone::attach($obj); MyClone::bump($obj); 1`)

	c, err := p.Clone()
	if err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if got, want := eval(t, c, `join ",", sort @MyClone::cloned`), "MyClone,MyClone::Sub"; got != want {
		t.Errorf("CLONE called for: got %q, want %q", got, want)
	}
	if got, want := eval(t, p, `scalar @MyClone::cloned`), "0"; got != want {
		t.Errorf("CLONE in the original: got %q, want %q", got, want)
	}
	if got, want := eval(t, c, `MyClone::state($obj)`), "1/1"; got != want {
		t.Errorf("copy after Clone: got %q, want %q", got, want)
	}
	eval(t, c, `MyClone::bump($obj) for 1 .. 5; 1`)
	if got, want := eval(t, c, `MyClone::state($obj)`), "6/1"; got != want {
		t.Errorf("copy: got %q, want %q", got, want)
	}
	if got, want := eval(t, p, `MyClone::state($obj)`), "1/0"; got != want {
		t.Errorf("original: got %q, want %q", got, want)
	}
	// the copy frees its own box, and the original's stays
	before := eval(t, p, `MyClone::frees()`)
	eval(t, c, `undef $obj; 1`)
	if got, want := eval(t, c, `MyClone::frees()`), "1"; before != "0" || got != want {
		t.Errorf("frees after the copy let go: before %q, got %q, want %q", before, got, want)
	}
	if got, want := eval(t, p, `MyClone::state($obj)`), "1/0"; got != want {
		t.Errorf("original after the copy freed its box: got %q, want %q", got, want)
	}
	if err := c.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
}
