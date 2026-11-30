//go:build darwin || linux

package xs_test

import "testing"

// Two ops of the module's own memory (not of NewOp) put between the running
// op and its next one, as Variable::Magic does with threads: an XSUB makes
// PL_op a copy of the running op whose next op is the module's SVOP, and
// the pp function of that op reads and clears the SV the module gave it.
// The pp function is handed the module's op itself, as PL_op.
const trampolineOpSource = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
typedef struct {
    OP temp;
    SVOP target;
} MyTramp_t;
static MyTramp_t MyTramp_ops;
static SV *MyTramp_seen;
static OP *MyTramp_pp(pTHX) {
    SVOP *const o = cSVOPx(PL_op);
    if (PL_op != (OP *)&MyTramp_ops.target) croak("PL_op is not the module's op");
    sv_catsv(MyTramp_seen, o->op_sv);
    o->op_sv = NULL;
    return NORMAL;
}
/* bump(sv): the op after this call's is the module's, which takes sv */
XS(XS_MyTramp_bump) {
    dXSARGS;
    if (items != 1) croak_xs_usage(cv, "sv");
    MyTramp_ops.temp = *PL_op;
    MyTramp_ops.temp.op_next = (OP *)&MyTramp_ops.target;
    MyTramp_ops.target.op_type = OP_STUB;
    MyTramp_ops.target.op_ppaddr = MyTramp_pp;
    MyTramp_ops.target.op_flags = 0;
    MyTramp_ops.target.op_private = 0;
    MyTramp_ops.target.op_sv = ST(0);
    MyTramp_ops.target.op_next = PL_op->op_next;
    PL_op = &MyTramp_ops.temp;
    XSRETURN_EMPTY;
}
XS(XS_MyTramp_seen) {
    dXSARGS;
    PERL_UNUSED_VAR(items);
    ST(0) = sv_2mortal(newSVsv(MyTramp_seen));
    XSRETURN(1);
}
XS_EXTERNAL(boot_MyTramp) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    MyTramp_seen = newSVpvs("");
    newXS_deffile("MyTramp::bump", XS_MyTramp_bump);
    newXS_deffile("MyTramp::seen", XS_MyTramp_seen);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeTrampolineOpOfTheModulesMemory(t *testing.T) {
	so := buildModuleSource(t, "MyTramp", trampolineOpSource)
	got := requireModule(t, "MyTramp", so, `my @r;
for my $v ("a", "b") { MyTramp::bump($v); push @r, "after$v" }
join ",", @r, MyTramp::seen()`)
	if want := "aftera,afterb,ab"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
