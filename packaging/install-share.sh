#!/bin/sh
# Install the per-user integrations' files where a package ships them, so
# `amc install` (packaged mode) links them into each home instead of copying
# them, and package upgrades update them:
#
#   DEST/opencode/agent-mission-control-bridge.js
#   DEST/claude-code/...                           (the Claude Code hooks plugin)
#   DEST/omarchy/{manifest.json,Widget.qml,Api.qml,README.md}
#
# DEST is $pkgdir/usr/share/agent-mission-control (install.SystemShare), or a
# staging directory. The file lists match what the binary embeds (assets.go).
#
# Usage: packaging/install-share.sh DEST    (from the repository root)
set -eu
cd "$(dirname "$0")/.."
dest=${1:?usage: install-share.sh DEST}

# BSD install (macOS) has neither -D nor -t, and the test in embed_test.go
# runs this script on both, so create the directory and copy by hand.
put() {
	mkdir -p "$(dirname "$2")"
	cp "$1" "$2"
	chmod 644 "$2"
}

put integrations/opencode/agent-mission-control-bridge.js "$dest/opencode/agent-mission-control-bridge.js"
(cd integrations/claude-code && find . -type f) | while read -r f; do
	put "integrations/claude-code/$f" "$dest/claude-code/$f"
done
for f in ui/omarchy/manifest.json ui/omarchy/Widget.qml ui/omarchy/Api.qml ui/omarchy/README.md; do
	put "$f" "$dest/omarchy/${f##*/}"
done
for f in integrations/omp/package.json integrations/omp/amc.mjs integrations/omp/README.md; do
	put "$f" "$dest/omp/${f##*/}"
done
