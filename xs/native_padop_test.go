//go:build darwin || linux

package xs_test

import "testing"

// Code compiled for threads reads the glob of a GV op in the pad of the
// op's sub, at the op's op_padix, as Loo deparses a sub: the interpreter,
// built without threads, keeps the glob in the op, and the sub's pad gets
// the slot. The clones of a closure share their ops: each clone's pad has
// the glob at the same index.
const padopSource = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
static OP *MyPadop_find(pTHX_ OP *o) {
    OP *k;
    if (!o) return NULL;
    if (o->op_type == OP_GVSV || o->op_type == OP_GV) return o;
    if (o->op_flags & OPf_KIDS)
        for (k = cUNOPo->op_first; k; k = OpSIBLING(k)) {
            OP *r = MyPadop_find(aTHX_ k);
            if (r) return r;
        }
    return NULL;
}
/* gvname(code): the name of the glob of the first GV op of the sub, read in
 * the sub's pad as perl with threads keeps it */
XS(XS_MyPadop_gvname) {
    dXSARGS;
    CV *c;
    OP *o;
    PAD *pad;
    PADOFFSET ix;
    SV *sv;
    if (items != 1) croak_xs_usage(cv, "code");
    c = (CV *)SvRV(ST(0));
    o = MyPadop_find(aTHX_ CvROOT(c));
    if (!o) croak("no GV op");
#ifdef USE_ITHREADS
    ix = cPADOPx(o)->op_padix;
    pad = PadlistARRAY(CvPADLIST(c))[1];
    if (!ix || (SSize_t)ix > AvFILLp(pad)) croak("no slot");
    sv = AvARRAY(pad)[ix];
#else
    PERL_UNUSED_VAR(pad);
    PERL_UNUSED_VAR(ix);
    sv = cSVOPx(o)->op_sv;
#endif
    if (!sv || SvTYPE(sv) != SVt_PVGV) croak("no glob in the slot");
    ST(0) = sv_2mortal(newSVpv(GvNAME((GV *)sv), 0));
    XSRETURN(1);
}
XS_EXTERNAL(boot_MyPadop) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    newXS_deffile("MyPadop::gvname", XS_MyPadop_gvname);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeReadsAGlobInTheSubsPad(t *testing.T) {
	so := buildModuleSource(t, "MyPadop", padopSource)
	got := requireModule(t, "MyPadop", so, `our $value = "v";
my @clones = map { my $n = $_; sub { $main::value . $n } } 1, 2;
sub plain { $main::value }
join ",", MyPadop::gvname(\&plain), MyPadop::gvname($clones[0]), MyPadop::gvname($clones[1]),
    $clones[0]->(), $clones[1]->()`)
	if want := "value,value,value,v1,v2"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
