#!/bin/sh
# Private, RAM-only ONE v6 developer session. The caller supplies both IDs.
set -u
if test "$#" != 3; then
    echo "Usage: $0 STAGING_DIRECTORY VENDOR_ID PRODUCT_ID" >&2
    exit 2
fi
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
    FRACTURE_USB_VBUS_PATH=/sys/devices/platform/tomtomgo-buspower/vbus LD_LIBRARY_PATH=/mnt/sdcard/opentom/lib "$d/echo" "$d/gadget" "$2" "$3" --files 18746 --mux 127.0.0.1 23 18745 18746 18747 &
    echo "$!" > "$d/worker"
    wait "$(cat "$d/worker")" || :
    rm -f "$d/worker"
    test -f "$d/stop" || sleep 1
done
echo 'private USB multiplexed test ended'
