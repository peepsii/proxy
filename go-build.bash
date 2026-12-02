#!/usr/bin/env bash
# Cross-compile the proxy for every supported platform into ./build.
set -euo pipefail

platforms=(
	"windows/amd64"
	"darwin/amd64"
	"darwin/arm64"
	"linux/amd64"
	"linux/arm64"
	"linux/arm"
)

mkdir -p build

for platform in "${platforms[@]}"; do
	goos="${platform%/*}"
	goarch="${platform#*/}"
	output_name="build/${goos}-${goarch}"
	if [[ "${goos}" == "windows" ]]; then
		output_name+=".exe"
	fi

	echo "Building ${output_name}"
	if ! CGO_ENABLED=0 GOOS="${goos}" GOARCH="${goarch}" \
		go build -trimpath -ldflags="-s -w" -o "${output_name}" .; then
		echo "An error has occurred while building ${platform}! Aborting." >&2
		exit 1
	fi
done
