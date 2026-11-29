#!/usr/bin/env bash

set -Eeuo pipefail

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# go.mod 在 server/ 下，所有 go 子命令必须在这个目录里执行，
# 从项目根跑 `go vet ./...` 只会得到 "directory prefix . does not contain main module"。
GO_DIR="$PROJECT_ROOT/server"
cd "$PROJECT_ROOT"

if [[ ! -f "$GO_DIR/go.mod" ]]; then
    echo "ERROR: 未找到 $GO_DIR/go.mod，无法执行 Go 验证。" >&2
    exit 1
fi

# 识别操作系统
OS="$(uname -s)"

case "$OS" in
    Linux)
        echo "Environment: Linux"
        ;;
    Darwin)
        echo "Environment: macOS"
        ;;
    *)
        echo "Unsupported OS: $OS"
        exit 1
        ;;
esac

# 项目内部缓存和临时目录
mkdir -p .cache/go-build .tmp/go .tmp/verify

export GOCACHE="$PROJECT_ROOT/.cache/go-build"
export GOTMPDIR="$PROJECT_ROOT/.tmp/go"
export TMPDIR="$PROJECT_ROOT/.tmp"
export TMP="$PROJECT_ROOT/.tmp"
export TEMP="$PROJECT_ROOT/.tmp"

echo "Go version:"
go version

# 验证结果
FAILED=0
declare -a RESULTS=()

# 执行单项检查，并记录结果
run_check() {
    local name="$1"
    shift

    echo
    echo "[$name]"

    if "$@"; then
        RESULTS+=("$name: PASS")
        echo "$name: PASS"
    else
        RESULTS+=("$name: FAIL")
        echo "$name: FAIL"
        FAILED=1
    fi
}

# 全仓 Go 格式检查
check_format() {
    local unformatted

    # 扫描 Go 源文件，排除 Git、缓存、临时目录、回收站和前端依赖。
    # find 或 gofmt 执行失败时，必须将其作为检查失败处理。
    if ! unformatted="$(
        find . \
            \( -type d \( \
                -name .git -o \
                -name .cache -o \
                -name .tmp -o \
                -name .Trash-0 -o \
                -name node_modules \
            \) -prune \) -o \
            \( -type f -name '*.go' -exec gofmt -l {} + \)
    )"; then
        echo "ERROR: gofmt scan failed." >&2
        return 1
    fi

    if [[ -n "$unformatted" ]]; then
        echo "Unformatted Go files:"
        printf '%s\n' "$unformatted"
        return 1
    fi

    return 0
}

echo
echo "========== Go Verification =========="

check_vet() {
    ( cd "$GO_DIR" && go vet ./... )
}

check_test() {
    ( cd "$GO_DIR" && go test ./... )
}

# 产物丢到 .tmp/verify，不在工作区里留二进制
check_build() {
    ( cd "$GO_DIR" && go build -o "$PROJECT_ROOT/.tmp/verify/aivideoj" ./cmd/aivideoj )
}

run_check "1/4 Format check" check_format
run_check "2/4 Vet" check_vet
run_check "3/4 Test" check_test
run_check "4/4 Build" check_build

# 最终结果汇总
echo
echo "========== Verification Summary =========="

for result in "${RESULTS[@]}"; do
    echo "  $result"
done

echo

if [[ "$FAILED" -ne 0 ]]; then
    echo "Verification FAILED."
    exit 1
fi

echo "All checks passed."
