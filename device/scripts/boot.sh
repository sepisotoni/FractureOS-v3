#!/bin/sh
# Keep this foreground supervisor alive: /etc/rc reboots if start.sh exits.
root=/mnt/sdcard/fracture-v3
echo $$ >/tmp/fracture-supervisor.pid
ip=$(cat "$root/device-ip")
case "$ip" in ''|*[!0-9.]*) exec /bin/sh "$root/stock-start.sh";; esac
ifconfig usb0 "$ip" netmask 255.255.255.0 up
ifconfig lo 127.0.0.1 up
# Optional host-installed gateway; portable installs leave this unset.
if test -f "$root/gateway"; then
    gateway=$(cat "$root/gateway")
    case "$gateway" in ''|*[!0-9.]*) ;; *) route add default gw "$gateway" 2>/dev/null || true;; esac
fi
failures=0
failure_version=
rollback() {
    previous=$(cat "$root/previous" 2>/dev/null)
    case "$previous" in ''|.|..|*[!a-zA-Z0-9._-]*) return 1;; esac
    test "$previous" != "$version" || return 1
    test -x "$root/releases/$previous/fracture-device" || return 1
    echo "$previous" > "$root/current.new" || return 1
    sync
    mv "$root/current.new" "$root/current" || return 1
    sync
    echo "FractureOS: returned to $previous after $version failed" >&2
    failures=0
    return 0
}
while test ! -f "$root/disabled"; do
    version=$(cat "$root/current" 2>/dev/null)
    # A missing or damaged selection can follow an interrupted update.
    # Only the separately validated previous slot is eligible for recovery.
    case "$version" in ''|.|..|*[!a-zA-Z0-9._-]*) rollback && continue; break;; esac
    if test "$version" != "$failure_version"; then
        failures=0
        failure_version=$version
    fi
    executable="$root/releases/$version/fracture-device"
    if test ! -x "$executable"; then
        rollback && continue
        break
    fi
    started=$(date +%s)
    "$executable" --assets "$root/releases/$version/faces" --config "$root/settings.cfg"
    status=$?
    test "$status" = 0 || echo "$(date +%s) boot.sh $version exited with status $status" >> "$root/boot.log"
    ended=$(date +%s)
    # An updater can select another slot while this process is exiting. Do
    # not roll that newly selected slot back for the old process's failure.
    selected=$(cat "$root/current")
    if test "$selected" != "$version"; then
        failures=0
        continue
    fi
    if test $((ended - started)) -ge 30; then failures=0; else failures=$((failures + 1)); fi
    if test "$failures" -ge 3; then
        rollback && continue
        break
    fi
    sleep 1
done
echo 'FractureOS stopped: returning to preserved OpenTom environment' >&2
echo "$(date +%s) boot.sh gave up, starting stock-start.sh" >> "$root/boot.log"
exec /bin/sh "$root/stock-start.sh"
