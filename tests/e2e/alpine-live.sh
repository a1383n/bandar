#!/bin/sh
# Run only inside a disposable official Alpine container, with /src read-only.
set -eu
branch=v$(cut -d. -f1,2 /etc/alpine-release)
apk --version
export BANDAR_DATA=/tmp/bandar-live
"${BANDAR_TEST_BINARY:-/src/bin/alpine-test}" serve -config /src/configs/alpine.yaml 2>/tmp/bandar.log &
pid=$!
trap 'kill "$pid" || true; cat /tmp/bandar.log' EXIT
for n in $(seq 1 30); do
  if wget -qO- http://127.0.0.1:8080/readyz; then break; fi
  sleep 1
done
url=http://127.0.0.1:8080/repositories/alpine/$branch
printf '%s\n' "$url/main" "$url/community" >/tmp/repos
apk --repositories-file /tmp/repos update
for n in 1 2; do
  root=/tmp/client$n
  mkdir -p "$root/etc/apk"
  cp -r /etc/apk/keys "$root/etc/apk/"
  cp /tmp/repos "$root/etc/apk/repositories"
  apk --root "$root" --initdb --no-cache --no-scripts add jq
  test -x "$root/usr/bin/jq"
  if [ "$n" = 1 ]; then
    misses=$(grep -c '"cache_result":"miss"' /tmp/bandar.log)
    test "$misses" -gt 2
  fi
done
test "$(grep -c '"cache_result":"miss"' /tmp/bandar.log)" = "$misses"
grep -q '"cache_result":"hit"' /tmp/bandar.log
