#!/usr/bin/env bash
set -euo pipefail

tag=${1:?usage: verify-go-install.sh <tag>}
attempts=${ATTEMPTS:-12}
delay=${DELAY:-180}

major=${tag#v}
major=${major%%.*}
suffix=""
[ "$major" -ge 2 ] && suffix="/v$major"
target="github.com/PollyGlot/google-play-cli$suffix/cmd/gplay@$tag"

GOBIN=$(mktemp -d)
export GOBIN
trap 'rm -rf "$GOBIN"' EXIT

for ((i = 1; ; i++)); do
  echo "go install $target (attempt $i of $attempts)"
  go install "$target" && break
  if [ "$i" -ge "$attempts" ]; then
    echo "::error title=go install does not reach $tag::$target failed $attempts times. The release stays published; see docs/CI_CD.md, \"go install after a release\"."
    exit 1
  fi
  sleep "$delay"
done

printed=$("$GOBIN/gplay" version)
echo "$printed"
read -r _ version _ <<<"$printed"
if [ "$version" != "$tag" ]; then
  echo "::error title=go install does not reach $tag::$target installed $version. The release stays published; see docs/CI_CD.md, \"go install after a release\"."
  exit 1
fi
