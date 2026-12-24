# Contributing

Maintained by **Fırat Coşkun** (kettipcimm@gmail.com), who is who to ask
when something below is unclear or looks wrong. Security reports go to
the same address and not to a public issue — `SECURITY.md` says why.

## Before anything else: the licence agreement

Contributions require agreeing to `CLA.md`. Read it — particularly the
first section, which says plainly why it exists, including the reason
most projects leave out: it keeps the project's future licensing
decisions possible.

To sign, add a row to `CLA-SIGNATURES.md` in your first pull request and
say in the pull request that you have read and agree. Once is enough.

If you would rather your work could never appear in a version offered
under commercial terms, please do not sign. That is a reasonable position
and an unsigned pull request will simply be declined rather than argued
with.

## What this project asks of a change

More than most, and it is better to know before you start than after.

**A change is not finished when it works.** It is finished when:

1. It has tests, and `go test -race ./...` is clean.
2. It has been verified against the real dependency — a real PostgreSQL,
   a real headless browser, real concurrent load — and not against a
   fake. `internal/testdb` exists because a suite whose fixture was more
   privileged than production hid three real bugs; its package comment
   lists them.
3. Every check it adds has been mutation-tested: break the thing on
   purpose, watch the test go red, put it back. A test that stays green
   when the code is broken is worse than no test, because it is believed.
4. The reasoning is written down — in the code where a reader would ask
   "why like this", and in `NOTES.md` when the answer took measuring.

**Comments say why, not what.** The code already says what. A comment
that describes a hole that does not exist teaches readers to disbelieve
the ones about holes that do.

**Measure, do not assume.** Almost every defect this project has found
was found by running something rather than by reading it. When a comment
in this codebase states a number, that number was measured.

## Running the tests

The unit suite needs nothing:

```
go test -race ./...
```

The integration suite needs a PostgreSQL with the schema applied and the
five roles created, which `release/install.sh` sets up. Each suite
connects as the role its production code uses:

```
export CA_SUPERUSER_DSN="postgres://postgres@localhost:5432/analytics"
go test -tags integration ./...
```

`go test` caches results, and its cache cannot see a change you made to
the database. Use `-count=1` whenever the thing you changed is database
state.

**Read [`PRENSIPLER.md`](PRENSIPLER.md) before a change that touches
sign-in, permissions, the database or what a page claims.** Twelve rules,
in Turkish, starting with "never trust the client", and the tests that
hold each one.

## The gate

Run it in one command:

```
export CA_SUPERUSER_DSN="postgres://postgres@127.0.0.1:5432/analytics?sslmode=disable"
./release/gate.sh          # everything that needs no database
./release/gate.sh --all    # plus the release and integration halves
```

**`--all` needs `CA_SUPERUSER_DSN` and refuses to start without it.** The
integration fixtures delete the rows they wrote as the schema's owner -
panel accounts, log lines - and without that connection the cleanup
skips silently, because `go test` prints a test's log lines only when
that test fails and the one leaving the row behind is the one that
passed. The next test in the same run then collides with the leftover
("that email address is already registered") and the gate reports
thirty-odd failures across five packages that look like product defects
and are not. It is refused up front rather than warned about, so the
answer costs one line instead of ten minutes.

**Two of these steps are not `go test`, and those are the two that catch
people.** gosec and deadcode need a tool installed, so they never run by
accident - a package was once pushed on the strength of a clean
`go test ./...` and the gate went red on gosec. "The suite is clean" was
true and was not the claim that mattered.

release/gate_test.go holds the script and the workflow together: every
analyser CI installs, the script installs, at the same pinned version.

What CI runs, and what a pull request has to pass:

```
gofmt -l .
go build ./... && go vet ./...
go test -count=1 -race ./...
CA_BROWSER_TEST=1 go test -tags integration -race -count=1 ./...
for tag in loadtest network release e2e docker systemd mailserver; do go vet -tags "$tag" ./...; done
gosec    ... | go run ./internal/sast/cmd/sastdiff    -report gosec.json
deadcode ... | go run ./internal/sast/cmd/deadcodediff -report deadcode.txt
```

**What the gate runs and a pull request does not.** `./release/gate.sh
--all` also runs `go test -tags release ./release/` - 43 tests, 94
seconds, and the 28 in `release/install_test.go` are the ones that read
`install.sh`. CI does not: it vets that tag but does not test it, and
`nightly.yml` runs the tests once a day on `main`. So a change that
breaks the install script goes green on the pull request and red the
next night.

That line used to sit in the block above, which said CI ran it. It did
not, and nothing noticed, so `internal/docs/citags_test.go` now holds
the block and the workflow together: a `go test -tags X` the document
claims CI runs has to appear in `ci.yml`.

## The nightly, run by hand

The gate does not include these; the nightly does, and the nightly is
the only thing that runs them. Two defects hid behind that for months -
see PLAN's N group - so they are written down here rather than left to
whoever thinks to look at the workflow file.

```
export CA_SUPERUSER_DSN="postgres://postgres@localhost:5432/postgres"
go test -tags e2e    -count=1 -timeout 20m ./e2e/   # the tarball install
go test -tags docker -count=1 -timeout 30m ./e2e/   # the image and compose
```

The mail suite needs root and two packages, `postfix` and `dovecot-core`
(2.3). It runs both from a temporary directory on ports of its own and
leaves the machine's mail setup alone:

```
go test -c -tags mailserver -o mail.test ./internal/mail/
sudo ./mail.test -test.run RealPostfix -test.v      # about 20 seconds
```

**The systemd suite is not in that list on purpose.** `-tags systemd`
installs the product for real - root, `/opt`, `/etc`, units started by
systemd - and does not put the machine back. It refuses to run without
`CA_SYSTEMD_TEST=1`, root and systemd as PID 1, and it is meant for the
nightly's throwaway runner only; the job in `nightly.yml` shows the
whole invocation, including the two signed packages it needs.

**Behind a TLS-terminating proxy**, the image build needs the network's
CA or `apk` cannot reach Alpine's repositories:

```
export CA_BUILD_EXTRA_CA=/path/to/ca-bundle.crt
```

The Dockerfile takes it as an optional build secret and the test passes
`--network host` alongside it. Without the variable nothing is passed
and the build behaves as it always did, so this costs nothing on a
machine that does not need it.

**Both of these run install.sh for real**, as whatever user you are. That
is the point: two of the three defects the N group found were invisible
to anybody running as root, and one of them was invisible to anybody
whose machine had already created the directory by hand.

**Copy the integration line exactly.** It used to be written here without
`-race` and without the browser flag, while CI ran both — so a change
could be gated locally against a weaker command than the one that
decides, and "the gate is green" meant two different things depending on
who said it.

The last two compare against committed baselines rather than failing on
every finding. Both have their own file explaining what to do when they
go red; neither is a list to silence something in.

## Things that will not be accepted

From `PLAN.md`'s permanent rules, and they are not negotiable:

- A "run SQL" box, a free-text configuration field, a shell command, or a
  restart that takes a command string.
- Any operation whose parameter is code, a query, a file path, or a
  hostname the deployment will connect to.
- A panel that can reach the analytics tables. The panel's database role
  holds no privilege on them, deliberately, and no feature is worth
  changing that.
- A test fixture more privileged than production.

## Releases

`VERSIONING.md` has the scheme and, more usefully, when a version is cut:
**on a completed phase, not on a commit**. `CHANGELOG.md` is the record,
and every entry has to answer the question a release note is actually
read for - whether the person installing it has to do anything.

Two numbers, and conflating them is the easy mistake: the build version
(`v0.9.0+L3`) is what people say out loud, and the schema version
(`internal/schemaver.Version`, an integer) is what the upgrade machinery
in L1-L3 acts on. They move independently.

## Documents

`PLAN.md`, `NOTES.md`, `SOZLUK.md`, `KURULUM.md`, `VERSIONING.md` and
`CHANGELOG.md` are Turkish;
`README.md`, the code and its comments are English. Several tests in
`internal/docs` check that the Turkish files are not corrupted and that
every document reference resolves, so a link to a file that does not
exist fails the build rather than the reader.
