#!/bin/sh
# Builds the download: dist/Encore-<version>-TrimUI-Brick.zip. Use: ./release.sh v1.0.0
set -e
cd "$(dirname "$0")"
version=${1:?which version, for example v1.0.0}
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags="-s -w" -o Encore.pak/pick .
out=$(mktemp -d)
cp -R Encore.pak "Encore at Power-On.pak" INSTALL.txt "$out/"
cp LICENSE NOTICE.md "$out/Encore.pak/"
for f in eras/fonts/*-OFL.txt media/*-OFL.txt; do echo; cat "$f"; echo; done >"$out/Encore.pak/LICENSE-Fonts.txt"
{
	echo "Go and its libraries, which are inside the program:"
	echo
	cat "$(go env GOROOT)/LICENSE"
	echo
	for m in golang.org/x/image golang.org/x/text golang.org/x/crypto/x509roots/fallback rsc.io/qr; do
		echo
		echo "$m:"
		echo
		cat "$(go list -m -f '{{.Dir}}' $m)/LICENSE"
	done
} >"$out/Encore.pak/LICENSE-Go.txt"
find "$out" -name .DS_Store -delete
mkdir -p dist
zip="$PWD/dist/Encore-$version-TrimUI-Brick.zip"
[ ! -e "$zip" ] || { echo "$zip is already there"; exit 1; }
(cd "$out" && TZ=UTC zip -qrX "$zip" .)
echo "$zip"
