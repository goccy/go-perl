//go:build darwin || linux

package xs_test

import "testing"

// A method op of a call whose class native code rewrites in the pad in use
// and whose pp function it replaces, as next::XS optimizes
// $obj->super::meth: the XSUB the call reached first points the
// method_redir op's class (cMETHOPx_rclass, the slot of the pad in use with
// threads) at a glob and the op at a pp function of its own, which reads the
// class from the op while the sub runs again.
const methodRedirHookSource = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
static OP *MyRedir_pp(pTHX) {
    dSP;
    GV *const gv = (GV *)cMETHOPx_rclass(PL_op);
    if (!gv || !isGV(gv)) croak("no glob as the class");
    XPUSHs(sv_2mortal(newRV_inc((SV *)GvCV(gv))));
    RETURN;
}
/* redirect(): the method_redir op of the call that reached this calls
 * main::other from now on */
XS(XS_MyRedir_redirect) {
    dXSARGS;
    OP *o = cUNOPx(PL_op)->op_first;
    GV *const to = gv_fetchpvs("main::other", 0, SVt_PVCV);
    SV *old;
    PERL_UNUSED_VAR(items);
    while (OpHAS_SIBLING(o)) o = OpSIBLING(o);
    if (o->op_type != OP_METHOD_REDIR || !to) croak("no method_redir op");
    o->op_ppaddr = MyRedir_pp;
    old = cMETHOPx_rclass(o);
    cMETHOPx_rclass(o) = (SV *)to;
    SvREFCNT_inc_simple_void_NN(to);
    SvREFCNT_dec(old);
    XSRETURN_PVN("redirected", 10);
}
XS_EXTERNAL(boot_MyRedir) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    newXS_deffile("Up::meth", XS_MyRedir_redirect);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeRewritesTheClassAndPPOfAMethodOp(t *testing.T) {
	so := buildModuleSource(t, "MyRedir", methodRedirHookSource)
	got := requireModule(t, "MyRedir", so, `sub other { "other" }
my $obj = bless {}, "Main";
sub call { $obj->Up::meth() }
join ",", call(), call(), call()`)
	if want := "redirected,other,other"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
