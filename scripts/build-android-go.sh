#!/usr/bin/env bash

# 把 server/cmd/aivideoj 编成 Android 的 c-shared 库（libaivideoj.so），丢进 APK 的原生库目录。
#
# 为什么是 c-shared 而不是可执行文件：Android 的 sandbox 不允许 app 从可写目录
# exec 自己带来的二进制（targetSdk 29+ 起 SELinux 直接拒），Tauri 的 externalBin
# 在移动端也不支持。唯一稳的形态是让后端作为**库**被加载，在宿主进程里跑。
#
# 用法：scripts/build-android-go.sh [arm64|arm|x86_64]
# 需要：ANDROID_NDK_HOME（或 ANDROID_HOME/ndk/<最新>），Go 1.26+

set -Eeuo pipefail

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_DIR="$PROJECT_ROOT/server"

ABI="${1:-arm64}"
# Tauri 2 的 Android minSdk 是 24，低于它装了也起不来。
API_LEVEL="${API_LEVEL:-24}"

case "$ABI" in
    arm64)
        GOARCH_TARGET=arm64
        C_TRIPLE=aarch64-linux-android
        JNI_ABI=arm64-v8a
        ;;
    arm)
        GOARCH_TARGET=arm
        C_TRIPLE=armv7a-linux-androideabi
        JNI_ABI=armeabi-v7a
        ;;
    x86_64)
        GOARCH_TARGET=amd64
        C_TRIPLE=x86_64-linux-android
        JNI_ABI=x86_64
        ;;
    *)
        echo "ERROR: 不认识的 ABI: $ABI（支持 arm64 / arm / x86_64）" >&2
        exit 1
        ;;
esac

if [[ ! -f "$GO_DIR/go.mod" ]]; then
    echo "ERROR: 未找到 $GO_DIR/go.mod" >&2
    exit 1
fi

# NDK 定位：显式变量优先，其次 $ANDROID_HOME/ndk 下版本号最大的一个。
NDK="${ANDROID_NDK_HOME:-${ANDROID_NDK_ROOT:-}}"
if [[ -z "$NDK" && -n "${ANDROID_HOME:-}" && -d "$ANDROID_HOME/ndk" ]]; then
    NDK="$ANDROID_HOME/ndk/$(ls -1 "$ANDROID_HOME/ndk" | sort -V | tail -1)"
fi
if [[ -z "$NDK" || ! -d "$NDK" ]]; then
    echo "ERROR: 找不到 Android NDK。设 ANDROID_NDK_HOME，或把 NDK 装到 \$ANDROID_HOME/ndk/。" >&2
    exit 1
fi

case "$(uname -s)" in
    Linux)  NDK_HOST=linux-x86_64 ;;
    Darwin) NDK_HOST=darwin-x86_64 ;;
    *)
        echo "ERROR: 不支持在 $(uname -s) 上构建 Android 产物。" >&2
        exit 1
        ;;
esac

CC_BIN="$NDK/toolchains/llvm/prebuilt/$NDK_HOST/bin/${C_TRIPLE}${API_LEVEL}-clang"
if [[ ! -x "$CC_BIN" ]]; then
    echo "ERROR: 找不到交叉编译器 $CC_BIN" >&2
    exit 1
fi

# jniLibs 的目录名必须是 Android ABI 名（arm64-v8a / armeabi-v7a / x86_64），
# 不是 GOARCH。写错的话 Gradle 会静默跳过，APK 里根本没有这个 .so。
OUT_DIR="${OUT_DIR:-$PROJECT_ROOT/src-tauri/gen/android/app/src/main/jniLibs/$JNI_ABI}"
mkdir -p "$OUT_DIR"

# 缓存放工作区内（AGENTS.md §0.3），不要污染 ~/.cache。
mkdir -p "$PROJECT_ROOT/.cache/go-build-android" "$PROJECT_ROOT/.tmp/go"

export GOCACHE="$PROJECT_ROOT/.cache/go-build-android"
export GOTMPDIR="$PROJECT_ROOT/.tmp/go"
export GOOS=android
export GOARCH="$GOARCH_TARGET"
export CGO_ENABLED=1
export CC="$CC_BIN"

echo "ABI=$ABI  GOARCH=$GOARCH_TARGET  API=$API_LEVEL"
echo "CC=$CC_BIN"
echo "OUT=$OUT_DIR/libaivideoj.so"

cd "$GO_DIR"
# -s -w 去符号表；-z max-page-size=16384 是 Android 15 起的 16KB 页要求，
# Play 对新上架应用强制校验，缺了会在真机/审核阶段炸。
go build \
    -tags cshared \
    -buildmode=c-shared \
    -trimpath \
    -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" \
    -o "$OUT_DIR/libaivideoj.so" ./cmd/aivideoj

echo "OK: $(du -h "$OUT_DIR/libaivideoj.so" | cut -f1)  $OUT_DIR/libaivideoj.so"

# c-shared 会顺带吐一个同名 .h，jniLibs 里用不着，别让它混进构建目录。
rm -f "$OUT_DIR/libaivideoj.h"
