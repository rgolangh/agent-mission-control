#!/bin/sh
# test.sh - build and run the app's tests.
#
# Plain swiftc, no SwiftPM and no XCTest: CommandLineTools ships neither a
# working PackageDescription nor XCTest (see README.md). Sources/App is not
# compiled here - it contains @main and SwiftUI views; all logic lives in
# Sources/Core, which is what these tests cover.
set -eu
cd "$(dirname "$0")"

mkdir -p build
swiftc -swift-version 5 -Onone -g \
	Sources/Core/*.swift Tests/*.swift \
	-o build/tests
build/tests
