#!/usr/bin/env bash
set -euo pipefail

version=${1:?Pass a version such as 0.1.0}
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf 'Expected a release version like 0.1.0\n' >&2
  exit 1
fi

provider=terraform-provider-alicloud-ddos-to-waf
output=${2:-dist}
shift "$(( $# >= 2 ? 2 : 1 ))"
platforms=("$@")
if (( ${#platforms[@]} == 0 )); then
  platforms=(linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64)
fi

mkdir -p "$output"
output=$(cd "$output" && pwd)
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT

archives=()
for platform in "${platforms[@]}"; do
  os=${platform%_*}
  arch=${platform#*_}
  binary="${provider}_v${version}"
  if [[ $os == windows ]]; then
    binary+=.exe
  fi
  archive="${provider}_${version}_${platform}.zip"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -o "$build/$binary" .
  cp LICENSE "$build/LICENSE"
  (cd "$build" && zip -q -X "$output/$archive" "$binary" LICENSE)
  archives+=("$archive")
done

(cd "$output" && shasum -a 256 "${archives[@]}" > "${provider}_${version}_SHA256SUMS")
