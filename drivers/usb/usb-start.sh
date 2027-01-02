#!/bin/sh
# Run from the selected application slot. The kernel modules stay on the card.
set -eu
kit=${0%/*}
root=/mnt/sdcard/fracture-v3
IFS=' ' read -r vendor product extra < "$root/usb-identity"
test -z "$extra"
for id in "$vendor" "$product"; do
    case "$id" in
        0x0000) exit 2;;
        0x[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]) ;;
        *) exit 2;;
    esac
done

stage=/tmp/fracture-mux-$$
(umask 077; mkdir "$stage")
cleanup() {
    if test -f "$stage/log"; then cat "$stage/log"; fi
    rm -f "$stage/run.sh" "$stage/echo" "$stage/controller.ko" "$stage/gadgetfs.ko" "$stage/device-ip" "$stage/log" "$stage/worker" "$stage/watchdog" "$stage/stop" "$stage/ethernet-down"
    rmdir "$stage/gadget" "$stage" 2>/dev/null || :
}
trap cleanup EXIT
cp "$kit/usb-gadget.sh" "$stage/run.sh"
cp "$kit/usb-echo" "$stage/echo"
cp "$kit/usb-controller.ko" "$stage/controller.ko"
cp "$kit/usb-gadgetfs.ko" "$stage/gadgetfs.ko"
cp "$root/device-ip" "$stage/device-ip"
chmod 700 "$stage/echo"
/bin/sh "$stage/run.sh" "$stage" "$vendor" "$product" --until-cancelled
