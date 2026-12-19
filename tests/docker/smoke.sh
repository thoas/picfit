#!/bin/sh
# Smoke test of a picfit Docker image: every output format is served, and
# libvips is linked with the libraries the Dockerfile builds.
# usage: tests/docker/smoke.sh [image], from the repository root
set -eu
image=${1:-picfit}
dir=$(cd "$(dirname "$0")" && pwd)
name=picfit-smoke-$$
port=${PORT:-3001}

docker run -d --name "$name" -p "$port:3001" \
    -v "$dir/config.json:/config.json:ro" -v "$dir/../fixtures:/fixtures:ro" \
    -e PICFIT_CONFIG_PATH=/config.json "$image" >/dev/null
failed=1
trap '[ "$failed" = 0 ] || docker logs "$name" 2>&1 | tail -20; docker rm -f "$name" >/dev/null' EXIT

for _ in $(seq 30); do
    curl -fs -o /dev/null "http://127.0.0.1:$port/healthcheck" && break
    sleep 1
done

# libquantizr is linked: libvips falls back to libimagequant otherwise
docker exec "$name" ldd /usr/local/lib/libvips.so.42 | grep -q libquantizr \
    || { echo "FAIL libvips is not linked with libquantizr"; exit 1; }

failed=0
check() { # query, expected content type
    got=$(curl -s -o /dev/null -w "%{http_code} %{content_type}" "http://127.0.0.1:$port/display?$1")
    if [ "$got" = "200 $2" ]; then
        echo "ok   $1"
    else
        echo "FAIL $1: $got, want 200 $2"
        failed=1
    fi
}
check "path=schwarzy.jpg&op=resize&w=300" image/jpeg
check "path=schwarzy.jpg&op=thumbnail&w=100&h=100&gravity=smart" image/jpeg
check "path=schwarzy.jpg&op=resize&w=300&fmt=webp" image/webp
check "path=schwarzy.jpg&op=resize&w=300&fmt=avif" image/avif
check "path=schwarzy.heic&op=resize&w=300&fmt=jpg" image/jpeg
check "path=avatar.png&op=resize&w=50" image/png
check "path=giphy.gif&op=resize&w=100" image/gif
check "path=giphy.webp&op=resize&w=100" image/webp
exit $failed
