#!/bin/sh
# Builds the command-line programs for every supported platform into dist/, with
# checksums. usage: scripts/build_release.sh VERSION
set -eu

version=${1:?usage: scripts/build_release.sh VERSION}
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"
if [ -e dist ]; then
	echo "dist/ already exists; remove it first." >&2
	exit 1
fi
mkdir dist

for platform in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64; do
	os=${platform%/*}
	arch=${platform#*/}
	suffix=
	[ "$os" != windows ] || suffix=.exe
	for program in rori rori-device rori-connector; do
		CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags '-s -w' -o "dist/$program-$os-$arch$suffix" "./cmd/$program"
	done
done
cp LICENSE NOTICE THIRD_PARTY_LICENSES.txt dist/

cd dist
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum -- * > ../SHA256SUMS.tmp
else
	shasum -a 256 -- * > ../SHA256SUMS.tmp
fi
mv ../SHA256SUMS.tmp SHA256SUMS
echo "Built Rori $version in dist/."
