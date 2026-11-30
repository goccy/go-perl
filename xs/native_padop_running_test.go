//go:build darwin || linux

package xs_test

import "testing"

// Code compiled for threads reads the glob of a GV op of the sub that runs
// in the pad in use, PAD_SVl(op_padix), as cGVOPx_gv does: an XSUB looks
// at the GV op that names it under its entersub op. The clones of a
// closure have pads made to the size they need, and run when the XSUB
// looks.
const padopRunningSource = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
/* name(): the name of the glob of the GV op of the call of this XSUB */
XS(XS_MyRunGv_name) {
    dXSARGS;
    OP *o = cUNOPx(PL_op)->op_first;
    PERL_UNUSED_VAR(items);
    if (!OpHAS_SIBLING(o)) o = cUNOPx(o)->op_first;
    while (OpHAS_SIBLING(o)) o = OpSIBLING(o);
    if (o->op_type == OP_NULL) o = cUNOPx(o)->op_first;
    if (o->op_type != OP_GV) croak("no GV op: %s", OP_NAME(o));
    ST(0) = sv_2mortal(newSVpv(GvNAME(cGVOPx_gv(o)), 0));
    XSRETURN(1);
}
/* redirect(): the call of this XSUB calls main::other from now on, as
 * next::XS points the GV op of a call at the sub it resolved: the glob is
 * stored into the op's slot of the pad in use (the slot holds a reference
 * of its own) */
XS(XS_MyRunGv_redirect) {
    dXSARGS;
    OP *o = cUNOPx(PL_op)->op_first;
    GV *gv, *to = gv_fetchpvs("main::other", 0, SVt_PVCV);
    PERL_UNUSED_VAR(items);
    if (!OpHAS_SIBLING(o)) o = cUNOPx(o)->op_first;
    while (OpHAS_SIBLING(o)) o = OpSIBLING(o);
    if (o->op_type == OP_NULL) o = cUNOPx(o)->op_first;
    if (o->op_type != OP_GV || !to) croak("no GV op");
    gv = cGVOPx_gv(o);
    if (GvCV(gv) != cv) croak("the GV op names another sub");
#ifdef USE_ITHREADS
    PAD_SVl(cPADOPx(o)->op_padix) = (SV *)to;
#else
    cSVOPx(o)->op_sv = (SV *)to;
#endif
    SvREFCNT_inc_simple_void_NN(to);
    SvREFCNT_dec(gv);
    XSRETURN_PVN("redirected", 10);
}
XS_EXTERNAL(boot_MyRunGv) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    newXS_deffile("MyRunGv::name", XS_MyRunGv_name);
    newXS_deffile("MyRunGv::redirect", XS_MyRunGv_redirect);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeReadsAGlobInThePadOfTheSubThatRuns(t *testing.T) {
	so := buildModuleSource(t, "MyRunGv", padopRunningSource)
	got := requireModule(t, "MyRunGv", so, `my @clones = map { my $n = $_; sub { MyRunGv::name() . $n } } 1, 2;
sub plain { MyRunGv::name() }
join ",", plain(), $clones[0]->(), $clones[1]->(), $clones[0]->()`)
	if want := "name,name1,name2,name1"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNativeStoresAGlobInThePadOfTheSubThatRuns(t *testing.T) {
	so := buildModuleSource(t, "MyRunGv", padopRunningSource)
	got := requireModule(t, "MyRunGv", so, `sub other { "other" }
sub call { MyRunGv::redirect() }
my @clones = map { my $n = $_; sub { MyRunGv::redirect() . $n } } 1, 2;
join ",", call(), call(), call(), $clones[0]->(), $clones[0]->(), $clones[1]->()`)
	if want := "redirected,other,other,redirected1,other1,other2"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
