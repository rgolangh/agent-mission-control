#!/bin/sh
# build.sh - assemble "Agent Mission Control.app" with plain swiftc.
#
# No SwiftPM and no Xcode project: Command Line Tools ships neither a working
# PackageDescription nor XCTest, so the app is one swiftc invocation per
# architecture, a hand-written Info.plist and an ad-hoc signature. The
# signature is what lets the app keep its login item across launches; it pins
# no identity, so a rebuild invalidates the login-item registration (see
# README.md).
#
#   ./build.sh              arm64 only, for this machine
#   ./build.sh --universal  arm64 + x86_64, lipo'd together
set -eu
cd "$(dirname "$0")"

universal=false
case "${1:-}" in
'') ;;
--universal) universal=true ;;
*)
	echo "usage: build.sh [--universal]" >&2
	exit 2
	;;
esac

command -v codesign >/dev/null 2>&1 || {
	echo "build.sh: codesign not found - install the Xcode Command Line Tools" >&2
	exit 1
}

app="build/Agent Mission Control.app"
binary="$app/Contents/MacOS/AgentMissionControl"
repo=$(cd ../.. && pwd)

# The version the other UIs ship: the Omarchy manifest's (packaging/version.sh
# prints it first). CFBundleVersion must be numeric, so a hyphenated version
# falls back rather than producing an unloadable bundle.
version=$("$repo/packaging/version.sh" show 2>/dev/null | head -n 1)
echo "$version" | grep -Eq '^[0-9]+(\.[0-9]+)*$' || version=0.0.0

targets="arm64-apple-macos13.0"
if $universal; then
	targets="arm64-apple-macos13.0 x86_64-apple-macos13.0"
fi

rm -rf "$app" build/obj
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources" build/obj

slices=
for target in $targets; do
	arch=${target%%-*}
	out="build/obj/$arch"
	echo "build.sh: compiling $arch"
	swiftc -swift-version 5 -parse-as-library -O -target "$target" \
		Sources/Core/*.swift Sources/App/*.swift -o "$out"
	slices="$slices $out"
done

count=0
for slice in $slices; do count=$((count + 1)); done
if [ "$count" -gt 1 ]; then
	# shellcheck disable=SC2086
	lipo -create $slices -output "$binary"
else
	# shellcheck disable=SC2086
	cp $slices "$binary"
fi

cp Info.plist "$app/Contents/Info.plist"
plutil -replace CFBundleShortVersionString -string "$version" "$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string "$version" "$app/Contents/Info.plist"
printf 'APPL????' >"$app/Contents/PkgInfo"

# Ad-hoc: no developer identity, no notarisation. Enough for the app to run
# locally and to be recognised as itself by SMAppService.
codesign --force --sign - --timestamp=none "$app"

echo "$app"
