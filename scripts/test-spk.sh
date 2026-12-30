#!/bin/bash
# Run a trusted local SPK in an isolated Linux VM with ports 9090 and 7890 free.
set -euo pipefail
umask 077
[[ $(uname -s) == Linux && $EUID != 0 && $# == 1 ]] || {
    echo "Run as a non-root Linux user: bash scripts/test-spk.sh <local.spk>" >&2
    exit 2
}
package=$(realpath "$1")
testdir=$(mktemp -d)
cd "$testdir"
export SYNOPKG_PKGDEST="$testdir/app target" SYNOPKG_PKGVAR="$testdir/var"
export SYNOPKG_PKGTMP="$testdir/tmp" SYNOPKG_TEMP_LOGFILE="$testdir/error.log"
export SYNOPKG_PKG_STATUS=INSTALL
ctl=./scripts/start-stop-status
exe="$SYNOPKG_PKGDEST/bin/mewbox"
credential=var/data/admin.json
cleanup() {
    local status=$?
    if ((status != 0)); then
        echo "SPK test failed during $stage (exit $status)" >&2
        if [[ -s "$SYNOPKG_TEMP_LOGFILE" ]]; then cat "$SYNOPKG_TEMP_LOGFILE" >&2; fi
    fi
    if [[ -e var/service.pid ]]; then
        "$ctl" stop || { echo "Check test process in $testdir" >&2; return 1; }
    fi
    cd /
    find "$testdir" -xdev -depth -delete
}
stage=extraction
trap cleanup EXIT
tar -xf "$package" --no-same-owner
unpack() {
    mkdir "$SYNOPKG_PKGDEST" "$SYNOPKG_PKGTMP"
    tar -xzf package.tgz -C "$SYNOPKG_PKGDEST" --no-same-owner
    [[ -x "$exe" ]]
}
stopped() {
    if "$ctl" status; then return 1; else [[ $? == 3 ]]; fi
}
start() {
    local pid ticks web proxy
    "$ctl" prestart
    "$ctl" start
    "$ctl" status
    WEB_PORT=9090 "$exe" health
    read -r pid ticks web proxy < var/service.pid
    [[ "$web" == 9090 && "$proxy" == 7890 && -r "/proc/$pid/environ" ]]
    if tr '\0' '\n' < "/proc/$pid/environ" | grep -E '^(wizard_|SYNOPKG_|TRIM_)' >/dev/null; then
        echo "Package environment leaked to the daemon" >&2
        exit 1
    fi
}
stop() {
    "$ctl" prestop
    "$ctl" stop
    stopped
    [[ ! -e var/service.pid ]]
}

stage=installation
mkdir "$SYNOPKG_PKGVAR"
unset wizard_admin_password
if ./scripts/preinst || env wizard_admin_password=short ./scripts/preinst; then
    echo "Missing or short password accepted" >&2
    exit 1
fi
: > "$SYNOPKG_TEMP_LOGFILE"
wizard_admin_password=$(cat /proc/sys/kernel/random/uuid)
export wizard_admin_password
./scripts/preinst
unpack
./scripts/postinst
[[ $(stat -c '%a' "$credential") == 600 && ! -e var/data/admin-password.txt ]]
cp "$credential" verifier
stopped
start
unset wizard_admin_password
cp var/service.pid original
"$ctl" start
cmp original var/service.pid
[[ ! -e var/data/proxy-password.txt ]]
echo "PASS install, wizard validation, private credentials, health and repeat start"

stage=upgrade
export SYNOPKG_PKG_STATUS=UPGRADE
stop
# DSM replaces the application and temporary directories during upgrade.
echo persistent > var/data/test-marker
./scripts/preupgrade
./scripts/preuninst
./scripts/postuninst
find "$SYNOPKG_PKGDEST" "$SYNOPKG_PKGTMP" -xdev -depth -delete
./scripts/preinst
unpack
./scripts/postinst
./scripts/postupgrade
stopped
start
cmp verifier "$credential"
[[ $(<var/data/test-marker) == persistent ]]
echo "PASS upgrade without wizard, retained credentials and data, restart"

stage=uninstall
export SYNOPKG_PKG_STATUS=UNINSTALL
stop
./scripts/preuninst
./scripts/postuninst
echo "PASS stop, status and uninstall hooks"
