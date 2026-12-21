#!/bin/sh
# Build the development mux only. The two matching kernel modules are separate.
set -eu
cd "$(dirname "$0")/.."
sdk=${FRACTURE_SDK:-/home/sepisotoni/projects/LeddaZ-OpenTom}
bin="$sdk/gcc-3.3.4_glibc-2.3.2/bin"
mkdir -p build/usb-beta
"$bin/arm-linux-gcc" -std=gnu99 -Os -march=armv5te -mtune=arm9tdmi \
 -DFRACTURE_USB_MUX -DFRACTURE_USB_FILES -idirafter "$sdk/kernel/include" \
 drivers/usb/echo_gadget.c drivers/usb/echo_descriptors.c drivers/usb/file_server.c \
 drivers/usb/file_transfer.c drivers/usb/transport_frame.c drivers/usb/transport_stream.c \
 drivers/usb/transport_mux.c -lpthread -o build/usb-beta/echo
"$bin/arm-linux-strip" build/usb-beta/echo
