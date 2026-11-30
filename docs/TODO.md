# Remaining work

Open work after v0.4.0 (2026-11-30). Items in the upstream repositories
(wasm2go, wasmify) are listed where they affect go-perl.

## Next steps

| Item | Repository | Notes |
|---|---|---|
| Re-measure CPAN coverage with v0.4.0 | go-perl-cpan-reports | Full survey of the reference set (14,437 distributions), then the static builds and their tests. Update the site and the numbers in README.md. Build the harness from a clean checkout of the commit used, so that `meta.json` records its revision (the static section published from v0.3.4 says `2f4e150 modified`). |
| Bazel captures lose their dependency steps | wasmify ([#69](https://github.com/goccy/wasmify/issues/69)) | See [wasmify #69](#wasmify-69). |
| Core XS modules shadow newer CPAN releases in static builds | go-perl | See [Static builds](#static-builds). |
| gperl on Windows | go-perl | Release archives exist for windows/amd64 and windows/arm64, but `gperl run` fails there: `internal/gperl/run.go` always sets `NativeModules`, and `xs` builds only on darwin and linux. Either stop shipping the Windows archives or make gperl run there (the other host settings — Fork, HostProcess, InheritDescriptors, Syslog — are unverified on Windows; CI only cross-builds windows/amd64). go-perl-action does not support Windows runners. |
| An action for `gperl image build` | go-perl-action | Not started. |
| Releases are public before they are attested | go-perl | `release.yml` runs goreleaser, which publishes at once, and attests afterwards. Until the attestation exists, `gh attestation verify` fails, so go-perl-action with `gperl-version: latest` fails for those minutes (it fails closed). Fix: goreleaser `release.draft: true`, attest, then publish the draft. |

## wasmify #69

`internal/buildjson/transient.go` `MarkTransientSteps` marks a step
`wasm_skip` when its output is missing and no surviving later step consumes
it. A Bazel capture lists the whole dependency graph (aquery), while
`bazel build` of a `cc_library` writes only that library's outputs, so almost
every dependency step is marked: the issue's project links 3 archives
instead of 353.

Proposed fix: a step is transient only when its output is missing **and**
either an input that no step produces is missing, or a step that produces one
of its inputs is transient. Two passes: forward taint from vanished source
inputs, then the existing reverse scan of consumers. Probes such as perl's
`tmp$$.c` stay skipped; Bazel's unbuilt dependencies are kept. Regression
test: a Bazel-shaped capture of two libraries (a depends on b, only a built).
Marking steps whose inputs vanished (the issue's second proposal) would still
mark Bazel's dependency archive steps, whose `.o` inputs were never built
either. perl-wasm is not affected (make build).

## gperl

### Bugs

- **Install-time steps never run.** gperl builds a distribution with `make` /
  `Build` and harvests `blib`; `make install` hooks do not run. XML::SAX
  writes `ParserDetails.ini` in its install target, so no parser is
  registered and XML::SAX::ParserFactory falls back to XML::SAX::PurePerl
  (WAP-SAXDriver-wbxml, XML-Validator-Schema).
- **Provides of modules outside `lib/`.** A distribution whose modules are not
  below `lib/` and whose META has no `provides` (Canary-Stability:
  `Stability.pm` at the top) gets no provides from `gperl mod tidy`, so the
  build order misses the edge (JSON-XS's `Makefile.PL` then fails to load
  Canary::Stability). cpanm / Parse::PMFile scan the whole distribution minus
  `no_index`. `buildSnapshot`'s include path also lists only trees built in
  earlier waves of the same call.
- **Configure-only prereqs and MYMETA.** An EUMM distribution's MYMETA carries
  only the configure requires its `Makefile.PL` passes, so a second
  `gperl mod tidy` can drop a configure-only prereq that META named. cpanm
  reads configure requires from META only. Fix: take the configure phase from
  META and the other phases from MYMETA.
- **Versioned sonames.** A soname with a version in its name
  (`libldap-2.5.so.0`) maps to `-lldap-2.5`, while the archive is `libldap.a`.
  Fix: name a library by the `lib<name>.so` in the search directories that
  resolves to the soname's file.
- **Mach-O cross-module symbols.** On darwin, `gperl build` of a module that
  uses another module's symbols fails to link (multidimensional +
  B-Hooks-OP-Check: undefined `_hook_op_check`): the Mach-O merge keeps only
  the entry table visible, and there is no Mach-O counterpart of the ELF
  import renaming. Needs its own design. `gperl run` works.
- **cpanfile `git` with an upper-case scheme.** `fetchGit` allows the http
  transport by `strings.HasPrefix(d.Git, "http://")`, while URL validation
  accepts `HTTP://`; such a loopback repository fails to clone (fails
  closed). Decide by `url.Parse(d.Git).Scheme`.
- **git submodules** of a cpanfile `git` source are not fetched (bare clone +
  `git archive`).
- **Toolchain install needs `xz`.** `gperl install toolchain` unpacks Zig with
  the external `tar -xf ….xz`, which fails where the `xz` command is missing
  (the official golang images).
- **`gperl test`, differences from prove.** Under `-T`/`-t` TAP::Harness moves
  PERL5LIB to `-I` and PERL5OPT to the command line (`_mangle_switches`);
  gperl does not. An escaped `\#` in a TAP line is read as a directive.
  `gperl test -j 0` returns exit status 1 where the test binary returns 2.
  The taint regex's `\s` lacks VT (`\x0b`), which Perl 5.18+ includes.
  PERL5LIB is joined with the host's list separator while the guest's
  `$Config{path_sep}` is `:` (a Windows host).
- **`gperl image build`.** An unsupported `-platform` architecture is reported
  as `GPERLOS=linux GPERLARCH=<arch>: …`, naming variables the user did not
  set. A wrong argument after `-psgi app.psgi --` prints the usage of
  `gperl psgi build`. Pushes to Docker Hub, ghcr.io, ECR and GCR are
  unverified against the real registries (the push-scope token for a
  repository that does not exist yet in particular). A binary built with a
  host gcc may need `libgcc_s.so.1`, which the loader check refuses; whether
  the default base image has it is unverified (`-base` works around it).
- **Build configuration.** `readBuildConfig` runs `go tool dist list` in
  `os.TempDir()`; a TMPDIR inside a Go module lets that `go.mod` choose the
  toolchain. Go variables other than GOOS/GOARCH/CGO_ENABLED (GOFLAGS,
  GOAMD64, GOARM, GOEXPERIMENT, GOTOOLCHAIN) still pass through to gperl's go
  commands. A `CC` that names no program makes a pure-Perl host build take
  cgo and fail in `go build`.
- **Extraction.** Trees extracted by gperl v0.3.1 or older stay cached without
  the newer link checks (`gperl clean` refreshes them). `copyTree` follows
  in-tree directory links without bounding the amount copied (a chain of
  links forming a DAG copies 2^n times). A top-level symlink to a directory
  (`D-1/t -> xt`) fails to copy with EISDIR.

### Static builds

- **Core XS modules shadow newer CPAN releases.** A static binary links
  perl's own Compress::Raw::Zlib, so a distribution that needs a newer CPAN
  release of it fails (IO-Compress, IO-Compress-Lzma, IO-Compress-Zstd).
- Weak undefined references and `STV_PROTECTED` definitions are not handled
  by the cross-module symbol renaming (rare in XS).
- When two modules of the dependency closure export a name a consumer uses,
  the distribution build fails; the error names one of them by map order
  (iterate `slices.Sorted(maps.Keys(imports))`).
- JSON-Hyper's bundled Module::Install 1.06 fails in `Makefile.PL`
  ("Undefined subroutine &Scalar::Util::refaddr").

### Known limitations

- A build for another target (GPERLOS/GPERLARCH) cannot load its
  dependencies' native modules while building (as with perl's own cross
  build).
- Static binaries: a boot-less library module (XS::Install `load_noboot`) is
  not linked; a module with `DT_NEEDED` on a shared library its distribution
  builds fails to link; a `.so` opened at run time from arch (CSS-Sass
  plugins) is not carried; a static executable cannot `dlopen` (FFI-Platypus
  bundles, Alien share-dir libraries); a Linux-built binary run on a
  case-insensitive file system fails to unpack when a distribution has
  case-only name collisions.
- The test binary leaves out `cpanfile`, `cpanfile.snapshot` and hidden
  entries, as a PSGI server does; a symbolic link to a directory in the
  project is a build error.
- Embedded trees carry no modification times, so the same project makes the
  same binary. Costs: Algorithm-VSM (skips files with `-M` > 0.00001) and one
  Clownfish-CFC test. The implementation with times is commit 0a6d0d7 (zip
  `FileInfoHeader` in `buildAppZip` plus `os.Chtimes` in the unpack loop),
  should this be reversed (for example for test binaries only).
- darwin: termios constants are the Linux values; SysV shared memory is
  unsupported (semaphores and message queues work); `getsockopt
  SO_ACCEPTCONN` fails with ENOPROTOOPT (as darwin's perl).
- Linux: `kill` of a process group whose leader's command was reaped reaches
  nothing (ESRCH).

## go-perl library

- The XS entry table is read before any ABI check: an embedder that registers
  an older table (fewer slots) through `xs.Register` reads past it. At the
  next ABI change, put the ABI or the slot count at the head of the table,
  and consider one resolver slot instead of a slot per libc function.
- `internal.UnpackTree(lib, "cpan")` is called from `cpanLibInc` and from
  gperl's `RunTestBinary`; share one memoized `internal.CPANLibDir()`.
- README: say that `gperl test` and the test binary put the dependencies on
  `-I` and PERL5LIB.
- Read-only stdlib mount: O_CREAT of a missing `x/` gives EACCES (Linux:
  EISDIR) and `Mkdir("strict.pm/")` of an existing file EACCES (Linux:
  EEXIST); `devNullFS.Access` answers nil for `dev` whatever the wrapped FS
  holds; on hosts other than darwin and linux the mounted files have device
  and inode 0, which File::Find's `follow` rejects.

## Tests

- `TestBuiltBinaryEndsWhileChildrenBlock` (internal/gperl): its script waits a
  fixed 0.3 s; failed once under load.
- `TestCreationModeFollowsUmask` (internal/gperl) fails in a container under
  docker's default seccomp profile; see the umask item under wasm2go.
- `TestUtimeSetsFileTimes` failed once on darwin under load; cause not found.
- `TestLibZipKeepsModes` cannot pass on a Windows host (`os.Chmod` sets no
  execute bits); CI tests only ubuntu and macOS.
- Untested paths: the test binary's `--in-process` and `-o`; the Build.PL
  configure step receiving `PERL5_CPAN(M|PLUS)_IS_RUNNING`; GOOS/GOARCH
  inherited during the `gperl mod` commands.

## Upstream items that affect go-perl

### wasm2go

- **Per-instance umask without `unshare(CLONE_FS)`.** When unshare is refused
  (docker's default seccomp), files are created on any thread with the host
  process's umask: a forked child that sets its own umask creates files with
  the parent's. Fix idea: create with the requested mode and set it to
  `perm &^ umask` afterwards, as the darwin path does.
- **Connect errors after EINTR.** A connect that fails after the guest's call
  ended with EINTR is cleared, and the host's blocking connect consumed
  `sk_err`, so the usual EINTR → poll → `getsockopt(SO_ERROR)` sequence can
  read 0 for a refused connection. After a host EINTR, the wait counts
  SO_SNDTIMEO again from its start (up to about twice the timeout).
- **darwin FIFOs.** A FIFO opened with O_NONBLOCK and read while a writer is
  open blocks instead of returning EAGAIN; `poll_oneoff` reports it always
  readable; darwin's poll does not report the last writer's close.
- **Guest threads.** A `proc_exit` or terminating `proc_raise` in a
  wasi-threads agent ends the whole host process instead of the instance.
- **memory64 SIMD.** The fused memory64 SIMD address computation has no carry
  check: an address near 2^64 wraps past the bounds compare. memory64
  accesses carry no bounds checks by design (no per-access cost is
  accepted), so any fix must cost nothing on the fast path.
- **pid tokens** are never reused, and the counter would wrap to negative
  numbers past the int32 maximum.
- **User database.** An `/etc/passwd` that cannot be read (EACCES) fails every
  lookup instead of falling through to `os/user`; on Windows `os/user` ids are
  SIDs, so every lookup is EIO.
- **CI.** `TestPerfGate` compares wall-clock timings against a fixed ratio and
  fails intermittently on shared runners; it needs a deterministic gate.
  `TestWasi_PollOfManyPipesOpensNoDescriptors` counts the whole process's
  descriptors and fails when earlier tests' finalizers close some meanwhile.

### wasmify

- The program link appends the bridge objects after the WASI emulation
  libraries, so a bridge definition of a function those libraries also define
  loses to the library copy; the library link already puts the libraries
  last.

## Coverage reports

- The static test harness records nothing when docker itself fails during a
  test run (`rec.Test` stays nil): no state says "not measured", and a resume
  does not rerun it. A state name is needed.
- A test closure that grows reruns the whole target, and targets whose tests
  will not run still wait for and build their test closure.
- No surveyed distribution has a dot in its name yet; check how Pages serves a
  dotted page name when one appears.
