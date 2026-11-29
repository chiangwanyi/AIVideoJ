#!/usr/bin/env bash

# 一条命令出可安装的 arm64 APK：
#   Go 后端 → jniLibs → Tauri release（unsigned）→ zipalign → apksigner → 成品
#
# 用法：scripts/build-android-apk.sh [arm64|x86_64]
# 需要：ANDROID_HOME/NDK（~/.android_env.sh）、Rust android target、pnpm 依赖
#
# 签名密钥在用户级文件里，仓库里放不进去：
#   ~/.android/aivideoj-release.keystore
#   ~/.android/keystore.properties   (storeFile / storePassword / keyAlias / keyPassword)
# 想换密钥就覆盖这两个文件，或用 AIVIDEOJ_KEYSTORE / AIVIDEOJ_KEYSTORE_PROPS 指别处。

set -Eeuo pipefail

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ABI="${1:-arm64}"

# Go 侧用 ABI 名（arm64 / x86_64），Tauri CLI 用 Rust target triple 名（aarch64 / x86_64）。
case "$ABI" in
    arm64)  RUST_TARGET=aarch64 ;;
    x86_64) RUST_TARGET=x86_64 ;;
    *) echo "ERROR: 不认识的 ABI: $ABI（支持 arm64 / x86_64）" >&2; exit 1 ;;
esac

cd "$PROJECT_ROOT"

: "${ANDROID_HOME:?没有 ANDROID_HOME，先 source ~/.android_env.sh}"

BUILD_TOOLS="$(ls -d "$ANDROID_HOME/build-tools/"*/ 2>/dev/null | sort -V | tail -1)"
BUILD_TOOLS="${BUILD_TOOLS%/}"
[[ -x "$BUILD_TOOLS/apksigner" ]] || { echo "ERROR: 找不到 apksigner（$BUILD_TOOLS）" >&2; exit 1; }

KS="${AIVIDEOJ_KEYSTORE:-$HOME/.android/aivideoj-release.keystore}"
KS_PROPS="${AIVIDEOJ_KEYSTORE_PROPS:-$HOME/.android/keystore.properties}"
[[ -f "$KS" ]] || { echo "ERROR: 找不到签名密钥 $KS" >&2; exit 1; }
[[ -f "$KS_PROPS" ]] || { echo "ERROR: 找不到密钥配置 $KS_PROPS" >&2; exit 1; }

prop() { grep -E "^$1=" "$KS_PROPS" | tail -1 | cut -d= -f2-; }
ALIAS="$(prop keyAlias)"
[[ -n "$ALIAS" ]] || { echo "ERROR: $KS_PROPS 缺 keyAlias" >&2; exit 1; }

# 密码走文件传给 apksigner，不要出现在命令行里（ps 能看到）。
PASS_DIR="$(mktemp -d)"
trap 'rm -rf "$PASS_DIR"' EXIT
prop storePassword > "$PASS_DIR/store"
prop keyPassword > "$PASS_DIR/key"
chmod 600 "$PASS_DIR/store" "$PASS_DIR/key"

VERSION="$(python3 -c 'import json;print(json.load(open("src-tauri/tauri.conf.json"))["version"])')"
OUT_DIR="$PROJECT_ROOT/build/apk"
OUT="$OUT_DIR/aivideoj-$VERSION-$ABI.apk"

echo "==> 1/4 编 Go 后端"
bash scripts/build-android-go.sh "$ABI"

echo "==> 2/4 Tauri release（unsigned）"
pnpm tauri android build --apk --target "$RUST_TARGET"

UNSIGNED="$PROJECT_ROOT/src-tauri/gen/android/app/build/outputs/apk/universal/release/app-universal-release-unsigned.apk"
[[ -f "$UNSIGNED" ]] || { echo "ERROR: 没找到 $UNSIGNED" >&2; exit 1; }

mkdir -p "$OUT_DIR"
ALIGNED="$PASS_DIR/aligned.apk"

echo "==> 3/4 zipalign"
"$BUILD_TOOLS/zipalign" -p -f 4 "$UNSIGNED" "$ALIGNED"

echo "==> 4/4 apksigner"
"$BUILD_TOOLS/apksigner" sign \
    --ks "$KS" --ks-key-alias "$ALIAS" \
    --ks-pass "file:$PASS_DIR/store" --key-pass "file:$PASS_DIR/key" \
    --out "$OUT" "$ALIGNED"

"$BUILD_TOOLS/apksigner" verify --print-certs "$OUT" | head -4

echo
echo "OK: $(du -h "$OUT" | cut -f1)  $OUT"
