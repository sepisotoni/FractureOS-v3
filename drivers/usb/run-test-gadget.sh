#!/bin/sh
# Private hardware experiment only. 1209:0002 is shared and must never ship.
set -u
if test "$#" != 1 && { test "$#" != 2 || test "${2:-}" != --display; }; then
    echo "Usage: $0 STAGING_DIRECTORY [--display]" >&2
    exit 2
fi
d=$1
port=18745
if test "${2:-}" = --display; then port=18747; fi
case "$d" in /tmp/fracture-mux-*) ;; *) echo 'Use a private /tmp/fracture-mux-* stage' >&2; exit 2;; esac
suffix=${d#/tmp/fracture-mux-}
case "$suffix" in ''|*[!a-f0-9]*) echo 'Invalid staging directory' >&2; exit 2;; esac
test -f "$d/device-ip" || { echo 'Missing staging device-ip' >&2; exit 2; }
address=$(cat "$d/device-ip")
case "$address" in ''|*[!0-9.]*) echo 'Invalid USB IPv4 address' >&2; exit 2;; esac
if ! ifconfig usb0 2>/dev/null | grep -F "inet addr:$address " >/dev/null; then
    echo 'USB IPv4 address does not match the current interface' >&2
    exit 1
fi
# Bringing usb0 down removes its default route. Restore only a gateway
# that was active on this interface before the test.
gateway=$(route -n | while read -r dest gw mask flags metric ref use iface; do
    if test "$dest" = 0.0.0.0 && test "$iface" = usb0 && test "$gw" != 0.0.0.0; then
        echo "$gw"
        break
    fi
done)
cd "$d" || exit 1
exec >"$d/log" 2>&1
original=/lib/modules/2.6.13-LeddaZ/kernel/drivers/usb/gadget
changed=0
cleanup() {
    echo 'restoring original USB modules'
    test ! -f "$d/worker" || kill "$(cat "$d/worker")" 2>/dev/null || :
    test ! -f "$d/worker" || wait "$(cat "$d/worker")" 2>/dev/null || :
    test ! -f "$d/watchdog" || kill "$(cat "$d/watchdog")" 2>/dev/null || :
    test ! -f "$d/watchdog" || wait "$(cat "$d/watchdog")" 2>/dev/null || :
    if test "$changed" = 1; then
        retries=0
        while ! umount "$d/gadget" 2>/dev/null; do
            retries=$((retries + 1))
            if test "$retries" -ge 10; then echo 'gadgetfs unmount failed'; break; fi
            sleep 1
        done
        rmmod gadgetfs 2>/dev/null || echo 'gadgetfs unload failed'
        rmmod s3c24xx_udc 2>/dev/null || echo 'controller unload failed'

        insmod "$original/s3c24xx_udc.ko" || echo 'original controller failed to load'
        insmod "$original/g_ether.ko" || echo 'original Ethernet gadget failed to load'
        ifconfig usb0 "$address" netmask 255.255.255.0 up || echo 'USB interface configuration failed'
    else
        ifconfig usb0 "$address" netmask 255.255.255.0 up || echo 'USB interface configuration failed'
    fi
    if test -n "$gateway"; then
        route add default gw "$gateway" usb0 || echo 'USB gateway restore failed'
    fi
    echo 'restore attempt complete'
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP
sleep 10
echo 'stopping USB Ethernet'
ifconfig usb0 down || exit 1
rmmod g_ether || exit 1
changed=1
rmmod s3c24xx_udc || exit 1
insmod "$d/controller.ko" || exit 1
insmod "$d/gadgetfs.ko" || exit 1
mkdir "$d/gadget" || exit 1
mount -t gadgetfs gadgetfs "$d/gadget" || exit 1
(
    sleep 180
    touch "$d/stop"
    test ! -f "$d/worker" || kill "$(cat "$d/worker")" 2>/dev/null || :
) &
echo "$!" > "$d/watchdog"
echo 'starting private USB multiplexed command test'
attempts=0
while test ! -f "$d/stop" && test "$attempts" -lt 3; do
    attempts=$((attempts + 1))
    LD_LIBRARY_PATH=/mnt/sdcard/opentom/lib "$d/echo" "$d/gadget" 0x1209 0x0002 --mux 127.0.0.1 23 "$port" &
    echo "$!" > "$d/worker"
    wait "$(cat "$d/worker")" || :
    rm -f "$d/worker"
    test -f "$d/stop" || sleep 1
done
echo 'private USB multiplexed test ended'
