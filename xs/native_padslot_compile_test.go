//go:build darwin || linux

package xs_test

import "testing"

// The slots perl with threads gives ops in the pad of the sub being
// compiled, as code compiled for threads meets them while compiling: a GV op
// freed after native code read it gives its slot back, and the next one made
// takes the index (pad_alloc of a constant); a multideref the peephole
// optimizer made has the slots of its glob and keys when a hook of native
// code around rpeep looks at it.
const padslotCompileSource = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
/* reuse(): with the pad of the sub being compiled in use, a GV op of
 * *main::first read and freed, then a GV op of *main::second, and an op
 * after it; the name of the glob of the second, as native code reads it */
XS(XS_MyPslot_reuse) {
    dXSARGS;
    OP *o, *later;
    SV *name;
    PERL_UNUSED_VAR(items);
    ENTER;
    SAVECOMPPAD();
    PAD_SET_CUR_NOSAVE(CvPADLIST(PL_compcv), 1);
    o = newGVOP(OP_GV, 0, gv_fetchpvs("main::first", GV_ADD, SVt_PV));
    if (strNE(GvNAME(cGVOPx_gv(o)), "first")) croak("first: %s", GvNAME(cGVOPx_gv(o)));
    op_free(o);
    o = newGVOP(OP_GV, 0, gv_fetchpvs("main::second", GV_ADD, SVt_PV));
    later = newOP(OP_NULL, 0);
    name = newSVpv(GvNAME(cGVOPx_gv(o)), 0);
    op_free(later);
    op_free(o);
    LEAVE;
    ST(0) = sv_2mortal(name);
    XSRETURN(1);
}
static peep_t MyPslot_next_rpeep;
static SV *MyPslot_keys;
/* the hash keys of the multiderefs of each chain, read in the pad being
 * compiled at the offsets of their items, as perl with threads has them */
static void MyPslot_rpeep(pTHX_ OP *o) {
    OP *op;
    MyPslot_next_rpeep(aTHX_ o);
    for (op = o; op; op = op->op_next) {
        UNOP_AUX_item *items;
        UV actions;
        if (op->op_type != OP_MULTIDEREF) continue;
        items = cUNOP_AUXx(op)->op_aux;
        actions = items[0].uv;
        if ((actions & MDEREF_ACTION_MASK) != MDEREF_HV_gvhv_helem ||
            (actions & MDEREF_INDEX_MASK) != MDEREF_INDEX_const)
            continue;
#ifdef USE_ITHREADS
        sv_catpvf(MyPslot_keys, "%" SVf ";", SVfARG(PAD_SVl(items[2].pad_offset)));
#else
        sv_catpvf(MyPslot_keys, "%" SVf ";", SVfARG(items[2].sv));
#endif
    }
}
XS(XS_MyPslot_watch) {
    dXSARGS;
    PERL_UNUSED_VAR(items);
    if (!MyPslot_keys) {
        MyPslot_keys = newSVpvs("");
        MyPslot_next_rpeep = PL_rpeepp;
        PL_rpeepp = MyPslot_rpeep;
    }
    XSRETURN_EMPTY;
}
XS(XS_MyPslot_keys) {
    dXSARGS;
    PERL_UNUSED_VAR(items);
    ST(0) = sv_2mortal(newSVsv(MyPslot_keys));
    XSRETURN(1);
}
XS_EXTERNAL(boot_MyPslot) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    newXS_deffile("MyPslot::reuse", XS_MyPslot_reuse);
    newXS_deffile("MyPslot::watch", XS_MyPslot_watch);
    newXS_deffile("MyPslot::keys", XS_MyPslot_keys);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeSlotOfAFreedOpTakenAgain(t *testing.T) {
	so := buildModuleSource(t, "MyPslot", padslotCompileSource)
	got := requireModule(t, "MyPslot", so, `eval q{ my $r; BEGIN { $r = MyPslot::reuse() } $r } // "died: $@"`)
	if want := "second"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNativeRpeepHookReadsTheSlotsOfAMultideref(t *testing.T) {
	so := buildModuleSource(t, "MyPslot", padslotCompileSource)
	got := requireModule(t, "MyPslot", so, `MyPslot::watch();
eval q{ our %h = (abc => 1, xyz => 2); sub { $h{abc} + $h{xyz} } } or die $@;
MyPslot::keys()`)
	if want := "abc;xyz;"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
