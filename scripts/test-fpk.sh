#!/bin/bash
# Exercise a trusted local FPK in an isolated Linux VM, as an unprivileged user.
# A fresh directory is created for this test. No fnOS instance is modified.
set -euo pipefail
umask 077
[[ $(uname -s) == Linux && $EUID != 0 && $# == 1 ]] || {
    echo "Run as a non-root Linux user: bash scripts/test-fpk.sh <local-debug.fpk>" >&2
    exit 2
}
source "$(dirname "$0")/test-native-uninstall.sh"
package=$(realpath "$1")
testdir=$(mktemp -d)
export TRIM_APPDEST="$testdir/app target" TRIM_PKGVAR="$testdir/var" TRIM_PKGTMP="$testdir/tmp"
export TRIM_TEMP_LOGFILE="$testdir/error.log"
export TRIM_APPNAME=mewbox
export wizard_web_port=38781 wizard_proxy_port=38782
cd "$testdir"
cleanup() {
    local status=$?
    if ((status != 0)); then
        printf 'FPK test exited with status %d during %s\n' "$status" "$stage" >&2
        if [[ -s "$TRIM_TEMP_LOGFILE" ]]; then
            cat "$TRIM_TEMP_LOGFILE" >&2
        fi
    fi
    if [[ -x cmd/main && -e "$TRIM_PKGVAR/service.pid" ]]; then
        ./cmd/main stop || { echo "Check test process in $testdir" >&2; return 1; }
    fi
    cd /
    find "$testdir" -xdev -depth -delete
}
stage=extraction
trap cleanup EXIT
mkdir "$TRIM_APPDEST" "$TRIM_PKGVAR" "$TRIM_PKGTMP"
tar -xzf "$package" --no-same-owner
tar -xzf app.tgz -C "$TRIM_APPDEST" --no-same-owner
exe="$TRIM_APPDEST/bin/mewbox"
[[ -x "$exe" ]]
grep -Eq '^appname[[:space:]]*=[[:space:]]*mewbox[[:space:]]*$' manifest
grep -Eq '^display_name[[:space:]]*=[[:space:]]*MewBox[[:space:]]*$' manifest
stopped() {
    if ./cmd/main status; then return 1; else [[ $? == 3 ]]; fi
}
reject() {
    if "$@"; then echo "An invalid operation succeeded" >&2; exit 1; fi
    [[ -s "$TRIM_TEMP_LOGFILE" ]]
    : > "$TRIM_TEMP_LOGFILE"
}
healthy() {
    ./cmd/main status
    WEB_PORT="$wizard_web_port" "$exe" health
}
# Do not reuse a real password, NAS account or subscription.
stage=install
wizard_admin_password=$(cat /proc/sys/kernel/random/uuid)
export wizard_admin_password
reject env wizard_proxy_port="$wizard_web_port" ./cmd/install_init
reject env wizard_proxy_port="1234;exit" ./cmd/install_init
reject env wizard_admin_password=short ./cmd/install_init
./cmd/install_init
./cmd/install_callback
credential=var/data/admin.json
[[ $(stat -c '%a' "$credential") == 600 && ! -e var/data/admin-password.txt ]]
[[ -z $(find var -name 'previous-*' -print -quit) ]]
cp "$credential" verifier
env wizard_admin_password=different-password ./cmd/install_callback
cmp verifier "$credential"
stopped
./cmd/main start
healthy
[[ ! -e var/data/proxy-password.txt ]]
cp var/service.pid original
./cmd/main start
cmp original var/service.pid
read -r pid _ < var/service.pid
if tr '\0' '\n' < "/proc/$pid/environ" | grep -E '^(wizard_|TRIM_)' > /dev/null; then exit 1; fi
reject env wizard_web_port=1 ./cmd/config_init
cmp original var/service.pid
echo "PASS install, private admin credentials, no proxy password, repeat start and invalid input"

stage=change-ports
export wizard_web_port=38783 wizard_proxy_port=38784
./cmd/config_init
./cmd/config_callback
healthy
stage=upgrade-running
./cmd/upgrade_init
stopped
# An unused legacy password file must neither block startup nor be rewritten.
printf 'legacy\n' > legacy-proxy
cp legacy-proxy var/data/proxy-password.txt
./cmd/upgrade_callback
healthy
cmp verifier "$credential"
cmp legacy-proxy var/data/proxy-password.txt
./cmd/main stop
stopped
stage=upgrade-stopped
./cmd/upgrade_init
./cmd/upgrade_callback
stopped
echo "PASS port change and upgrade with running and stopped service"

stage=shutdown-lock
# Simulate a terminating process whose cmdline has disappeared while fd 8
# still owns the lock. A live holder must continue to prevent cleanup.
exec 8>>var/instance.lock
flock -n 8
mkdir "$TRIM_PKGTMP/mewbox/mewbox-live-5678"
reject ./cmd/main stop
[[ -d "$TRIM_PKGTMP/mewbox/mewbox-live-5678" ]]
sleep 0.5 & holder=$!
exec 8>&-
./cmd/main stop
wait "$holder"
[[ ! -e "$TRIM_PKGTMP/mewbox/mewbox-live-5678" ]]
echo "PASS delayed lock release and protection of a live instance"

# A stale PID cannot authorize signalling another process.
stage=stale-pid
sleep 20 & other=$!
printf '%s 1 38783 38784\n' "$other" > var/service.pid
./cmd/main stop
kill -0 "$other"
kill "$other"
wait "$other" 2>/dev/null || true
mkdir "$TRIM_PKGTMP/mewbox/mewbox-live-123" "$TRIM_PKGTMP/mewbox/mewbox-live-keep"
mkdir -p "$TRIM_PKGTMP/other-app/mewbox-live-123"
ln -s "$testdir/verifier" "$TRIM_PKGTMP/mewbox/mewbox-live-123/test-link"
./cmd/main start
healthy
[[ ! -e "$TRIM_PKGTMP/mewbox/mewbox-live-123" ]]
[[ -d "$TRIM_PKGTMP/mewbox/mewbox-live-keep" && -d "$TRIM_PKGTMP/other-app/mewbox-live-123" ]]
stage=uninstall
TRIM_APP_STATUS=UNINSTALL ./cmd/uninstall_init
stopped
cmp verifier "$credential"
check_native_uninstall ./cmd/uninstall_callback TRIM_APP_STATUS
echo "PASS stale PID, private temporary files and uninstall hooks"

stage=reinstall
# Simulate an older FPK that left a persistent directory on uninstall.
mkdir var/data
cp verifier "$credential"
printf '%s\n' '{"Profiles":[{"Name":"local test"}]}' > var/data/config.json
printf '%s\n' '{}' > var/data/consent.json
printf 'legacy\n' > var/data/admin-password.txt
cp var/data/config.json old-config
wizard_admin_password=$(cat /proc/sys/kernel/random/uuid)
./cmd/install_init
env TRIM_APP_STATUS=UPGRADE wizard_web_port= wizard_admin_password= ./cmd/install_callback
reject env TRIM_APP_STATUS=UNKNOWN ./cmd/install_callback
reject env wizard_admin_password=short ./cmd/install_callback
cmp verifier "$credential"
cmp old-config var/data/config.json
exec 8>>var/instance.lock
flock -n 8
reject ./cmd/install_callback
exec 8>&-
cmp verifier "$credential"
# Force a failure after archiving the old directory and verify rollback.
mkdir var/resume-on-upgrade
reject ./cmd/install_callback
cmp verifier "$credential"
cmp old-config var/data/config.json
rmdir var/resume-on-upgrade
: > var/resume-on-upgrade
./cmd/install_callback
[[ -s "$credential" && ! -e var/resume-on-upgrade ]]
if cmp -s verifier "$credential"; then echo "Old administrator was reused" >&2; exit 1; fi
for file in config.json consent.json admin-password.txt proxy-password.txt; do
    [[ ! -e "var/data/$file" ]]
done
[[ -z $(find var -name 'previous-*' -print -quit) ]]
cp "$credential" replacement
./cmd/install_callback
cmp replacement "$credential"
./cmd/main start
healthy
./cmd/main stop
echo "PASS fresh reinstall without residual data, failed setup, live lock and repeat callback"

stage=legacy-reinstall
# Older uninstall hooks left no marker. Incomplete data must not be paired
# with the next installation's fresh administrator credentials.
mv var/data var/other-instance
ln -s other-instance var/data
reject ./cmd/install_callback
cmp replacement var/other-instance/admin.json
unlink var/data
mkdir var/data
cp old-config var/data/config.json
./cmd/install_init
./cmd/install_callback
[[ -s "$credential" && ! -e var/data/config.json ]]
[[ -z $(find var -name 'previous-*' -print -quit) ]]
cmp replacement var/other-instance/admin.json
echo "PASS legacy partial configuration, symlink rejection and no automatic backups"
