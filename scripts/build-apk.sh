#!/bin/bash
# Build TsuXray APK. Cores and geodata are downloaded at build time,
# they are not stored in this repository:
#   - tunnel core: bigcow666/yamabiko releases (yamabiko-android-arm64)
#   - Xray core + geoip/geosite: XTLS/Xray-core releases (android arm64)
#   - hev-socks5-tunnel: heiher/hev-socks5-tunnel releases (AAR)
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
SRC=$ROOT/app
WORK=$ROOT/build
CORES=$ROOT/cores
mkdir -p "$WORK/classes" "$WORK/dex" "$WORK/apk/lib/arm64-v8a" "$CORES" "$SRC/assets"

ANDROID_HOME=${ANDROID_HOME:-$HOME/Android/Sdk}
BT=$(ls -d "$ANDROID_HOME"/build-tools/*/ | sort -V | tail -1)
AJAR=$(ls "$ANDROID_HOME"/platforms/android-*/android.jar | sort -V | tail -1)
echo "build-tools: $BT"
echo "android.jar: $AJAR"

# --- download cores (skip if already present) ---
if [ ! -f "$CORES/libyamabiko.so" ]; then
  echo "downloading tunnel core..."
  curl -fsSL -o "$CORES/libyamabiko.so" \
    https://github.com/bigcow666/yamabiko/releases/latest/download/yamabiko-android-arm64
fi
if [ ! -f "$CORES/libxray.so" ]; then
  echo "downloading Xray core..."
  curl -fsSL -o "$CORES/xray.zip" \
    https://github.com/XTLS/Xray-core/releases/latest/download/Xray-android-arm64-v8a.zip
  unzip -o -q "$CORES/xray.zip" -d "$CORES/xray"
  cp "$CORES/xray/xray" "$CORES/libxray.so"
  cp "$CORES/xray/geoip.dat" "$CORES/xray/geosite.dat" "$SRC/assets/"
fi
if [ ! -f "$CORES/libhev-socks5-tunnel.so" ]; then
  echo "downloading hev-socks5-tunnel..."
  # Set HEV_AAR_URL if the upstream asset name changes.
  HEV_AAR_URL=${HEV_AAR_URL:-https://github.com/heiher/hev-socks5-tunnel/releases/download/2.21.0/hev-socks5-tunnel-2.21.0.aar}
  curl -fsSL -o "$CORES/hev.aar" "$HEV_AAR_URL"
  unzip -o -q "$CORES/hev.aar" -d "$CORES/hev"
  cp "$CORES/hev/jni/arm64-v8a/libhev-socks5-tunnel.so" "$CORES/"
fi

# --- compile ---
javac -encoding UTF-8 -source 11 -target 11 -cp "$AJAR" -d "$WORK/classes" \
  $(find "$SRC" -name '*.java')
"$BT/d8" --lib "$AJAR" --min-api 26 --output "$WORK/dex" \
  $(find "$WORK/classes" -name '*.class')
"$BT/aapt2" compile --dir "$SRC/res" -o "$WORK/res.zip"
"$BT/aapt2" link -o "$WORK/base.apk" -I "$AJAR" \
  --manifest "$SRC/AndroidManifest.xml" -A "$SRC/assets" \
  --min-sdk-version 26 --target-sdk-version 34 "$WORK/res.zip"
cp "$WORK/dex/classes.dex" "$WORK/apk/"
cp "$CORES/libyamabiko.so" "$CORES/libxray.so" \
   "$CORES/libhev-socks5-tunnel.so" "$WORK/apk/lib/arm64-v8a/"
(cd "$WORK/apk" && zip -q -r "$WORK/base.apk" classes.dex lib)
"$BT/zipalign" -f -p 4 "$WORK/base.apk" "$WORK/aligned.apk"

KEYSTORE=${KEYSTORE:-$ROOT/debug.keystore}
KEYSTORE_PASS=${KEYSTORE_PASS:-android}
if [ ! -f "$KEYSTORE" ]; then
  keytool -genkeypair -keystore "$KEYSTORE" -storepass "$KEYSTORE_PASS" \
    -keypass "$KEYSTORE_PASS" -alias debug -keyalg RSA -keysize 2048 \
    -validity 10000 -dname "CN=Debug,O=Local,C=CN"
fi
"$BT/apksigner" sign --ks "$KEYSTORE" --ks-pass "pass:$KEYSTORE_PASS" \
  --key-pass "pass:$KEYSTORE_PASS" --out "$ROOT/tsuxray.apk" "$WORK/aligned.apk"
"$BT/apksigner" verify --verbose "$ROOT/tsuxray.apk"
ls -lh "$ROOT/tsuxray.apk"
