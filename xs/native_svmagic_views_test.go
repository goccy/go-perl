//go:build darwin || linux

package xs_test

import "testing"

// A module that walks the chain of one value and reads another value's
// chain on the way, then unlinks its MAGIC from the first through the link
// of the MAGIC before it, as Variable::Magic with threads dispells (its
// wizard's magic is read for each MAGIC of the value): the MAGIC is off
// the value when it is freed, the tie before it stays, and the value is
// freed without it.
const svmagicViewsSource = `#include "EXTERN.h"
#include "perl.h"
#include "XSUB.h"
static int MyViews_frees;
static int MyViews_free(pTHX_ SV *sv, MAGIC *mg) {
    PERL_UNUSED_ARG(sv);
    PERL_UNUSED_ARG(mg);
    MyViews_frees++;
    return 0;
}
static MGVTBL MyViews_vtbl = {0, 0, 0, 0, MyViews_free, 0, 0, 0};
XS(XS_MyViews_attach) {
    dXSARGS;
    if (items != 1) croak_xs_usage(cv, "ref");
    sv_magicext(SvRV(ST(0)), NULL, PERL_MAGIC_ext, &MyViews_vtbl, NULL, 0);
    XSRETURN_EMPTY;
}
/* unlink(ref, other): takes the module's MAGIC off ref's value, reading
 * other's magic at each MAGIC of the walk */
XS(XS_MyViews_unlink) {
    dXSARGS;
    SV *sv, *other;
    MAGIC *mg, *prev = NULL, *more;
    if (items != 2) croak_xs_usage(cv, "ref, other");
    sv = SvRV(ST(0));
    other = SvRV(ST(1));
    for (mg = SvMAGIC(sv); mg; prev = mg, mg = more) {
        more = mg->mg_moremagic;
        if (!SvMAGIC(other)) croak("other has no magic");
        if (mg->mg_virtual == &MyViews_vtbl) break;
    }
    if (!mg) croak("no MAGIC of the module's");
    if (prev)
        prev->mg_moremagic = more;
    else
        SvMAGIC_set(sv, more);
    SvREFCNT_dec(newSViv(0));
    Safefree(mg);
    mg_magical(sv);
    XSRETURN_EMPTY;
}
XS(XS_MyViews_has) {
    dXSARGS;
    if (items != 1) croak_xs_usage(cv, "ref");
    XSRETURN_IV(mg_findext(SvRV(ST(0)), PERL_MAGIC_ext, &MyViews_vtbl) ? 1 : 0);
}
XS(XS_MyViews_frees) {
    dXSARGS;
    PERL_UNUSED_VAR(items);
    XSRETURN_IV(MyViews_frees);
}
XS_EXTERNAL(boot_MyViews) {
    dXSBOOTARGSXSAPIVERCHK;
    PERL_UNUSED_VAR(items);
    newXS_deffile("MyViews::attach", XS_MyViews_attach);
    newXS_deffile("MyViews::unlink", XS_MyViews_unlink);
    newXS_deffile("MyViews::has", XS_MyViews_has);
    newXS_deffile("MyViews::frees", XS_MyViews_frees);
    Perl_xs_boot_epilog(aTHX_ ax);
}
`

func TestNativeUnlinksThroughTheViewOfAValueAfterAnothersView(t *testing.T) {
	so := buildModuleSource(t, "MyViews", svmagicViewsSource)
	got := requireModule(t, "MyViews", so, `require Tie::Array;
my $other = [];
MyViews::attach($other);
my @r;
{
    tie my @a, 'Tie::StdArray';
    @a = (1, 2);
    MyViews::attach(\@a);
    MyViews::unlink(\@a, $other);
    push @r, MyViews::has(\@a), MyViews::has($other), "@a", tied(@a) ? "tied" : "untied";
}
push @r, MyViews::frees();
join ",", @r`)
	if want := "0,1,1 2,tied,0"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
