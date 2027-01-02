#!/bin/sh
set -eu
project_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
sdk_dir=${FRACTURE_SDK:-/home/sepisotoni/projects/LeddaZ-OpenTom}
compiler="$sdk_dir/gcc-3.3.4_glibc-2.3.2/bin/arm-linux-gcc"
mkdir -p "$project_dir/build"
# The TomTom's libraries store doubles low word first. A compiler using the other
# order builds and runs, but every decimal it exchanges with libc reads as junk.
first_word=$(echo 'double probe = 1.0;' | "$compiler" -march=armv5te -S -x c - -o - | awk '$1 == ".word" || $1 == ".long" { print $2; exit }')
if [ "$first_word" != 0 ]; then
 echo "build-device: $compiler uses the wrong floating-point word order for the TomTom" >&2
 exit 1
fi
"$compiler" -std=gnu99 -Os -Wall -W -Werror -march=armv5te -mtune=arm9tdmi \
 -idirafter "$sdk_dir/kernel/include" "$project_dir/device/src/fracture.c" -o "$project_dir/build/fracture-device"
"$sdk_dir/gcc-3.3.4_glibc-2.3.2/bin/arm-linux-strip" "$project_dir/build/fracture-device"
sh "$project_dir/tools/build-probe.sh"
sha256sum "$project_dir/build/fracture-device"
