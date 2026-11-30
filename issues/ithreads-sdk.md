# WIP: XS SDK as a MULTIPLICITY + USE_ITHREADS perl

Work in progress on branch `fix/per-instance-my-cxt` (base 2257a10). The
`ithreads-sdk*.md` files in `issues/` are a snapshot of the plan and state.
Remove them before the PR.

## Goal

Native XS modules (DBI, ...) work in instances made by `Perl.Clone` (PSGI
workers >= 2): the SDK presents MULTIPLICITY + PERL_IMPLICIT_CONTEXT +
USE_ITHREADS to native code, and a clone is a new ithreads thread to modules.

## Decisions

- pTHX carries the instance (= PERL_GET_CONTEXT). Long names drop the
  interpreter argument (GOPERL_THX_DROP / GOPERL_LONG_CALL).
- Clone: svt_dup for MGf_DUP magic, CLONE methods of every package (own CLONE
  or via @ISA), real MUTEX/COND, per-instance MY_CXT, CLONE_PARAMS.
  CLONE_SKIP is not supported.
- perl.wasm stays non-threaded. Pad slots that threaded code reads
  (`PAD_SVl(op_padix)`, `op_rclass_targ`, multideref `pad_offset`) are made by
  perl.wasm at compile time, as threaded perl does ("A'"). The SDK does not add
  pad slots at run time. An ithreads build of perl.wasm was rejected.
- threads / threads-shared (CPAN) only need to compile. Their XS is never
  loaded at run time (useithreads is undef in Config).
- XS ABI 43 -> 44.
- Release chain: perl-wasm -> perlwasm2go -> go-perl. The maintainer releases.

## perl-wasm side (`ithreads-sdk-perl-wasm-patch.md`)

The patch is against perl-wasm origin/main a8a77be (`perl.cc` only). The
working copy is perl-wasm `.claude/worktrees/padslots`, branch
`feat/compile-time-padslots`.

- Slots come from `pad_alloc(type, SVf_READONLY)` with the name
  `&PL_padname_const`, shared by cv_clone and pad_push. The op holds a ref on
  the pad. Slots are made only while compiling (`goperl_padslot_can`).
- Where slots are given:
  - PL_check wrappers, one per type (template table), for OP_GV / GVSV /
    AELEMFAST / RCATLINE / METHOD / RV2SV / RV2AV / RV2HV / RV2GV / RV2CV,
    including the first kid after the checker.
  - `goperl_newop_dispatch`, before native checkers.
  - The PL_rpeepp wrapper, for multiderefs on the chain. The walk is
    `goperl_op_next_walk`, Brent cycle detection with no allocation.
  - The PL_peepp wrapper: a tree walk for ops native code built or retyped.
- Give-back: in PL_opfreehook and `goperl_op_released`. `Perl_pad_swipe` is
  used while the pad is in use; otherwise the slot holds a PADTMP undef.
- Op record words: GOPERL_OPREC_SLOT (= AUX_N) and GOPERL_OPREC_PADLIST_ID
  (= AUX) for SVOP / METHOP. INTERNAL 66 GOPERL_INT_MDEREF_SLOTS returns
  `[id][n][ix...]`.

## go-perl side (this commit)

- `xs/sdk/include/perl.h`:
  - Reading slots: op_padix, op_rclass_targ, multideref pad_offset.
  - `goperl_padslot_flush`: a store into a slot of the pad in use (pad of
    PL_compcv, or find_runcv at its depth) is moved into the op at write-back.
  - `goperl_opreg_sync` runs before every op write-back.
  - SvMAGIC views per value.
  - Op mirrors: the per-op pp hook is patched; `__goperl_pp_invoke` hands the
    module its own op.
  - MY_CXT per instance.
  - Pointer tables: real `ptr_table_*`. A NULL table (`PL_ptr_table`) maps to
    the same address.
  - Compile-only threads support: `thread.h`, PL_threadhook / lockhook /
    sharehook, `struct goperl_interp`, PL_psig_ptr croaks.
- Other SDK headers: `goperl_perlapi.h`, `goperl_compiler.h`, `perliol.h`,
  `XSUB.h`, `goperl_longnames.h`, `goperl_entry.c`.
- `xs/xs.go`, `xs/entry.go`: `__goperl_svt_dup_invoke` is required; dupMagic.
- `perl.go`: CLONE methods in Clone.
- Tests, in `xs/native_*_test.go`:
  - MY_CXT, clone hooks, padop, padslot compile, method redir hook, SvMAGIC
    views, trampoline op.
  - `xs/testdata/perlapi/PerlAPI.c`: the BEGIN fold fixture uses SAVECOMPPAD +
    PAD_SET_CUR_NOSAVE.

### Building locally

go-perl needs the perl.wasm built from the patch. Until perlwasm2go is
released with it, add a temporary replace. Do not commit it.

```
replace github.com/goccy/perlwasm2go => <perl-wasm worktree>/build/wasm2go/internal/internal/wasm2go
```

To build perl.wasm, run this in the perl-wasm worktree with wasmify v0.7.3 on
PATH:

```
WASMIFY_NON_INTERACTIVE=1 wasmify wasm-build --optimize --non-interactive \
  && make wasm-imports && rm -rf build && buf generate --timeout 0 && make bundle-gomod
```

The build modifies `wasmify.json` and the `perl5` submodule. Do not commit
those.

## Verified

- Change reviews: three rounds plus one for the Brent walk, all adversarial.
  Every finding was fixed or recorded below.
- `go test ./...` with the patched perl.wasm: 9/9 packages ok (darwin/arm64).
- Tests of the 15 CPAN dists that had regressed (Linux): 12 pass.
  - Clone fails only its RSS-threshold leak tests. Under the same conditions
    v0.3.0 shows larger deltas, and warm runs show no leak.
  - threads and threads-shared build and pass.
- Linux, 132 dists with USE_ITHREADS code or depending on it: 130 pass. Clone
  and Config-AutoConf fail; Config-AutoConf also fails on v0.3.0.
- isucon13 PSGI app with 14 workers on the dev build: 1000/1000 requests.
- Compile cost (pure Perl, no XS):
  - Loading 29 core modules: no visible difference.
  - Worst case, 5000 packages in one eval: +30-45%.
  - Peak RSS: +7 MB.
  - Profile: about half of the cost was a per-call std::unordered_set (now
    fixed). The rest is pad name lookups (S_pad_findlex) over longer pad name
    lists, the same as threaded perl.
- Full CPAN survey, same settings as the v0.3.0 run (16 jobs, 1 cpu,
  1500 MB, test limit 5m):
  - pass 13,627 vs 13,718 on v0.3.0.
  - 210 dists pass on v0.3.0 and not here (`ithreads-sdk-survey-lost.md`); 119
    pass here only.
  - Not triaged yet. About 25 are stale infra failures (disk full during the
    run) that the rerun did not reschedule, and 52 are blocked by others.

## Known limitations

1. A store into the slot of a pad that is not in use (another sub's pad via
   PadlistARRAY) is not carried to the op.
2. The op is shared by a closure's clones. A store through one clone's pad
   changes the op for all of them.
3. Ops native code makes at run time (outside compilation) get no slot.
4. A native store to an SVOP's op_padix is not carried to the op.
5. A nulled op keeps its slot until it is freed.

## Recorded, not fixed

- `goperl_padslot_rpeep` is O(n x depth) when rpeep's defer queue overflows.
  This costs time only.
- `PL_ptr_table` is one weak variable per module image, not per instance.
- A nested native call during `goperl_svmagic_writeback_at` can reorder the
  view list mid-loop.
- Op mirrors are never removed. A module op that is gone while its mirror
  still runs would dangle.
- ZMQ-Raw t/09-proxy.t hangs. The SDK says USE_ITHREADS while Config says
  useithreads is undef, so the module takes its threaded path.

## Remaining work

| # | Task | State |
|---|------|-------|
| 1 | Triage the 210 dists in `ithreads-sdk-survey-lost.md` (see the steps below) | not started |
| 2 | Static-build survey; Linux non-root `go test ./...` | not started |
| 3 | Design decisions (below) | waiting on the maintainer |
| 4 | Remove `issues/ithreads-sdk*.md`. Split the commits/PRs. Grep for internal names. Ask before opening PRs (perl-wasm first) | not started |
| 5 | After perlwasm2go is released: drop the replace, compare the perl.wasm hash, rerun downstream tests on all platforms | not started |

Steps for task 1:

1. Rerun all 210 with a separate run name (fewer jobs) to separate load and
   infra failures from real ones.
2. Compare the rest against v0.3.0 logs. The `cpancompat:gperl-v0.3.0` image
   has to be rebuilt: it was removed to free disk space.
3. Fix the regressions.

Design decisions still open (from the PR-wide review):

1. Install the perl.cc slot machinery always, or only when native modules are
   in use (cost above).
2. How to split the PRs: context; MY_CXT + Clone; pad slots; CPAN fixes.
3. Clone policy: whether a dying CLONE makes Clone fail; CLONE_SKIP.
4. `sv_dup_inc`: whether it stays identity without a refcount increment.
5. Modules that branch on USE_ITHREADS while Config says no threads
   (ZMQ-Raw).
