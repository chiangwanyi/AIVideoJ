#!/usr/bin/env bash
#
# 用 Cloudflare 快速隧道把本机服务临时挂到公网。
#
#   ./scripts/tunnel.sh start    起隧道（默认转发 127.0.0.1:8080）
#   ./scripts/tunnel.sh url      打印当前公网地址
#   ./scripts/tunnel.sh status   服务状态
#   ./scripts/tunnel.sh stop     关掉隧道
#
# 快速隧道用 trycloudflare.com 的随机域名，不需要 Cloudflare 账号，也不需要本地证书；
# 代价是：域名每次重启都会变，且没有任何鉴权 —— 谁拿到链接谁就能读写你的项目和密钥配置。
# 只用于自己临时用手机看一眼，用完 stop。
#
# 环境变量：PORT 后端端口（默认 8080）、CF_UNIT systemd unit 名、CLOUDFLARED 二进制路径。
set -euo pipefail

PORT="${PORT:-8080}"
UNIT="${CF_UNIT:-aivideoj-tunnel}"
CLOUDFLARED="${CLOUDFLARED:-$(command -v cloudflared || true)}"
[ -n "$CLOUDFLARED" ] || CLOUDFLARED="$HOME/.local/bin/cloudflared"

die() {
  echo "$*" >&2
  exit 1
}

# 只取「当前这一轮」的日志。journalctl -u 是按 unit 名累积的，里面还留着上次隧道
# 释放掉的域名，直接 tail -1 会把那个死域名当成现在的地址（访问就是 530）。
# InvocationID 每次启动都换，用它过滤才是这一轮的。
unit_log() {
  local inv=""
  inv="$(systemctl --user show -p InvocationID --value "${UNIT}.service" 2>/dev/null || true)"
  if [ -n "$inv" ]; then
    journalctl --user _SYSTEMD_INVOCATION_ID="$inv" --no-pager 2>/dev/null || true
  else
    journalctl --user -u "${UNIT}.service" -n 200 --no-pager 2>/dev/null || true
  fi
}

[ -x "$CLOUDFLARED" ] || die "找不到 cloudflared：$CLOUDFLARED（装好后用 CLOUDFLARED=/path/to/cloudflared 指定）"
command -v systemd-run >/dev/null || die "需要 systemd（WSL2 里请确认 /etc/wsl.conf 已启用 systemd）"

cmd="${1:-start}"

case "$cmd" in
  start)
    curl -sf -o /dev/null "http://127.0.0.1:${PORT}/api/health" ||
      die "后端没在 127.0.0.1:${PORT} 上响应，先 pnpm dev 或起 server/bin/aivideoj"
    systemctl --user stop "${UNIT}.service" >/dev/null 2>&1 || true
    systemctl --user reset-failed "${UNIT}.service" >/dev/null 2>&1 || true
    systemd-run --user --unit="$UNIT" --collect --setenv=HOME="$HOME" \
      "$CLOUDFLARED" tunnel --no-autoupdate --url "http://127.0.0.1:${PORT}" >/dev/null
    # 隧道注册要几秒，等这一轮日志里出现分配好的域名再返回
    for _ in $(seq 1 30); do
      url="$(unit_log | grep -o 'https://[a-z0-9-]*\.trycloudflare\.com' | tail -1 || true)"
      [ -n "$url" ] && break
      sleep 1
    done
    [ -n "${url:-}" ] || die "隧道起来了但没拿到域名，看日志：journalctl --user -u ${UNIT} -n 50"

    # 后端没配口令时，链接就是唯一凭据。这一步用「未认证请求 /api/projects 会不会被拒」判断，
    # 不新增探测接口：401 说明口令层开着，200 说明真裸奔。
    code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${PORT}/api/projects" || true)"
    if [ "$code" != "401" ]; then
      echo ""
      echo "警告：后端没有启用访问口令（/api/projects 返回 HTTP $code）。"
      echo "      这条链接现在就是唯一凭据，拿到的人能直接读写你的项目和密钥配置。"
      echo "      启用方式：用 AIVIDEOJ_PASSCODE=你的口令 重启后端，详见 README「临时公网访问」。"
      echo ""
    fi

    echo "公网地址：$url"
    echo "转发到：  http://127.0.0.1:${PORT}"
    echo "关闭：    $0 stop"
    ;;
  url)
    url="$(unit_log | grep -o 'https://[a-z0-9-]*\.trycloudflare\.com' | tail -1 || true)"
    [ -n "$url" ] || die "没有正在跑的隧道（$0 start）"
    echo "$url"
    ;;
  status)
    # 隧道停掉后 journal 里还留着上次分配的域名，只在 service 真的活着时才打印，免得误以为还在跑
    if systemctl --user is-active --quiet "${UNIT}.service"; then
      echo "active"
      "$0" url || true
    else
      echo "inactive"
    fi
    ;;
  stop)
    systemctl --user stop "${UNIT}.service" 2>/dev/null || true
    echo "隧道已关闭（域名作废，下次 start 会换一个新的）"
    ;;
  *)
    die "用法：$0 {start|url|status|stop}"
    ;;
esac
