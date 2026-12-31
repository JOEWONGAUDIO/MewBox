# Called only by the two disposable, unprivileged native package tests.
check_native_uninstall() {
    local callback=$1 status=$2 mode
    [[ $PWD == "$testdir" && $EUID != 0 && -s var/data/admin.json ]]
    mkdir -p var/previous-1234Abcd/data var/.install-a12bc345 outside/data
    cp var/data/admin.json var/previous-1234Abcd/data/admin.json
    cp var/data/admin.json var/.install-a12bc345/.init-admin-5566
    cp var/data/admin.json var/data/.pending-5566
    cp var/data/admin.json outside/data/admin.json
    ln -s "$PWD/outside" var/previous-9876Abcd
    mkdir var/previous-abcdefgh
    ln -s "$PWD/outside/data" var/previous-abcdefgh/data
    printf 'keep\n' > var/unrelated
    printf 'private\n' > var/data/proxy-password.txt
    printf 'private\n' > var/data/admin-password.txt
    printf '{}\n' > var/data/config.json
    printf '{}\n' > var/data/consent.json
    printf '%s\n' '{"frequency":"weekly","ignored":"0.1.4","latest":"0.1.4","checkedAt":1000,"attemptedAt":1000}' > var/data/updates.json
    cp var/data/updates.json var/data/.pending-7788
    cp var/data/updates.json var/previous-1234Abcd/data/updates.json
    printf 'log\n' > var/service.log
    : > var/resume-on-upgrade
    for mode in UPGRADE REPAIR UNKNOWN ''; do
        env "$status=$mode" "$callback"
        [[ -s var/data/admin.json && -s var/previous-1234Abcd/data/admin.json ]]
        [[ -s var/data/updates.json && -s var/data/.pending-7788 ]]
    done
    exec 8>>var/instance.lock
    flock -n 8
    if env "$status=UNINSTALL" "$callback"; then echo 'Deleted live data' >&2; exit 1; fi
    exec 8>&-
    [[ -s var/data/admin.json && -s var/data/updates.json ]]
    env "$status=UNINSTALL" "$callback"
    env "$status=UNINSTALL" "$callback"
    for name in data service.log service.pid service.pid.tmp instance.lock service.lock resume-on-upgrade \
                previous-1234Abcd .install-a12bc345; do
        [[ ! -e var/$name ]]
    done
    [[ -s outside/data/admin.json && -s var/unrelated ]]
    unlink var/previous-9876Abcd
    unlink var/previous-abcdefgh/data
    rmdir var/previous-abcdefgh
    # Foreign documents in data and adjacent directories must survive.
    mkdir var/data
    cp outside/data/admin.json var/data/admin.json
    echo keep > var/data/notes
    echo keep > var/data/updates.json.backup
    env "$status=UNINSTALL" "$callback"
    [[ -s var/data/notes && -s var/data/updates.json.backup && ! -e var/data/admin.json ]]
    rm -- var/data/notes var/data/updates.json.backup
    rmdir var/data
    echo "PASS clean uninstall, old auto-backups, live lock, repeated callback, links and unrelated files"
}
