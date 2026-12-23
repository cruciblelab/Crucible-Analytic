#!/usr/bin/env bash
# Checks a staged or unpacked package: that it carries nothing it must
# never carry, that every file in it is on its checksum list and matches,
# that it is the version it is called, and - given the public key - that
# the list is one we signed.
#
#	release/verify.sh dist/crucible-analytic-v0.4.1 [version]
#
# The refusals are the ones internal/relupdate makes before the panel's
# update button installs anything, so a package this accepts by hand is
# one the button would accept too.
#
# # What this proves when it came out of the package it checks
#
# That the package is whole. Not who made it: whoever changed the package
# could have changed this file as well. For that the signature has to be
# checked with something that did not come in the same archive -
# KURULUM.md section 3 gives the commands, and they need only openssl.
#
# Separate from build.sh on purpose, and the separation is not tidiness.
#
# A check that runs only inside the build can only ever see the files the
# build itself copied - so it verifies the script's own cp lines rather
# than the package. Pointed at a directory instead, it verifies whatever
# is actually there: a package somebody else built, a tarball unpacked
# from a download, or a stage that a later edit to build.sh has started
# sweeping something extra into.
#
# It is also the half a person can run without a Go toolchain, which is
# who receives a package rather than makes one.
set -euo pipefail

STAGE="${1:-}"
if [ -z "${STAGE}" ] || [ ! -d "${STAGE}" ]; then
  echo "usage: $0 <package directory> [version]" >&2
  exit 2
fi
STAGE="${STAGE%/}"

fail=0

# What must never be in a package. Patterns rather than a list of known
# files, because the risk is the file nobody thought to exclude.
while IFS= read -r -d '' f; do
  rel="${f#"${STAGE}/"}"
  case "${rel}" in
    ornek-yapilandirma/*.example.toml)
      # The examples are the point: they are what an operator copies.
      ;;
    *.log|logs/*|*/logs/*)
      echo "   collected data or logs: ${rel}" >&2; fail=1 ;;
    bot-data*|*/bot-data*|*botdata*.json)
      echo "   bot data (A10: ship the mechanism, not the data): ${rel}" >&2; fail=1 ;;
    *.toml)
      echo "   a real configuration file: ${rel}" >&2; fail=1 ;;
    *.key|*.pem|*.crt|*.p12|.env|*/.env)
      echo "   a credential or certificate: ${rel}" >&2; fail=1 ;;
    *.sql.gz|*dump*.sql)
      echo "   a database dump: ${rel}" >&2; fail=1 ;;
  esac
done < <(find "${STAGE}" -type f -print0)

if [ "${fail}" -ne 0 ]; then
  echo "   refusing to package" >&2
  exit 1
fi

# The same three refusals internal/relupdate makes, in the same order:
# a listed file that is missing or different, a file the list does not
# name, and anything that is not a plain file.
#
# The list being absent is a refusal too. Without one there is nothing to
# hold the files against, and "nothing to check" read as "checked".
if [ ! -f "${STAGE}/SHA256SUMS" ]; then
  echo "   the package carries no SHA256SUMS, so nothing in it can be checked" >&2
  exit 1
fi

odd="$(find "${STAGE}" ! -type f ! -type d -print -quit)"
if [ -n "${odd}" ]; then
  echo "   not a plain file, and a package holds nothing else: ${odd#"${STAGE}/"}" >&2
  exit 1
fi

( cd "${STAGE}" && sha256sum --quiet --strict -c SHA256SUMS ) || {
  echo "   checksums do not match the files" >&2
  exit 1
}

# sha256sum -c walks the list, so a file that is in the package and not on
# the list is one it never looks at. install.sh copies everything it finds
# in bin/, so that file used to be installed.
declare -A listed=()
while IFS= read -r line; do
  [ -n "${line}" ] || continue
  # "<64 hex>  <name>", or "<64 hex> *<name>" from a binary-mode run.
  name="${line:66}"
  listed["${name#./}"]=1
done < "${STAGE}/SHA256SUMS"
extra=0
while IFS= read -r -d '' f; do
  rel="${f#"${STAGE}/"}"
  case "${rel}" in
    # Neither can be on the list: one is the list, the other proves it.
    SHA256SUMS|SHA256SUMS.sig) continue ;;
  esac
  if [ -z "${listed["${rel}"]:-}" ]; then
    echo "   not on the package's own checksum list: ${rel}" >&2
    extra=1
  fi
done < <(find "${STAGE}" -type f -print0)
if [ "${extra}" -ne 0 ]; then
  echo "   everything we publish is on that list, so somebody else added these" >&2
  exit 1
fi

# The version, from the file on the list rather than from the name on the
# directory: a name is chosen by whoever hands the package over.
if [ -z "${listed[VERSION]:-}" ]; then
  echo "   the package does not say which version it is (no VERSION on its list)." >&2
  echo "   Packages up to and including v0.24.0+L4 are like this. Its files match its" >&2
  echo "   list; which release it is, only its own name says - and a name can be" >&2
  echo "   changed. The panel's update button refuses it for the same reason." >&2
  exit 1
fi
version="$(sed -n 's/^version: //p' "${STAGE}/VERSION")"
want="${2:-}"
if [ -z "${want}" ]; then
  case "$(basename "$(cd "${STAGE}" && pwd)")" in
    crucible-analytic-*) want="$(basename "$(cd "${STAGE}" && pwd)")"; want="${want#crucible-analytic-}" ;;
  esac
fi
if [ -z "${version}" ] || { [ -n "${want}" ] && [ "${version}" != "${want}" ]; }; then
  echo "   this is ${version:-an unnamed version}, not ${want:-a version}" >&2
  exit 1
fi

# And the signature.
#
#   no key given    the state is reported and is not an error: this also
#                   runs inside build.sh, where most builds are somebody
#                   checking that the bytes reproduce
#   a key given     somebody is asking whether this is ours, and every
#                   answer other than "yes, checked" is a refusal -
#                   unsigned included. That used to print "unsigned" and
#                   exit 0.
signature_state="unsigned"
[ -f "${STAGE}/SHA256SUMS.sig" ] && signature_state="signed, not checked (set CA_RELEASE_PUBKEY)"

if [ -n "${CA_RELEASE_PUBKEY:-}" ]; then
  if [ ! -f "${STAGE}/SHA256SUMS.sig" ]; then
    echo "   a public key was given and the package is unsigned" >&2
    exit 1
  fi
  # The tool beside this script, which is where a package puts it; a
  # source checkout has none there and builds it instead. Asked for its
  # version first, so "built for another architecture" does not come out
  # as "the signature is wrong".
  #
  # Beside this script and not inside the package being checked: an
  # installed release's copy checking the next one is a real check, and
  # the package's own copy checking itself is not.
  here="$(cd "$(dirname "$0")" && pwd)"
  sums="$(cd "${STAGE}" && pwd)/SHA256SUMS"
  if "${here}/../bin/releasesign" -version >/dev/null 2>&1; then
    check() { "${here}/../bin/releasesign" -verify "${sums}"; }
  elif [ -d "${here}/../cmd/releasesign" ] && command -v go >/dev/null; then
    check() { ( cd "${here}/.." && go run ./cmd/releasesign -verify "${sums}" ); }
  else
    echo "   the signature was not checked: there is no releasesign beside this script" >&2
    echo "   that runs on this machine. KURULUM.md section 3 does it with openssl." >&2
    exit 1
  fi
  if ! check >/dev/null; then
    echo "   the signature does not match this package" >&2
    exit 1
  fi
  signature_state="signed and verified"
fi

echo "   ${version}: nothing forbidden, every file listed and matching, ${signature_state}"
