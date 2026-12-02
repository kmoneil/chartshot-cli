#!/bin/sh
# dist.sh VERSION: the release archives in dist/, as the release workflow
# makes them, so that they can be made and looked at here first.
#
#   chartshot_<version>_<os>_<arch>.tar.gz   linux and darwin: chartshot,
#                                            LICENSE, NOTICE and README.md
#   chartshot_<version>_windows_<arch>.zip   the same, with chartshot.exe
#   checksums.txt                            the SHA-256 of each archive
#
# for linux, darwin and windows on amd64 and arm64, each built by `make
# build` (no cgo, -trimpath, the version and commit linked in). Each archive
# holds one directory named for itself, so unpacking one scatters nothing.
# A zip for Windows, because a zip is what Windows opens with nothing
# installed and what Scoop unpacks without 7-Zip.
#
# The binary for the system this runs on is run, and must say VERSION: a
# release whose `chartshot version` is not its tag cannot be pinned.
set -eu

version=${1:-}
if ! printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; then
	echo "usage: scripts/dist.sh VERSION, as 0.1.0 or 0.2.0-rc.1 (no v); was given '$version'" >&2
	exit 2
fi

cd "$(dirname "$0")/.."
rm -rf dist
mkdir dist
host="$(go env GOHOSTOS)_$(go env GOHOSTARCH)"
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
	os=${target%/*}
	arch=${target#*/}
	name=chartshot_${version}_${os}_${arch}
	exe=chartshot
	[ "$os" = windows ] && exe=chartshot.exe
	GOOS=$os GOARCH=$arch make -s build VERSION="$version"
	mkdir "dist/$name"
	cp LICENSE NOTICE README.md "dist/$name/"
	mv bin/chartshot "dist/$name/$exe"
	if [ "${os}_${arch}" = "$host" ]; then
		said=$("dist/$name/$exe" version --json | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
		if [ "$said" != "$version" ]; then
			echo "dist: $name/$exe says it is '$said', not $version" >&2
			exit 1
		fi
		echo "dist: $name/$exe says $said"
	fi
	if [ "$os" = windows ]; then
		(cd dist && zip -qrX "$name.zip" "$name")
	else
		# COPYFILE_DISABLE: macOS's tar would add ._ files for extended
		# attributes, which unpack as litter everywhere else.
		COPYFILE_DISABLE=1 tar -C dist -czf "dist/$name.tar.gz" "$name"
	fi
	rm -rf "dist/$name"
done

cd dist
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum -- *.tar.gz *.zip >checksums.txt
else
	shasum -a 256 -- *.tar.gz *.zip >checksums.txt
fi
cat checksums.txt
