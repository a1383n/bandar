#!/bin/sh
# Run in a disposable, network-isolated Alpine 3.23 container.
set -eu
cd "$(mktemp -d)"
arch=$(apk --print-arch)
apk --version
mkdir -p root/usr/share repo/main/"$arch" keys
openssl genrsa -out fixture.rsa 2048
openssl rsa -in fixture.rsa -pubout -out keys/fixture.rsa.pub
publish() {
  echo "$1" >root/usr/share/bandar-version
  dir=repo/main/$arch
  pkg=$dir/bandar-fixture-$1-r0.apk
  apk mkpkg --sign-key fixture.rsa -I name:bandar-fixture -I version:"$1-r0" \
    -I arch:"$arch" -F root -o "$pkg"
  apk mkndx --keys-dir "$PWD/keys" --sign-key fixture.rsa -o "$dir/Packages.adb" "$pkg"
}
publish 1
python3 -u -m http.server 18801 --bind 127.0.0.1 --directory repo >origin.log 2>&1 &
origin=$!
cat >config.yaml <<EOF
listen: 127.0.0.1:18802
data: ./data
repositories:
  - name: test
    type: alpine
    upstream: http://127.0.0.1:18801
    allow_private: true
    metadata_ttl: 1s
EOF
export BANDAR_ADMIN_TOKEN=$(openssl rand -hex 24)
"${BANDAR_TEST_BINARY:-/src/bin/alpine-test}" serve -config config.yaml 2>service.log &
pid=$!
trap 'kill "$origin" "$pid" || true; cat origin.log service.log' EXIT
prepare() {
  mkdir -p "$1/etc/apk"
  cp -r keys "$1/etc/apk/"
  echo "v3 http://127.0.0.1:18802/repositories/test/main" >"$1/etc/apk/repositories"
}
for n in $(seq 1 30); do
  if wget -qO- http://127.0.0.1:18802/readyz && wget -qO- http://127.0.0.1:18801/ >/dev/null; then break; fi
  sleep 1
done
for client in first second; do
  prepare "$client"
  apk --root "$PWD/$client" --initdb --no-cache add bandar-fixture
  test "$(cat "$client/usr/share/bandar-version")" = 1
done
test "$(grep -c 'GET .*1-r0.apk ' origin.log)" = 1
sleep 2
publish 2
apk --root "$PWD/first" --no-cache upgrade
test "$(cat first/usr/share/bandar-version)" = 2
sleep 2
publish 3
cp "$pkg" valid.apk
printf 'broken' >"$pkg"
prepare third
if apk --root "$PWD/third" --initdb --no-cache add bandar-fixture >failure.log 2>&1; then
  echo 'corrupt package accepted' >&2
  exit 1
fi
cat failure.log
grep -q 'GET .*3-r0.apk .*200' origin.log
test ! -e third/usr/share/bandar-version
cp valid.apk "$pkg"
python3 - "$arch" <<'PY'
import base64, os, sys, urllib.request
path = f"main/{sys.argv[1]}/bandar-fixture-3-r0.apk"
auth = base64.b64encode(("admin:" + os.environ["BANDAR_ADMIN_TOKEN"]).encode()).decode()
request = urllib.request.Request(
    "http://127.0.0.1:18802/admin/invalidate?repo=test&path=" + path,
    method="POST", headers={"Authorization": "Basic " + auth, "X-Bandar-Admin": "1"})
with urllib.request.urlopen(request, timeout=5) as response:
    assert 200 <= response.status < 300
PY
apk --root "$PWD/third" --initdb --no-cache add bandar-fixture
test "$(cat third/usr/share/bandar-version)" = 3
