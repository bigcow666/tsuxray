#!/bin/bash
# Build TsuXray APK (arm64). Tunnel core is built-in only: the gomobile
# integrated core (mobile.aar, tsubasa/yamabiko 314.75 + Android TUN)
# is built from core/ source with gomobile when missing; it is not
# downloaded and not stored in git.
# Xray core, hev-socks5-tunnel and geodata are downloaded at build time.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
SRC=$ROOT/app
WORK=$ROOT/build
CORES=$ROOT/cores
MOBILE_AAR=${MOBILE_AAR:-$CORES/mobile.aar}
# 3910: stale-aar trap -- the aar must match core/ source (the
# A core interface change would otherwise compile-fail or, worse,
# silently ship an old core). Rebind when the source hash moved.
CORE_HASH=$(find core -name '*.go' -type f | sort | xargs sha256sum | sha256sum | cut -d' ' -f1)
if [ ! -f "$MOBILE_AAR" ] || [ "$(cat "$MOBILE_AAR.stamp" 2>/dev/null)" != "$CORE_HASH" ]; then
  # Build the integrated core from core/ source (314.75).
  # Toolchain: Go 1.27.5 (go.mod), gomobile/gobind, Android NDK r27c,
  # JDK 17+. Exact command:
  #   (cd core/yamabiko && gomobile bind -target=android/arm64 \
  #      -androidapi 26 -o ../../cores/mobile.aar ./mobile)
  echo "building mobile.aar from core/ with gomobile..."
  mkdir -p "$CORES"
  GZ=core/yamabiko/internal/countries/networks.gz
  if [ ! -f "$GZ" ] && [ -f "$GZ.b64" ]; then
    base64 -d "$GZ.b64" > "$GZ"
  fi
  command -v gomobile >/dev/null || { echo "error: gomobile not in PATH (go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init)" >&2; exit 1; }
  : "${ANDROID_NDK_HOME:?set ANDROID_NDK_HOME to Android NDK r27c}"
  (cd core/yamabiko && gomobile bind -target=android/arm64 -androidapi 26 -o "$MOBILE_AAR" ./mobile)
  echo "$CORE_HASH" > "$MOBILE_AAR.stamp"
  echo "BIND_OK $MOBILE_AAR"
fi
rm -rf "$WORK"
mkdir -p "$WORK/classes" "$WORK/dex" "$WORK/apk/lib/arm64-v8a" "$WORK/mobile-aar" "$CORES" "$SRC/assets"

ANDROID_HOME=${ANDROID_HOME:-$HOME/Android/Sdk}
BT=$(ls -d "$ANDROID_HOME"/build-tools/*/ | sort -V | tail -1)
AJAR=$(ls "$ANDROID_HOME"/platforms/android-*/android.jar | sort -V | tail -1)
echo "build-tools: $BT"
echo "android.jar: $AJAR"

if [ ! -f "$CORES/libxray.so" ]; then
  echo "downloading Xray core..."
  curl -fsSL -o "$CORES/xray.zip" \
    https://github.com/XTLS/Xray-core/releases/latest/download/Xray-android-arm64-v8a.zip
  unzip -o -q "$CORES/xray.zip" -d "$CORES/xray"
  cp "$CORES/xray/xray" "$CORES/libxray.so"
  cp "$CORES/xray/geoip.dat" "$CORES/xray/geosite.dat" "$SRC/assets/"
fi
if [ ! -f "$CORES/libhev-socks5-tunnel.so" ]; then
  # No prebuilt AAR is published at a stable URL; build hev from
  # source at a pinned tag with the NDK (verified r27c).
  echo "building hev-socks5-tunnel from source..."
  : "${ANDROID_NDK_HOME:?set ANDROID_NDK_HOME to Android NDK r27c}"
  HEV_TAG=${HEV_TAG:-2.20.0}
  rm -rf "$CORES/hev-src"; mkdir -p "$CORES/hev-src"
  git clone --recursive --depth 1 --branch "$HEV_TAG" \
    https://github.com/heiher/hev-socks5-tunnel "$CORES/hev-src/jni"
  (cd "$CORES/hev-src" && "$ANDROID_NDK_HOME/ndk-build" APP_ABI=arm64-v8a)
  cp "$CORES/hev-src/libs/arm64-v8a/libhev-socks5-tunnel.so" "$CORES/"
fi

unzip -q -o "$MOBILE_AAR" -d "$WORK/mobile-aar"
GOJNI="$WORK/mobile-aar/jni/arm64-v8a/libgojni.so"
[ -f "$WORK/mobile-aar/classes.jar" ] && [ -f "$GOJNI" ] || { echo "error: bad mobile.aar" >&2; exit 1; }

javac -encoding UTF-8 -source 11 -target 11 -cp "$AJAR:$WORK/mobile-aar/classes.jar" \
  -d "$WORK/classes" $(find "$SRC" -name '*.java')
mkdir -p "$WORK/mobile-classes"
unzip -q -o "$WORK/mobile-aar/classes.jar" -d "$WORK/mobile-classes"
# d8 chokes on empty MethodParameters names; strip that attribute.
python3 - "$WORK/classes" "$WORK/mobile-classes" <<'PYEOF'
import struct, sys, pathlib
def strip(data):
    assert data[:4] == b'\xca\xfe\xba\xbe'
    pos = 8; cp_count = struct.unpack_from('>H', data, pos)[0]; pos += 2
    utf8 = {}; i = 1
    while i < cp_count:
        tag = data[pos]; pos += 1
        if tag == 1:
            ln = struct.unpack_from('>H', data, pos)[0]; pos += 2
            utf8[i] = data[pos:pos+ln].decode('utf-8', 'replace'); pos += ln
        elif tag in (7, 8, 16, 19, 20): pos += 2
        elif tag == 15: pos += 3
        elif tag in (9, 10, 11, 12, 17, 18, 3, 4): pos += 4
        elif tag in (5, 6): pos += 8; i += 1
        else: raise ValueError('bad cp tag %d' % tag)
        i += 1
    out = bytearray(data[:pos])
    start = pos; pos += 6
    ic = struct.unpack_from('>H', data, pos)[0]; pos += 2 + 2 * ic
    out += data[start:pos]
    def members(pos):
        cnt = struct.unpack_from('>H', data, pos)[0]; pos += 2
        buf = bytearray(struct.pack('>H', cnt))
        for _ in range(cnt):
            buf += data[pos:pos+6]; pos += 6
            ac = struct.unpack_from('>H', data, pos)[0]; pos += 2
            attrs = []
            for _ in range(ac):
                astart = pos
                name_idx = struct.unpack_from('>H', data, pos)[0]; pos += 2
                ln = struct.unpack_from('>I', data, pos)[0]; pos += 4 + ln
                if utf8.get(name_idx) != 'MethodParameters':
                    attrs.append(data[astart:pos])
            buf += struct.pack('>H', len(attrs)) + b''.join(attrs)
        return pos, bytes(buf)
    pos, b = members(pos); out += b
    pos, b = members(pos); out += b
    out += data[pos:]
    return bytes(out)
for root in sys.argv[1:]:
    for p in pathlib.Path(root).rglob('*.class'):
        orig = p.read_bytes(); out = strip(orig)
        if out != orig: p.write_bytes(out)
PYEOF
"$BT/d8" --lib "$AJAR" --min-api 26 --output "$WORK/dex" \
  $(find "$WORK/classes" "$WORK/mobile-classes" -name '*.class')
"$BT/aapt2" compile --dir "$SRC/res" -o "$WORK/res.zip"
"$BT/aapt2" link -o "$WORK/base.apk" -I "$AJAR" \
  --manifest "$SRC/AndroidManifest.xml" -A "$SRC/assets" \
  --min-sdk-version 26 --target-sdk-version 34 "$WORK/res.zip"
cp "$WORK/dex/classes.dex" "$WORK/apk/"
cp "$GOJNI" "$WORK/apk/lib/arm64-v8a/libgojni.so"
cp "$CORES/libxray.so" "$CORES/libhev-socks5-tunnel.so" "$WORK/apk/lib/arm64-v8a/"
(cd "$WORK/apk" && zip -q -r "$WORK/base.apk" classes.dex lib)
"$BT/zipalign" -f -p 4 "$WORK/base.apk" "$WORK/aligned.apk"

KEYSTORE=${KEYSTORE:-$ROOT/debug.keystore}
KEYSTORE_PASS=${KEYSTORE_PASS:-android}
if [ ! -f "$KEYSTORE" ]; then
  echo "ERROR: keystore missing: $KEYSTORE (never generate a fresh one; set KEYSTORE to the existing signing keystore)" >&2
  exit 1
fi
"$BT/apksigner" sign --ks "$KEYSTORE" --ks-pass "pass:$KEYSTORE_PASS" \
  --key-pass "pass:$KEYSTORE_PASS" --out "$ROOT/tsuxray.apk" "$WORK/aligned.apk"
"$BT/apksigner" verify --verbose "$ROOT/tsuxray.apk"
ls -lh "$ROOT/tsuxray.apk"
