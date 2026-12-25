#!/bin/sh
# Build the macOS release assets into dist/ (what release.yml publishes from
# its macos job; packaging/dist.sh builds everything else):
#
#   amc-darwin-{amd64,arm64}               bare binaries (README's curl install;
#                                          no app bundle, so no menu-bar app)
#   amc-X.Y.Z-darwin-{amd64,arm64}.tar.gz  amc + "Agent Mission Control.app" +
#                                          the portable launchd plist + docs;
#                                          `amc install` installs the app from
#                                          the bundle next to amc
#   SHA256SUMS
#
# This runs on macOS because the app is not cross-buildable: it needs swiftc
# and codesign from the Xcode Command Line Tools, and bsdtar for a
# reproducible archive (macOS tar has neither --sort nor --mtime).
#
# Usage: packaging/dist-darwin.sh vX.Y.Z   (on macOS, from a clean checkout)
set -eu
[ "$(uname -s)" = Darwin ] || {
	echo "dist-darwin.sh: run this on macOS" >&2
	exit 1
}
cd "$(dirname "$0")/.."
tag=${1:?usage: dist-darwin.sh vX.Y.Z}
v=${tag#v}
app="Agent Mission Control.app"

rm -rf dist
mkdir -p dist

for arch in amd64 arm64; do
	CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath \
		-ldflags "-s -w -X main.version=$tag" \
		-o dist/amc-darwin-$arch ./cmd/amc
done

# One universal app serves both tarballs. build.sh signs it ad hoc, which is
# all an unnotarised app gets.
ui/macos/build.sh --universal

for arch in amd64 arm64; do
	d=dist/stage/amc-$v-darwin-$arch
	mkdir -p "$d"
	cp dist/amc-darwin-$arch "$d/amc"
	cp LICENSE README.md SECURITY.md "$d/"
	cp packaging/launchd/io.github.rgolangh.agent-mission-control.plist "$d/"
	cp -R "ui/macos/build/$app" "$d/"
done

# Reproducible: the tagged commit's time and a fixed owner, like dist.sh. BSD
# tar has no --mtime/--sort, so the mtimes are set first (children before
# their directory, or touching a file would update it again) and the entries
# come from a C-sorted list. --norecurse is what makes the list the archive:
# bsdtar otherwise descends into every directory in it and then adds each
# listed child again, duplicating most of the bundle. COPYFILE_DISABLE keeps
# ._* resource forks out. gzip is run separately with -n: bsdtar's -z writes
# the current time into the gzip header, so -z output differs on every run.
stamp=$(TZ=UTC date -r "$(git log -1 --format=%ct)" +%Y%m%d%H%M.%S)
for arch in amd64 arm64; do
	(
		cd "dist/stage/amc-$v-darwin-$arch"
		find . -depth -print | while IFS= read -r f; do touch -t "$stamp" "$f"; done
	)
	(cd dist/stage && find "amc-$v-darwin-$arch" ! -name .DS_Store ! -name '._*' |
		LC_ALL=C sort) > dist/file-list
	COPYFILE_DISABLE=1 tar -C dist/stage --no-xattrs --no-mac-metadata --norecurse \
		--uid 0 --gid 0 --uname '' --gname '' \
		-cf dist/amc-$v-darwin-$arch.tar -T dist/file-list
	gzip -n -c "dist/amc-$v-darwin-$arch.tar" > "dist/amc-$v-darwin-$arch.tar.gz"
	rm -f "dist/amc-$v-darwin-$arch.tar"
done
rm -f dist/file-list
rm -rf dist/stage

(cd dist && shasum -a 256 -- * > SHA256SUMS)
cat dist/SHA256SUMS
