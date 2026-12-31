# Shared by the installer and the two self-contained post-uninstall hooks.
# Only remove files MewBox creates. Never recurse through user data or
# follow directory links inside the package's private runtime directory.
remove_empty_dir() (
    shopt -s nullglob dotglob
    entries=("$1"/*)
    if (( ${#entries[@]} == 0 )); then rmdir -- "$1"; fi
)

clear_records() {
    local dir=$1 file
    [[ -d "$dir" && ! -L "$dir" ]] || return 0
    rm -f -- "$dir"/{admin.json,config.json,consent.json,updates.json,admin-password.txt,proxy-password.txt} \
        "$dir"/{.fnos-installed,.dsm-installed,verification.json,last-good.json}
    for file in "$dir"/.init-admin-* "$dir"/.pending-*; do
        [[ ${file##*/} =~ ^\.(init-admin|pending)-[0-9]+$ ]] || continue
        rm -f -- "$file"
    done
    remove_empty_dir "$dir"
}

clear_install_leftovers() {
    local dir
    # Earlier test packages created previous-XXXXXXXX/data. Only consider
    # the exact private mktemp names and leave any unrelated contents alone.
    for dir in ./previous-???????? ./.install-????????; do
        [[ -d "$dir" && ! -L "$dir" && -O "$dir" ]] || continue
        if [[ ${dir##*/} =~ ^previous-[[:alnum:]]{8}$ ]]; then
            clear_records "$dir/data"
            remove_empty_dir "$dir"
        elif [[ ${dir##*/} =~ ^\.install-[[:alnum:]]{8}$ ]]; then
            clear_records "$dir"
        fi
    done
}

purge_native() (
    set -eu
    umask 077
    PATH=/usr/bin:/bin:/usr/sbin:/sbin
    export PATH
    (( EUID != 0 )) && [[ $1 == /* ]] || exit 1
    [[ -e "$1" ]] || exit 0
    # Both platforms can expose var through a system-managed symlink.
    cd -P -- "$1"
    [[ $PWD != / && -O . && ! -L service.lock && ! -L instance.lock ]] || exit 1
    exec 9>>service.lock
    flock -w 10 9 || exit 1
    exec 8>>instance.lock
    flock -w 2 8 || exit 1
    clear_records ./data
    clear_install_leftovers
    # A killed core can leave a private temporary work directory.
    local base dir
    for base in ./mewbox "${2:-.}/mewbox"; do
        [[ $base == /* || $base == ./mewbox ]] || continue
        [[ -d "$base" && ! -L "$base" && -O "$base" ]] || continue
        for dir in "$base"/mewbox-live-*; do
            [[ -d "$dir" && ! -L "$dir" && -O "$dir" && ${dir##*/} =~ ^mewbox-live-[0-9]+$ ]] || continue
            find "$dir" -xdev -depth -delete
        done
        remove_empty_dir "$base"
    done
    rm -f -- service.log service.pid service.pid.tmp resume-on-upgrade instance.lock service.lock
)
