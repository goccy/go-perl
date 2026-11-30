# perl-wasm patch for compile-time pad slots

The change to perl-wasm `perl.cc` that `ithreads-sdk.md` needs, against perl-wasm origin/main a8a77be. To apply it, save the diff block as a file and run `git apply` in perl-wasm.

```diff
diff --git a/perl.cc b/perl.cc
index 5e532f0..b6a1f89 100644
--- a/perl.cc
+++ b/perl.cc
@@ -942,6 +942,268 @@ static unsigned char *goperl_host_call(pTHX_ goperl_gword_t kind, const goperl_g
     return resp;
 }
 
+/* ---- the slots perl with threads gives ops in the pads of their subs ------
+ * Native code compiled for threads (go-perl's SDK presents USE_ITHREADS)
+ * reads what a GV op holds, the class of a method op and the globs and hash
+ * keys of a multideref in the pad of the op's sub, at the op's index
+ * (PAD_SVl(op_padix)). This perl keeps them in the op; the pad of the sub
+ * gets a slot that holds the same SV as well, made when perl with threads
+ * makes it: a GV op's when the op is made (newPADOP), a method op's class
+ * when ck_method gives the op one (op_relocate_sv), a multideref's when the
+ * peephole optimizer makes the op. A slot is a constant's (pad_alloc of
+ * SVf_READONLY), which the clones of a closure and the pads of deeper calls
+ * share, as they share the op. The op record names the index and the id of
+ * the padlist (GOPERL_OPREC_SLOT, GOPERL_OPREC_PADLIST_ID); an op freed
+ * while its pad is in use gives its slot back, as op_clear's pad_swipe. */
+struct goperl_padslot {
+    PADOFFSET ix;
+    U32 id;   /* the padlist's xpadl_id */
+    PAD *pad; /* the pad the slot is in, which the op holds a reference to
+               * until it gives the slot back */
+};
+static std::unordered_map<const OP *, goperl_padslot> g_op_padslot;
+/* a multideref's: the index of each item's slot (0: an item that holds no
+ * SV), the id of the padlist, the pad */
+struct goperl_mderef_padslots {
+    std::vector<PADOFFSET> ixs;
+    U32 id;
+    PAD *pad;
+};
+static std::unordered_map<const OP *, goperl_mderef_padslots> g_mderef_padslots;
+static Perl_check_t g_padslot_ck_orig[MAXO];
+static peep_t g_padslot_peep_orig;
+static peep_t g_padslot_rpeep_orig;
+static Perl_ophook_t g_padslot_opfree_orig;
+
+/* Whether a slot can be made now: the compiler builds the sub whose pad is
+ * in use, which runs nowhere yet. */
+static bool goperl_padslot_can(pTHX) {
+    if (!PL_parser || !PL_compcv || !PL_comppad || CvDEPTH(PL_compcv)) return false;
+    PADLIST *const pl = CvPADLIST(PL_compcv);
+    return pl && PadlistMAX(pl) >= 1 && PadlistARRAY(pl)[1] == PL_comppad;
+}
+static PADOFFSET goperl_padslot_make(pTHX_ I32 type, SV *sv) {
+    const PADOFFSET ix = pad_alloc(type, SVf_READONLY);
+    SvREFCNT_dec(PAD_SVl(ix));
+    PAD_SETSV(ix, SvREFCNT_inc_simple_NN(sv));
+    return ix;
+}
+/* The items of a multideref that hold an SV (a glob, the key of a hash
+ * element), which perl with threads keeps in the pad, as dump.c walks the
+ * actions. */
+static std::vector<size_t> goperl_mderef_sv_items(const UNOP_AUX_item *it, size_t n) {
+    std::vector<size_t> out;
+    size_t k = 0;
+    if (!n) return out;
+    UV actions = it[0].uv;
+    for (;;) {
+        bool is_hash = false;
+        switch (actions & MDEREF_ACTION_MASK) {
+        case MDEREF_reload:
+            if (++k >= n) return out;
+            actions = it[k].uv;
+            continue;
+        case MDEREF_HV_padhv_helem:
+        case MDEREF_HV_padsv_vivify_rv2hv_helem:
+            is_hash = true; /* FALLTHROUGH */
+        case MDEREF_AV_padav_aelem:
+        case MDEREF_AV_padsv_vivify_rv2av_aelem:
+            ++k;
+            break;
+        case MDEREF_HV_gvhv_helem:
+        case MDEREF_HV_gvsv_vivify_rv2hv_helem:
+            is_hash = true; /* FALLTHROUGH */
+        case MDEREF_AV_gvav_aelem:
+        case MDEREF_AV_gvsv_vivify_rv2av_aelem:
+            if (++k < n) out.push_back(k);
+            break;
+        case MDEREF_HV_pop_rv2hv_helem:
+        case MDEREF_HV_vivify_rv2hv_helem:
+            is_hash = true; /* FALLTHROUGH */
+        case MDEREF_AV_pop_rv2av_aelem:
+        case MDEREF_AV_vivify_rv2av_aelem:
+            break;
+        default:
+            return out;
+        }
+        bool last = false;
+        switch (actions & MDEREF_INDEX_MASK) {
+        case MDEREF_INDEX_none:
+            last = true;
+            break;
+        case MDEREF_INDEX_const:
+            if (++k < n && is_hash) out.push_back(k);
+            break;
+        case MDEREF_INDEX_padsv:
+            ++k;
+            break;
+        case MDEREF_INDEX_gvsv:
+            if (++k < n) out.push_back(k);
+            break;
+        }
+        if ((actions & MDEREF_FLAG_last) || last || k >= n) return out;
+        actions >>= MDEREF_SHIFT;
+    }
+}
+/* o gets the slots perl with threads gives it, when it has none yet. */
+static void goperl_padslot_give(pTHX_ OP *o) {
+    if (!o || o->op_type == OP_CUSTOM || !goperl_padslot_can(aTHX)) return;
+    const U32 id = CvPADLIST(PL_compcv)->xpadl_id;
+    switch (o->op_type) {
+    case OP_GV:
+    case OP_GVSV:
+    case OP_AELEMFAST:
+    case OP_RCATLINE:
+        if (cSVOPx(o)->op_sv && !g_op_padslot.count(o))
+            g_op_padslot[o] = {goperl_padslot_make(aTHX_ o->op_type, cSVOPx(o)->op_sv), id,
+                               (PAD *)SvREFCNT_inc_simple_NN(PL_comppad)};
+        return;
+    case OP_MULTIDEREF: {
+        if (g_mderef_padslots.count(o)) return;
+        UNOP_AUX_item *const items = cUNOP_AUXx(o)->op_aux;
+        if (!items) return;
+        const size_t n = (size_t)items[-1].uv;
+        std::vector<PADOFFSET> ixs(n, 0);
+        for (size_t k : goperl_mderef_sv_items(items, n))
+            if (items[k].sv) ixs[k] = goperl_padslot_make(aTHX_ OP_MULTIDEREF, items[k].sv);
+        g_mderef_padslots[o] = {std::move(ixs), id, (PAD *)SvREFCNT_inc_simple_NN(PL_comppad)};
+        return;
+    }
+    default:
+        break;
+    }
+    if ((PL_opargs[o->op_type] & OA_CLASS_MASK) == OA_METHOP && cMETHOPx(o)->op_rclass_sv &&
+        !g_op_padslot.count(o))
+        g_op_padslot[o] = {goperl_padslot_make(aTHX_ OP_CONST, cMETHOPx(o)->op_rclass_sv), id,
+                           (PAD *)SvREFCNT_inc_simple_NN(PL_comppad)};
+}
+/* The checker of a type whose ops have slots: a GV op has its slot before
+ * any checker sees it, as newPADOP makes it; a method op ck_method made
+ * gets the slot of its class, and the GV op ck_rvconst made of the
+ * constant below a dereference its glob's (kPADOP->op_padix of perl with
+ * threads). */
+static OP *goperl_padslot_ck(pTHX_ int type, OP *o) {
+    goperl_padslot_give(aTHX_ o);
+    OP *const r = g_padslot_ck_orig[type](aTHX_ o);
+    goperl_padslot_give(aTHX_ r);
+    if (r && (r->op_flags & OPf_KIDS)) goperl_padslot_give(aTHX_ cUNOPx(r)->op_first);
+    return r;
+}
+/* the checker of each type, which knows its type as the one PL_check has
+ * it for, whatever the op's type is by now */
+template <int N> static OP *goperl_padslot_ck_of(pTHX_ OP *o) { return goperl_padslot_ck(aTHX_ N, o); }
+template <std::size_t... I>
+static constexpr std::array<Perl_check_t, sizeof...(I)> goperl_padslot_cks_make(std::index_sequence<I...>) {
+    return {{&goperl_padslot_ck_of<(int)I>...}};
+}
+static const std::array<Perl_check_t, MAXO> goperl_padslot_cks =
+    goperl_padslot_cks_make(std::make_index_sequence<MAXO>{});
+/* Calls f on the ops of the op_next chain from o, up to stop, the end of
+ * the chain, f returning false, or the chain coming back to an op it passed
+ * (Brent's cycle detection: a mark moved to the op at each power of two
+ * steps is met again once the power reaches the loop's length; no memory,
+ * and the steps stay under three times the chain's number of ops). */
+template <class F> static void goperl_op_next_walk(OP *o, const OP *stop, F f) {
+    const OP *mark = nullptr;
+    std::size_t power = 1, steps = 0;
+    for (OP *op = o; op && op != stop && op != mark; op = op->op_next) {
+        if (!f(op)) return;
+        if (++steps == power) mark = op, power *= 2, steps = 0;
+    }
+}
+/* After the peephole optimizer's pass over a chain of ops: the multiderefs
+ * it made there get their slots, before a hook of native code around it
+ * looks at them (the branches of the chain are passes of their own). */
+static void goperl_padslot_rpeep(pTHX_ OP *o) {
+    /* the chain goes on into ops a pass before took (a branch joins the
+     * chain it left), which rpeep marks op_opt, or back into itself (a
+     * loop): this pass's ops are the ones up to the first of either */
+    OP *done = nullptr;
+    goperl_op_next_walk(o, nullptr, [&](OP *op) { return op->op_opt ? (done = op, false) : true; });
+    g_padslot_rpeep_orig(aTHX_ o);
+    if (!goperl_padslot_can(aTHX)) return;
+    goperl_op_next_walk(o, done, [&](OP *op) {
+        if (op->op_type == OP_MULTIDEREF) goperl_padslot_give(aTHX_ op);
+        return true;
+    });
+}
+/* After the peephole optimizer: the ops of the tree it was given the start
+ * of that have no slot yet (a multideref it made, ops native code made of a
+ * type the checkers did not see) get theirs. */
+static void goperl_padslot_peep(pTHX_ OP *o) {
+    g_padslot_peep_orig(aTHX_ o);
+    if (!o || !goperl_padslot_can(aTHX)) return;
+    OP *root = o;
+    for (OP *up = op_parent(root); up; up = op_parent(root)) root = up;
+    std::vector<OP *> todo{root};
+    while (!todo.empty()) {
+        OP *const op = todo.back();
+        todo.pop_back();
+        goperl_padslot_give(aTHX_ op);
+        if (op->op_flags & OPf_KIDS)
+            for (OP *k = cUNOPx(op)->op_first; k; k = OpSIBLING(k)) todo.push_back(k);
+    }
+}
+static void goperl_padslot_opfree(pTHX_ OP *o);
+/* The checkers of the types whose ops have slots, the peephole optimizer
+ * and the hook of a freed op are the ones here from the interpreter's start
+ * on. */
+static void goperl_padslots_install(pTHX) {
+    for (const OPCODE type : {OP_GV, OP_GVSV, OP_AELEMFAST, OP_RCATLINE, OP_METHOD, OP_RV2SV,
+                              OP_RV2AV, OP_RV2HV, OP_RV2GV, OP_RV2CV}) {
+        g_padslot_ck_orig[type] = PL_check[type];
+        PL_check[type] = goperl_padslot_cks[type];
+    }
+    g_padslot_peep_orig = PL_peepp;
+    PL_peepp = goperl_padslot_peep;
+    g_padslot_rpeep_orig = PL_rpeepp;
+    PL_rpeepp = goperl_padslot_rpeep;
+    g_padslot_opfree_orig = PL_opfreehook;
+    PL_opfreehook = goperl_padslot_opfree;
+}
+/* The slot ix of pad is given back: by pad_swipe when pad is in use, else
+ * emptied. */
+static void goperl_padslot_swipe(pTHX_ PAD *pad, PADOFFSET ix) {
+    if ((SSize_t)ix > AvFILLp(pad)) return;
+    if (PL_comppad == pad && PL_curpad == AvARRAY(pad)) {
+        Perl_pad_swipe(aTHX_ ix, TRUE);
+        return;
+    }
+    /* a pad temp, as the slot of a constant that is no more is (the name
+     * stays: the clones and deeper pads of the sub share what is there) */
+    SV *const sv = AvARRAY(pad)[ix];
+    SV *const tmp = newSV_type(SVt_NULL);
+    SvPADTMP_on(tmp);
+    AvARRAY(pad)[ix] = tmp;
+    SvREFCNT_dec(sv);
+}
+/* The op o is freed: its slots go back to its pad first, as op_clear of
+ * perl with threads gives them back (pad_swipe) before it tells whether the
+ * glob is left to its stash alone (gv_try_downgrade). */
+static void goperl_padslot_release(pTHX_ OP *o) {
+    if (!g_mderef_padslots.empty()) {
+        auto m = g_mderef_padslots.find(o);
+        if (m != g_mderef_padslots.end()) {
+            const goperl_mderef_padslots slots = std::move(m->second);
+            g_mderef_padslots.erase(m);
+            for (PADOFFSET ix : slots.ixs)
+                if (ix) goperl_padslot_swipe(aTHX_ slots.pad, ix);
+            SvREFCNT_dec(slots.pad);
+        }
+    }
+    if (g_op_padslot.empty()) return;
+    auto it = g_op_padslot.find(o);
+    if (it == g_op_padslot.end()) return;
+    const goperl_padslot s = it->second;
+    g_op_padslot.erase(it);
+    goperl_padslot_swipe(aTHX_ s.pad, s.ix);
+    SvREFCNT_dec(s.pad);
+}
+static void goperl_padslot_opfree(pTHX_ OP *o) {
+    if (g_padslot_opfree_orig) g_padslot_opfree_orig(aTHX_ o);
+    goperl_padslot_release(aTHX_ o);
+}
+
 /* Op checkers of native code. A module that assigns PL_check[type] (or
  * calls wrap_op_checker) gets every op of that type the compiler builds:
  * the entry of this interpreter's table becomes a function that knows its
@@ -950,6 +1212,8 @@ static unsigned char *goperl_host_call(pTHX_ goperl_gword_t kind, const goperl_g
 static Perl_check_t g_newop_orig[MAXO];
 
 static OP *goperl_newop_dispatch(pTHX_ int type, OP *o) {
+    /* a GV op has its slot before any checker sees it */
+    goperl_padslot_give(aTHX_ o);
     if (g_go_cb == 0) {
         Perl_check_t orig = g_newop_orig[type];
         return orig ? orig(aTHX_ o) : o;
@@ -971,6 +1235,10 @@ static constexpr std::array<Perl_check_t, sizeof...(I)> goperl_newop_tramps_make
 }
 static const std::array<Perl_check_t, MAXO> goperl_newop_tramps =
     goperl_newop_tramps_make(std::make_index_sequence<MAXO>{});
+static Perl_check_t goperl_check_own(unsigned type) {
+    Perl_check_t ck = PL_check[type] == goperl_newop_tramps[type] ? g_newop_orig[type] : PL_check[type];
+    return ck == goperl_padslot_cks[type] ? g_padslot_ck_orig[type] : ck;
+}
 
 /* Call checkers of native code (cv_set_call_checker). The checker the
  * interpreter is given is this function, and the object it keeps for the
@@ -2201,6 +2469,7 @@ uint64_t perl_new(const char *lib_dir, const char *site_dir, const char *archnam
     perl_wasm_locale_start_up(1);
     perl_construct(g_my_perl);
     perl_wasm_locale_start_up(0);
+    goperl_padslots_install(aTHX);
     PL_exit_flags |= PERL_EXIT_DESTRUCT_END;
     /* $^O is the system the interpreter runs on, which the host names, as
      * perl's is the system it was built for and runs on; %Config's osname
@@ -3824,6 +4093,12 @@ enum {
     GOPERL_INT_SIGSET_STORE = 64,   /* a: the address of a sigset_t of this
                                      * memory, b: a mask: the set becomes
                                      * that mask */
+    GOPERL_INT_MDEREF_SLOTS = 66,   /* a: a multideref -> the address of
+                                     * words: the id of its padlist, the
+                                     * number of its items, and the index of
+                                     * each item's slot in its sub's pad (0
+                                     * for an item that holds no SV); 0 when
+                                     * it has no slots (goperl_padslot_give) */
     GOPERL_INT_RAISE = 65,          /* b: a signal: it arrives for the
                                      * program, as raise sends it */
     GOPERL_INT_UTF8 = 42            /* one character's UTF-8 by perl's own
@@ -3968,7 +4243,12 @@ enum {
     GOPERL_OPREC_FILEGV = GOPERL_OPREC_PV,
     GOPERL_OPREC_COPSTASH = GOPERL_OPREC_AUX,
     /* a METHOP's class SV (op_rclass_sv) */
-    GOPERL_OPREC_RCLASS = GOPERL_OPREC_PV
+    GOPERL_OPREC_RCLASS = GOPERL_OPREC_PV,
+    /* an SVOP of a glob and a METHOP of a class: the index of its slot in
+     * its sub's pad (see goperl_padslot_give), 0 for none, and the id of
+     * the padlist */
+    GOPERL_OPREC_SLOT = GOPERL_OPREC_AUX_N,
+    GOPERL_OPREC_PADLIST_ID = GOPERL_OPREC_AUX
 };
 static_assert(COP_FEATURE_SIZE == 1, "a COP's feature bits are one word in the op record");
 #define GOPERL_OPBIT_MORESIB 1
@@ -5027,9 +5307,15 @@ static void goperl_op_record(pTHX_ OP *o, bool is_cop, bool edge,
         w[GOPERL_OPREC_NEXTOP] = GOPERL_ADDR(cLOOPx(o)->op_nextop);
         w[GOPERL_OPREC_LASTOP] = GOPERL_ADDR(cLOOPx(o)->op_lastop);
         break;
-    case OPclass_SVOP:
+    case OPclass_SVOP: {
         w[GOPERL_OPREC_SV] = GOPERL_ADDR(cSVOPx_sv(o));
+        auto slot = g_op_padslot.find(o);
+        if (slot != g_op_padslot.end()) {
+            w[GOPERL_OPREC_SLOT] = (goperl_gword_t)slot->second.ix;
+            w[GOPERL_OPREC_PADLIST_ID] = slot->second.id;
+        }
         break;
+    }
     case OPclass_PADOP:
         w[GOPERL_OPREC_SV] = GOPERL_ADDR(PAD_SVl(cPADOPx(o)->op_padix));
         w[GOPERL_OPREC_PADIX] = (goperl_gword_t)cPADOPx(o)->op_padix;
@@ -5038,6 +5324,13 @@ static void goperl_op_record(pTHX_ OP *o, bool is_cop, bool edge,
         if (!(o->op_flags & OPf_KIDS))
             w[GOPERL_OPREC_SV] = GOPERL_ADDR(cMETHOPx_meth(o));
         w[GOPERL_OPREC_RCLASS] = GOPERL_ADDR(cMETHOPx_rclass(o));
+        {
+            auto slot = g_op_padslot.find(o);
+            if (slot != g_op_padslot.end()) {
+                w[GOPERL_OPREC_SLOT] = (goperl_gword_t)slot->second.ix;
+                w[GOPERL_OPREC_PADLIST_ID] = slot->second.id;
+            }
+        }
         break;
     case OPclass_PVOP:
         w[GOPERL_OPREC_PV] = GOPERL_ADDR(cPVOPx(o)->op_pv);
@@ -5173,6 +5466,8 @@ static std::unordered_set<OP *> g_ops_described;
 static std::vector<goperl_gword_t> g_ops_freed;
 static uint32_t g_ops_freed_count = 0;
 extern "C" void goperl_op_released(OP *o) {
+    dTHX;
+    goperl_padslot_release(aTHX_ o);
     if (!g_raw_ops.empty()) g_raw_ops.erase(o);
     if (!g_custom_built.empty()) g_custom_built.erase(o);
     if (!g_ops_described.empty()) {
@@ -6330,6 +6625,14 @@ static uint64_t goperl_internal_op(pTHX_ int sel, uint64_t a, uint64_t b, uint64
         errno = saved;
         return goperl_two(old, (uint64_t)failure);
     }
+    case GOPERL_INT_MDEREF_SLOTS: {
+        static std::vector<goperl_gword_t> words;
+        auto it = g_mderef_padslots.find(GOPERL_MEMARG(OP, lo));
+        if (it == g_mderef_padslots.end()) return 0;
+        words.assign({(goperl_gword_t)it->second.id, (goperl_gword_t)it->second.ixs.size()});
+        for (PADOFFSET ix : it->second.ixs) words.push_back((goperl_gword_t)ix);
+        return GOPERL_ADDR(words.data());
+    }
     case GOPERL_INT_RAISE: {
         /* a signal native code's call raised for the process (SIGPIPE of a
          * write into a pipe nobody reads), which the kernel delivers as
@@ -9782,12 +10085,10 @@ static uint64_t goperl_xs_run(int32_t op, uint64_t a, uint64_t b, uint64_t c,
             static uint16_t classes[2 * MAXO];
             for (unsigned t = 0; t < MAXO; t++) {
                 const Perl_ppaddr_t pp = goperl_pp_original(t);
-                const Perl_check_t ck =
-                    PL_check[t] == goperl_newop_tramps[t] ? g_newop_orig[t] : PL_check[t];
+                const Perl_check_t ck = goperl_check_own(t);
                 unsigned p = 0, c = 0;
                 while (goperl_pp_original(p) != pp) p++;
-                while ((PL_check[c] == goperl_newop_tramps[c] ? g_newop_orig[c] : PL_check[c]) != ck)
-                    c++;
+                while (goperl_check_own(c) != ck) c++;
                 classes[t] = (uint16_t)p;
                 classes[MAXO + t] = (uint16_t)c;
             }
```
