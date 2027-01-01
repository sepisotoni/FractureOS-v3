#!/bin/sh
# Rebuild these two trial modules with the matching, prepared OpenTom kernel tree.
set -eu
sdk="${FRACTURE_SDK:-$HOME/projects/LeddaZ-OpenTom}"
bin="$sdk/gcc-3.3.4_glibc-2.3.2/bin"
src="$sdk/kernel/drivers/usb/gadget"
root=$(pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
dir=drivers/usb/gadget
mkdir -p "$work/$dir" build/usb-beta
cp "$src"/s3c24xx_udc.c "$src"/s3c24xx_udc.h "$src"/inode.c "$src"/s3c24xx_udc.mod.c "$src"/gadgetfs.mod.c "$work/$dir"
cd "$work"
for p in gadgetfs-s3c-probe gadgetfs-s3c-registration gadgetfs-early-setup gadgetfs-ep0-completion; do
 patch -p1 < "$root/drivers/usb/$p.patch"
done
compile() {
 "$bin/arm-linux-gcc" -nostdinc -isystem "$bin/../lib/gcc-lib/arm-linux/3.3.4/include" -D__KERNEL__ -I"$sdk/kernel/include" -mlittle-endian -Wall -Wstrict-prototypes -Wno-trigraphs -fno-strict-aliasing -fno-common -ffreestanding -Os -fno-omit-frame-pointer -fno-optimize-sibling-calls -mapcs -mno-sched-prolog -mapcs-32 -mno-thumb-interwork -D__LINUX_ARM_ARCH__=4 -march=armv4 -mtune=arm9tdmi -mshort-load-bytes -Uarm -DMODULE -DKBUILD_BASENAME="${1%.mod}" -DKBUILD_MODNAME="$2" -c -o "$dir/$1.o" "$dir/$1.c"
}
compile s3c24xx_udc s3c24xx_udc
compile inode gadgetfs
"$bin/arm-linux-ld" -EL -r -o "$dir/gadgetfs.o" "$dir/inode.o"
for module in s3c24xx_udc gadgetfs; do
 compile "$module.mod" "$module"
 "$bin/arm-linux-ld" -EL -r -o "$dir/$module.ko" "$dir/$module.o" "$dir/$module.mod.o"
done
cp "$dir/s3c24xx_udc.ko" "$root/build/usb-beta/controller.ko"
cp "$dir/gadgetfs.ko" "$root/build/usb-beta/gadgetfs.ko"
