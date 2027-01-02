#!/bin/sh
# Private, RAM-only ONE v6 developer session. The caller supplies both IDs.
set -u
case "$#:${4:-}" in
    3:|4:--wait-for-menu|4:--until-cancelled) ;;
    *) echo "Usage: $0 STAGING_DIRECTORY VENDOR_ID PRODUCT_ID [--wait-for-menu|--until-cancelled]" >&2; exit 2;;
esac
d=$1
for id in "$2" "$3"; do
    case "$id" in
        0x0000) exit 2;;
        0x[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]) ;;
        *) echo 'Supply two nonzero IDs in 0xhhhh form' >&2; exit 2;;
    esac
done
for f in controller.ko gadgetfs.ko echo device-ip; do
    test -s "$d/$f" || exit 2
done
test -x "$d/echo" && test ! -e "$d/stop" || exit 2
test "$(uname -r)" = 2.6.13-LeddaZ || exit 2
grep -F 'ONE (v6)' /proc/barcelona/usbname >/dev/null || exit 2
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
control=/tmp/fracture-usb-menu
marker=/mnt/sdcard/fracture-dev.enable
mode=${4:-}
# OpenTom's small shell image does not include tr or printf.
cr=$(echo '\r')
if test "$cr" = '\r'; then cr=$(echo -e '\r'); fi
lf='
'
developer_enabled() {
    value=$(cat "$marker" 2>/dev/null && echo .) || return 1
    case "$value" in
        "FRACTURE-DEV-V1."|"FRACTURE-DEV-V1${lf}."|"FRACTURE-DEV-V1${cr}${lf}.") return 0;;
        *) return 1;;
    esac
}
phase() {
    echo "$1" > "$control/phase.new" &&
        mv -f "$control/phase.new" "$control/phase"
}
if ! (umask 077; mkdir "$control"); then
    echo 'A WinUSB session already owns the controller'
    exit 1
fi
cleanup() {
    echo 'restoring original USB modules'
    test ! -f "$d/worker" || kill "$(cat "$d/worker")" 2>/dev/null || :
    test ! -f "$d/worker" || wait "$(cat "$d/worker")" 2>/dev/null || :
    test ! -f "$d/watchdog" || kill "$(cat "$d/watchdog")" 2>/dev/null || :
    test ! -f "$d/watchdog" || wait "$(cat "$d/watchdog")" 2>/dev/null || :
    if test "$changed" = 0 && test ! -f "$d/ethernet-down"; then
        rm -f "$control/phase" "$control/phase.new" "$control/start" "$control/stop"
        rmdir "$control"
        return
    fi
    phase restoring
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
    if ! ifconfig usb0 2>/dev/null | grep -F "inet addr:$address " >/dev/null; then
        phase recovery
        echo 'USB Ethernet did not return; restart the TomTom'
        return
    fi
    echo 'restore attempt complete'
    rm -f "$control/phase" "$control/phase.new" "$control/start" "$control/stop"
    rmdir "$control"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP
if test -n "$mode"; then developer_enabled || exit 1; fi
if test "$mode" = --wait-for-menu; then
    phase ready || exit 1
    elapsed=0
    while test ! -f "$control/start"; do
        test "$elapsed" -lt 300 && developer_enabled || exit 0
        sleep 1
        elapsed=$((elapsed + 1))
    done
    developer_enabled || exit 0
fi
phase starting || exit 1
elapsed=0
while test "$elapsed" -lt 10; do
    test ! -f "$control/stop" || exit 0
    if test -n "$mode"; then developer_enabled || exit 0; fi
    sleep 1
    elapsed=$((elapsed + 1))
done
echo 'stopping USB Ethernet'
touch "$d/ethernet-down" || exit 1
ifconfig usb0 down || exit 1
rmmod g_ether || exit 1
changed=1
rmmod s3c24xx_udc || exit 1
insmod "$d/controller.ko" || exit 1
insmod "$d/gadgetfs.ko" || exit 1
mkdir "$d/gadget" || exit 1
mount -t gadgetfs gadgetfs "$d/gadget" || exit 1
phase active || exit 1
(
    elapsed=0
    while test ! -f "$control/stop" && test ! -f "$d/stop"; do
        if test -n "$mode"; then developer_enabled || break
        else test "$elapsed" -lt 180 || break
        fi
        sleep 1
        elapsed=$((elapsed + 1))
    done
    touch "$d/stop"
    test ! -f "$d/worker" || kill "$(cat "$d/worker")" 2>/dev/null || :
) &
echo "$!" > "$d/watchdog"
echo 'starting WinUSB'
failures=0
while test ! -f "$d/stop"; do
    FRACTURE_USB_VBUS_PATH=/sys/devices/platform/tomtomgo-buspower/vbus LD_LIBRARY_PATH=/mnt/sdcard/opentom/lib "$d/echo" "$d/gadget" "$2" "$3" --files 18746 --mux 127.0.0.1 23 18745 18746 18747 &
    worker=$!
    echo "$worker" > "$d/worker"
    # Cancellation can arrive between starting the worker and publishing its PID.
    if test -f "$d/stop"; then kill "$worker" 2>/dev/null || :; fi
    if wait "$worker"; then
        failures=0
    else
        failures=$((failures + 1))
    fi
    rm -f "$d/worker"
    if test "$failures" -ge 3; then
        echo 'WinUSB worker failed repeatedly; returning to Ethernet'
        exit 1
    fi
    test -f "$d/stop" || sleep 1
done
echo 'WinUSB session ended'
