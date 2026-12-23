#!/bin/sh
# The image's six entry points, plus the one-time install.
#
# `docker run … collector` starts the collector with the config the init
# step wrote. `docker run … init` is that init step. Anything else is
# executed as given, so `docker run … psql "$DSN"` and
# `docker run … devpass` both work without this script having to know
# about them.
#
# POSIX sh, not bash: the runtime image is alpine and adding bash to it
# for one dispatcher would be a package nobody asked for.
set -eu

CONF_DIR="${CA_CONF_DIR:-/etc/crucible-analytic}"

usage() {
    cat >&2 <<'USAGE'
crucible-analytic — one image, six entry points.

  init             create the roles, apply the schemas and the grants,
                   write the configuration files, once. Needs
                   SUPERUSER_DSN and DB_NAME.
  collector        the TLS proxy that fingerprints every connection
  beacon           the endpoint the page snippet posts to
  analytics-api    the read-only HTTP API
  panel            the customer's web interface
  upgrader         applies a schema upgrade the panel has asked for.
                   Polls; there is no systemd timer in a container, so
                   this one runs as a long-lived service like the rest.
  devpass          hash a developer password, or generate an ip_hash_key

Anything else is run as a command, so `psql "$DSN"` works too.

Each service reads /etc/crucible-analytic/<name>.toml. Give a different
path by passing -config yourself; the arguments after the service name
are handed to it unchanged.
USAGE
    exit 64
}

# run_service starts one binary against its configuration file.
#
# The config path is supplied only when the caller has not given one, so
# `collector -config /somewhere/else.toml` still does what it says - and
# only when the caller wants the service to *start*. `collector -version`
# is the question somebody asks when a container will not come up, so it
# must not need a configuration file to answer: the first version of this
# refused to run it, which is precisely backwards.
run_service() {
    binary="$1"
    config="$2"
    shift 2

    for arg in "$@"; do
        case "${arg}" in
            -config|--config|-version|--version|-h|-help|--help)
                exec "${binary}" "$@" ;;
        esac
    done

    [ "${binary}" != collector ] || wait_for_init collector.toml

    if [ ! -f "${config}" ]; then
        # The likeliest failure on a fresh stack, and worth naming: the
        # service started before the init did, or the volume that holds
        # the configuration is not mounted. A "file not found" from a Go
        # flag parser would send somebody looking in the wrong place.
        echo "crucible: ${config} does not exist." >&2
        echo "  Either the one-time \`init\` has not run, or ${CONF_DIR} is not mounted." >&2
        exit 78
    fi
    exec "${binary}" -config "${config}" "$@"
}

# ours says whether a file is one this container's init is writing, see
# the marker in do_init.
ours() {
    [ -f "${CONF_DIR}/$1" ] && grep -qx "$1" "${CONF_DIR}/.init-pending" 2>/dev/null
}

# wait_for_init holds the collector until its file is written and adapted.
# compose does not make it wait (the site must not depend on init), and a
# new stack's file says example-site for a moment: every row recorded under
# that name would be somebody else's. A stack that has its file never waits.
wait_for_init() {
    waited=0
    trap 'exit 143' TERM
    until [ -f "${CONF_DIR}/$1" ] && ! ours "$1"; do
        [ "${waited}" -ne 0 ] || echo "crucible: waiting for init to finish ${CONF_DIR}/$1" >&2
        # run_service says what is missing, better than waiting for good.
        [ "${waited}" -lt "${CA_INIT_WAIT:-300}" ] || break
        waited=$((waited + 1))
        sleep 1
    done
    trap - TERM
}

# from_env <variable> <value> <file> <key> says whether a value out of
# .env goes into the file: yes when the file is new, yes when .env has
# changed since the last init, no otherwise.
#
# A stack from before this was recorded has nothing to compare with. Then
# the file wins and a difference is said out loud, because one of the two
# is not what this deployment is doing. CA_TRUSTED_PROXIES is newer than
# the record, so on such a stack it can only be something .env just gained.
from_env() {
    [ -n "$2" ] && [ -f "${CONF_DIR}/$3" ] || return 1
    ours "$3" && return 0
    if [ -f "${CONF_DIR}/.init-env" ] || [ "$1" = CA_TRUSTED_PROXIES ]; then
        [ "$(sed -n "s|^$1=||p" "${CONF_DIR}/.init-env" 2>/dev/null)" != "$2" ]
        return
    fi
    if ! grep -E "^$4 = " "${CONF_DIR}/$3" | grep -qF "\"$2\""; then
        echo "== $1 is \"$2\" and $3 says something else in $4. The file was left as it is;"
        echo "   edit it if .env is the one that is right."
    fi
    return 1
}

# toml_list turns "172.18.0.1, 10.1.0.0/24" into a TOML list, and refuses
# what is not an address or a network. A /0 is refused too: whoever is
# trusted says what a visitor's address is, so trusting everybody hands
# the login throttle and the numbers to anybody who sends a header.
toml_list() {
    list=""
    for entry in $(printf '%s' "$1" | tr ',' ' '); do
        if ! printf '%s\n' "${entry}" | grep -qE '^[0-9A-Fa-f]*[.:][0-9A-Fa-f.:]*(/[0-9]+)?$' ||
           printf '%s\n' "${entry}" | grep -qE '/0+$'; then
            echo "crucible: TRUSTED_PROXIES in .env: \"${entry}\" is not the address or the network of a proxy." >&2
            return 1
        fi
        list="${list:+${list}, }\"${entry}\""
    done
    printf '[%s]' "${list}"
}

# do_init runs the installer once, then adapts what it wrote to the fact
# that this is a container.
#
# install.sh is the same script a hand-installed server runs, and that is
# deliberate: one installer, exercised by everybody, rather than a second
# container-shaped one that drifts. It already does the right thing here -
# its systemd block is guarded on /etc/systemd/system existing, which it
# does not in this image, so no unit files and no useradd.
#
# Three things afterwards are genuinely container-specific.
do_init() {
    : "${SUPERUSER_DSN:?set SUPERUSER_DSN to a superuser connection}"
    DB_NAME="${DB_NAME:-analytics}"
    trusted="$(toml_list "${CA_TRUSTED_PROXIES:-}")"

    # Where the *services* will reach the database, which is not
    # localhost here. Taken from SUPERUSER_DSN rather than from a second
    # variable: whoever ran init already had to say where the database
    # is, and a second place to say it is a second place to get it wrong.
    #
    # Passed in rather than patched afterwards, because install.sh
    # connects with each DSN it writes to check that the file is usable -
    # and a DSN still saying localhost fails that check inside a
    # container, correctly and confusingly.
    db_host="$(printf '%s' "${SUPERUSER_DSN}" | sed -E 's|^[a-z+]+://||; s|^[^@]*@||; s|[/?].*$||')"

    # Which files are this container's to adapt: the ones that are not
    # there yet, plus the ones an init that died half way through left
    # unadapted.
    #
    # This runs on every `docker compose up` that replaces the image, and
    # the configuration lives in a volume that outlives it. The
    # adjustments below used to be applied to every file every time, so an
    # image update put back what somebody had edited: a second site added
    # to the beacon's list was gone, and the beacon refused its events.
    #
    # Written down before install.sh creates anything, and removed after
    # the last adjustment - a file that exists and still says 127.0.0.1 is
    # exactly what a half-finished first run looks like, and it must not
    # be taken for somebody's choice.
    pending="${CONF_DIR}/.init-pending"
    for f in collector.toml beacon.toml analytics-api.toml panel.toml upgrader.toml; do
        [ -f "${CONF_DIR}/${f}" ] || printf '%s\n' "${f}" >> "${pending}"
    done

    SUPERUSER_DSN="${SUPERUSER_DSN}" DB_NAME="${DB_NAME}" DB_HOST="${db_host}" \
        CONF_DIR="${CONF_DIR}" PREFIX=/opt/crucible-analytic \
        LOG_DIR=/var/log/crucible-analytic STATE_DIR=/var/lib/crucible-analytic \
        /opt/crucible-analytic/release/install.sh

    # 1. Logs to stdout.
    #
    # The file tree exists because a hand-installed server has no
    # journald guarantee and somebody has to be able to read yesterday's
    # errors. A container's platform contract is the opposite: whatever
    # goes to stdout is collected, rotated and shipped by the thing
    # running the container, and a log file inside a container is a log
    # file that disappears with it.
    #
    # logging.Config treats an empty dir as "stderr only", so this is a
    # supported setting rather than a container-only code path.
    for f in collector.toml beacon.toml analytics-api.toml panel.toml upgrader.toml; do
        ours "${f}" || continue
        # Any directory, not one spelled-out path. The first version
        # matched one spelled-out path, so the day that default
        # moved the substitution would have stopped matching and every
        # container's panel would have gone back to trying to write a
        # tree it cannot create - silently, because a sed that matches
        # nothing succeeds.
        #
        # In [logging] and nowhere else: [backup] has a `dir` too.
        sed -i -E '/^\[logging\]/,/^\[/ s|^([[:space:]]*)dir = "/var/log/[^"]*"$|\1dir = ""|' "${CONF_DIR}/${f}"
    done

    # 2. Listen on the container's own address, not its loopback.
    #
    # This is the one place where a container reverses a security
    # decision, so it is worth being explicit about what replaces it.
    #
    # On a server, `listen_addr = "127.0.0.1:8082"` is the control: the
    # read API is unreachable from the network and a reverse proxy in
    # front of it terminates TLS. Inside a container, 127.0.0.1 is that
    # container alone - the panel in the next container cannot reach it,
    # and the service is not merely protected but useless.
    #
    # What replaces the loopback bind is the compose network: these ports
    # are reachable from the other services and from nowhere else, because
    # nothing publishes them to the host. That control lives in the
    # compose file rather than here, which is why the compose file says so
    # in as many words. Publishing 8082 to the host would hand the read
    # API, bearer token and all, to the internet.
    for f in beacon.toml analytics-api.toml panel.toml; do
        ours "${f}" || continue
        sed -i -E 's|^listen_addr = "127\.0\.0\.1:|listen_addr = "0.0.0.0:|' "${CONF_DIR}/${f}"
    done

    # 3. Where the other containers are.
    #
    # The database half is handled above by DB_HOST. What is left is the
    # panel reaching the read API over HTTP, for the same reason: the
    # example says 127.0.0.1, which inside the panel's container is the
    # panel.
    if ours panel.toml; then
        sed -i -E "s|^analytics_api_url = \"http://127\.0\.0\.1:([0-9]+)\"|analytics_api_url = \"http://${CA_API_HOST:-analytics-api}:\\1\"|" \
            "${CONF_DIR}/panel.toml"
    fi

    # The same address once more, in [service_urls]: the setup wizard asks
    # it whether the API is up, and the handover waits for the answer. Put
    # right in every panel.toml and not only a new one, because stacks were
    # set up with it wrong and nothing can answer there.
    sed -i -E "s|^api = \"http://127\.0\.0\.1:8082/healthz\"|api = \"http://${CA_API_HOST:-analytics-api}:8082/healthz\"|" \
        "${CONF_DIR}/panel.toml"

    # What only the operator knows: which site this stack is for, and
    # what the collector proxies to. Both are irreversible in different
    # ways - every stored row is keyed by the site id, and a wrong
    # backend means the customer's visitors get nothing - so neither is
    # guessed and neither is defaulted. Absent, the example's placeholder
    # stays and the service says what is wrong with it.
    #
    # Unlike the adjustments above these can change later, because .env is
    # where the operator says them. So each is written when the file is
    # new or when .env itself says something new, and not merely because
    # an init ran: a site or a backend edited in the file stays.
    if from_env CA_SITE_ID "${CA_SITE_ID:-}" collector.toml site_id; then
        sed -i -E "s|^site_id = \".*\"|site_id = \"${CA_SITE_ID}\"|" "${CONF_DIR}/collector.toml"
    fi
    if from_env CA_SITE_ID "${CA_SITE_ID:-}" beacon.toml sites; then
        sed -i -E "s|^sites = \[.*\]|sites = [\"${CA_SITE_ID}\"]|" "${CONF_DIR}/beacon.toml"
    fi
    if from_env CA_BACKEND_ADDR "${CA_BACKEND_ADDR:-}" collector.toml backend_addr; then
        sed -i -E "s|^backend_addr = \".*\"|backend_addr = \"${CA_BACKEND_ADDR}\"|" "${CONF_DIR}/collector.toml"
    fi

    # The proxy in front of the panel and the beacon. The examples trust
    # loopback, which on a server is where the proxy is and in here is
    # nobody - the right answer until the operator names one, because
    # whoever is trusted decides every visitor's address.
    for f in beacon.toml panel.toml; do
        if from_env CA_TRUSTED_PROXIES "${CA_TRUSTED_PROXIES:-}" "${f}" trusted_proxies; then
            sed -i -E "s|^trusted_proxies = \[.*\]|trusted_proxies = ${trusted}|" "${CONF_DIR}/${f}"
        fi
    done

    # What .env said this time, for the next run to compare against, and
    # then the marker goes: from here on the files are the operator's.
    printf 'CA_SITE_ID=%s\nCA_BACKEND_ADDR=%s\nCA_TRUSTED_PROXIES=%s\n' \
        "${CA_SITE_ID:-}" "${CA_BACKEND_ADDR:-}" "${CA_TRUSTED_PROXIES:-}" \
        > "${CONF_DIR}/.init-env"
    rm -f "${pending}"

    echo "== container adjustments applied (stdout logging, container-local bind, service hostnames)"
}

[ $# -ge 1 ] || usage

command="$1"
shift

case "${command}" in
    init)           do_init ;;
    collector)      run_service collector      "${CONF_DIR}/collector.toml" "$@" ;;
    beacon)         run_service beacon         "${CONF_DIR}/beacon.toml" "$@" ;;
    analytics-api)  run_service analytics-api  "${CONF_DIR}/analytics-api.toml" "$@" ;;
    panel)          run_service panel          "${CONF_DIR}/panel.toml" "$@" ;;
    # No -once here, and that is the difference from a server.
    #
    # On a machine with systemd the upgrader is a one-shot run by a
    # timer, so nothing holds a DDL connection open between upgrades. A
    # container has no timer, and the alternative - a restart-always
    # container that exits every thirty seconds - is a crash loop as far
    # as every orchestrator's health reporting is concerned. So here it
    # polls in-process, on interval_seconds.
    upgrader)       run_service upgrader       "${CONF_DIR}/upgrader.toml" "$@" ;;
    devpass)        exec devpass "$@" ;;
    -h|--help|help) usage ;;
    *)              exec "${command}" "$@" ;;
esac
