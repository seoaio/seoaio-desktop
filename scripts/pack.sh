#!/bin/sh
# Packs what `wails build` left in build/bin, together with the licenses, into build/release.
# Usage: scripts/pack.sh macos|windows|linux
# Each package holds one folder, "SEOAIO Desktop", with the app, LICENSE, NOTICE and THIRD_PARTY_NOTICES.md.
set -eu
cd "$(dirname "$0")/.."
[ $# -eq 1 ] || { echo "usage: $0 macos|windows|linux" >&2; exit 2; }
system=$1
out=build/release
stage=build/stage
folder="$stage/SEOAIO Desktop"
rm -rf "$stage"
mkdir -p "$out" "$folder"
cp LICENSE NOTICE THIRD_PARTY_NOTICES.md "$folder/"
case $system in
macos)
	file=seoaio-desktop-macos.zip
	# ditto keeps the signature inside the app; zip does not. The extended attributes of this computer
	# stay out, or the package would hold a "._" file for each of them.
	ditto --norsrc --noextattr --noacl "build/bin/SEOAIO Desktop.app" "$folder/SEOAIO Desktop.app"
	rm -f "$out/$file"
	ditto -c -k --norsrc --noextattr --noacl --keepParent "$folder" "$out/$file"
	;;
windows)
	file=seoaio-desktop-windows.zip
	cp build/bin/SEOAIO.exe "$folder/"
	rm -f "$out/$file"
	(cd "$stage" && zip -qrX "../release/$file" "SEOAIO Desktop")
	;;
linux)
	file=seoaio-desktop-linux.tar.gz
	cp build/bin/SEOAIO "$folder/"
	rm -f "$out/$file"
	tar -C "$stage" -czf "$out/$file" "SEOAIO Desktop"
	;;
*)
	echo "usage: $0 macos|windows|linux" >&2
	exit 2
	;;
esac
rm -rf "$stage"
echo "$out/$file"
