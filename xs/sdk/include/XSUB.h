/* go-perl native XS SDK: XSUB.h is a role player only — everything lives
 * in perl.h, but for what perl's XSUB.h does to the context: code that does
 * not define PERL_NO_GET_CONTEXT gets the interpreter where it names it
 * (aTHX) without having it as an argument or a variable. */
#ifndef GOPERL_XS_SDK_XSUB_H
#define GOPERL_XS_SDK_XSUB_H
#include "perl.h"
#ifndef PERL_NO_GET_CONTEXT
#undef aTHX
#undef aTHX_
#define aTHX PERL_GET_THX
#define aTHX_ aTHX,
#endif
#endif
