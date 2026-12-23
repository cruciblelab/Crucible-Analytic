#!/bin/sh
# Restart the services this machine runs. Nothing else, and nothing from
# anywhere.
#
# Started by crucible-restart.service, which is started by
# crucible-restart.path when the upgrader touches a file. This script
# reads no arguments, no environment and no file: every name it acts on
# is written below, or is a crucible-collector unit systemd itself lists,
# and only root adds one of those.
#
# # Why it takes no input
#
# The process that triggers it is the upgrader, which fetches archives
# from an address in a config file. If the request said which units to
# restart, then owning the upgrader would mean choosing what root runs.
# It says nothing, so owning the upgrader means being able to cause this
# exact restart - which is a thing anybody with the machine can already
# do.
#
# *Bir isteğin taşıdığı her alan, onu yazana verilmiş bir yetkidir.*
#
# # Restart, never stop
#
# `systemctl restart` starts a unit that is not running. There is no
# path through this script that leaves a service down: no stop, no
# disable, no mask. An enabled unit that was deliberately stopped will be
# started by this, which is the right trade - the alternative is a script
# that can be used to keep a service down. One that is neither enabled nor
# running is not this machine's: a collector without a beacon does not
# get a beacon because it was updated.
#
# # What it does not decide
#
# Whether the new binaries work, and whether to put the old ones back.
# Both need the database - the heartbeat is what says a service came
# back rather than merely started - and this script deliberately has no
# database credentials. The upgrader watches, and rolls back if it has
# to. See internal/relupdate/restart.go.
set -eu

UNITS="crucible-collector crucible-beacon crucible-analytics-api crucible-panel"

# The doorbell is cleared first, not last.
#
# Cleared afterwards, a restart that failed halfway would leave the file
# in place; the .path unit fires on modification, so it would not
# re-trigger, and the file would sit there looking like a pending
# request nobody served. Clearing first means the state on disk always
# reads "no request outstanding" while one is being served.
rm -f /run/crucible-analytic/restart-please

# Which of them this machine runs, plus every other collector: one per
# site, crucible-collector@<site>. Those are asked of systemd rather than
# written here, because a collector this list does not know keeps the old
# binary while the page says the update is installed.
#
# --all, so one that is failing right now is there too. An enabled unit is
# loaded for as long as the target that wants it is.
others="$(systemctl list-units --all --plain --no-legend 'crucible-collector?*.service' |
          while read -r unit _; do printf '%s ' "${unit}"; done)"
set --
for unit in ${UNITS} ${others}; do
  if systemctl is-enabled --quiet "${unit}" 2>/dev/null ||
     systemctl is-active --quiet "${unit}" 2>/dev/null; then
    set -- "$@" "${unit}"
  fi
done
if [ $# -eq 0 ]; then
  echo "restart.sh: none of ${UNITS} is enabled or running on this machine; restarting nothing" >&2
  exit 1
fi

echo "restart.sh: restarting $*"

# One systemctl call rather than several.
#
# systemd orders them by their own After= relationships, which is what
# those declarations are for; sequential calls would impose this script's
# order instead, and this script does not know the dependency graph.
systemctl restart "$@"

# And say what is actually running, so journalctl carries the answer
# rather than only the request.
for unit in "$@"; do
  printf 'restart.sh: %-28s %s\n' "${unit}" "$(systemctl is-active "${unit}" || true)"
done
