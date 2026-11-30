package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 共享口令：给「临时挂到公网上看一眼」准备的一道门。
//
// 定位要清楚 —— 它不是账号体系。口令只有一个，谁拿到都能进，进去之后都是同一个人，
// 没有谁能做什么的区分。它只解决一个问题：链接被转发/被扫到之后，别人不能直接读写你的数据。
// 需要「张三能看、李四不能」这种，得上 Cloudflare Access 或真正的登录，那是另一件事。
//
// 未设置 AIVIDEOJ_PASSCODE 时整层不启用，本地开发和跑测试不受影响。

const (
	authCookie = "aivideoj_auth"
	loginPath  = "/login"
	logoutPath = "/logout"

	// 会话有效期。临时对外看一眼的场景，一周够用，不必反复输。
	authTTL = 7 * 24 * time.Hour

	// 同一来源在窗口内失败到这个次数就先拒了。公网上敞开一个口令输入框，
	// 没有限速等于把爆破交给对方脚本。
	authMaxFails = 10
	authFailWin  = 10 * time.Minute
)

type passcode struct {
	key []byte // SHA-256(口令)，当 HMAC key 用；不存明文
	ttl time.Duration

	mu    sync.Mutex
	fails map[string]*failRec
}

type failRec struct {
	n     int
	since time.Time
}

// newPasscode 返回 nil 表示不启用。调用方拿到 nil 就直接跳过整层。
func newPasscode(code string) *passcode {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(code))
	return &passcode{key: sum[:], ttl: authTTL, fails: map[string]*failRec{}}
}

// issue 生成 cookie 值 "<过期时间戳>.<签名>"。
// 不落库、不存 session 表：重启进程后没过期的会话照样有效，因为签名能自己验回来。
func (p *passcode) issue(now time.Time) string {
	exp := strconv.FormatInt(now.Add(p.ttl).Unix(), 10)
	return exp + "." + p.sign(exp)
}

func (p *passcode) sign(exp string) string {
	m := hmac.New(sha256.New, p.key)
	m.Write([]byte("v1|" + exp))
	return hex.EncodeToString(m.Sum(nil)[:16])
}

func (p *passcode) valid(raw string, now time.Time) bool {
	exp, sig, ok := strings.Cut(raw, ".")
	if !ok {
		return false
	}
	if !hmac.Equal([]byte(sig), []byte(p.sign(exp))) {
		return false
	}
	ts, err := strconv.ParseInt(exp, 10, 64)
	if err != nil {
		return false
	}
	return now.Unix() < ts
}

// check 比对用户提交的口令。走散列后常数时间比较，避免按字节比较泄露前缀。
func (p *passcode) check(code string) bool {
	sum := sha256.Sum256([]byte(strings.TrimSpace(code)))
	return hmac.Equal(sum[:], p.key)
}

// middleware 是最外层的门：静态页面、静态资源、API 全都要过。
// 只放行三样——登录页本身、登出、健康检查（隧道脚本和 systemd 探活靠它）。
func (p *passcode) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case loginPath:
			p.serveLogin(w, r)
			return
		case logoutPath:
			http.SetCookie(w, &http.Cookie{
				Name: authCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
			})
			http.Redirect(w, r, loginPath, http.StatusSeeOther)
			return
		case "/api/health":
			// 探活不该被口令挡住：挡住的话 tunnel.sh 的前置检查和 systemd 都会误判服务挂了
			next.ServeHTTP(w, r)
			return
		}

		if c, err := r.Cookie(authCookie); err == nil && p.valid(c.Value, time.Now()) {
			next.ServeHTTP(w, r)
			return
		}

		// API 返回 401 让前端能识别；页面请求直接带去登录页。
		// 不这么做的话，前端 XHR 会拿到一坨登录页 HTML 然后报「JSON 解析失败」。
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusUnauthorized, "需要访问口令")
			return
		}
		http.Redirect(w, r, loginPath+"?next="+url.QueryEscape(r.URL.Path), http.StatusSeeOther)
	})
}

func (p *passcode) serveLogin(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p.renderLogin(w, http.StatusOK, "", safeNext(r.URL.Query().Get("next")))
	case http.MethodPost:
		next := safeNext(r.FormValue("next"))
		ip := clientIP(r)
		if wait, blocked := p.blocked(ip); blocked {
			p.renderLogin(w, http.StatusTooManyRequests,
				"失败次数过多，请 "+wait.Round(time.Minute).String()+" 后再试", next)
			return
		}
		if !p.check(r.FormValue("code")) {
			p.recordFail(ip)
			p.renderLogin(w, http.StatusUnauthorized, "口令不对", next)
			return
		}
		p.clearFails(ip)
		http.SetCookie(w, &http.Cookie{
			Name:     authCookie,
			Value:    p.issue(time.Now()),
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   isHTTPS(r),
			MaxAge:   int(p.ttl / time.Second),
		})
		http.Redirect(w, r, next, http.StatusSeeOther)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (p *passcode) renderLogin(w http.ResponseWriter, status int, msg, next string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := loginTmpl.Execute(w, struct {
		Error string
		Next  string
	}{msg, next}); err != nil {
		log.Printf("render login page: %v", err)
	}
}

func (p *passcode) blocked(ip string) (time.Duration, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, ok := p.fails[ip]
	if !ok {
		return 0, false
	}
	now := time.Now()
	if now.Sub(rec.since) > authFailWin {
		delete(p.fails, ip)
		return 0, false
	}
	if rec.n < authMaxFails {
		return 0, false
	}
	return rec.since.Add(authFailWin).Sub(now), true
}

func (p *passcode) recordFail(ip string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	rec, ok := p.fails[ip]
	if !ok || now.Sub(rec.since) > authFailWin {
		// 顺手清一遍过期记录，别让 map 随着来源增多一直涨
		for k, v := range p.fails {
			if now.Sub(v.since) > authFailWin {
				delete(p.fails, k)
			}
		}
		p.fails[ip] = &failRec{n: 1, since: now}
		return
	}
	rec.n++
}

func (p *passcode) clearFails(ip string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.fails, ip)
}

// safeNext 只接受站内绝对路径。next 来自查询串，不校验就是开放重定向。
func safeNext(v string) string {
	if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") {
		return "/"
	}
	return v
}

// clientIP 取真实来源。经 Cloudflare 隧道进来时 RemoteAddr 永远是 127.0.0.1，
// 不用 CF-Connecting-IP 的话所有访客会共用一个限速额度，一个人输错就把门锁了。
// 直连时该头可伪造，权衡下来比误锁自己更划算（这是单人临时服务）。
func clientIP(r *http.Request) string {
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		return v
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// isHTTPS 决定 cookie 要不要 Secure。本地 http://127.0.0.1 带 Secure 会直接被浏览器丢掉，
// 隧道走的是 https（cloudflared 会补 X-Forwarded-Proto）。
func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

var loginTmpl = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="robots" content="noindex, nofollow">
<title>需要访问口令 · AIVideoJ</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body {
    margin: 0; min-height: 100dvh; display: grid; place-items: center;
    padding: 24px; background: #09090b; color: #e4e4e7;
    font: 14px/1.6 -apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans SC", sans-serif;
  }
  form { width: 100%; max-width: 340px; }
  .badge {
    width: 34px; height: 34px; display: grid; place-items: center; margin-bottom: 18px;
    border-radius: 9px; font-weight: 800; font-size: 12px; letter-spacing: -.02em; color: #09090b;
    background: linear-gradient(135deg, #8b5cf6, #22d3ee);
  }
  h1 { margin: 0 0 6px; font-size: 18px; font-weight: 600; letter-spacing: -.01em; }
  .hint { margin: 0 0 20px; font-size: 13px; color: #a1a1aa; }
  .err {
    margin: 0 0 14px; padding: 9px 12px; border-radius: 8px; font-size: 13px;
    color: #fca5a5; background: rgba(248, 113, 113, .1); border: 1px solid rgba(248, 113, 113, .28);
  }
  input {
    width: 100%; height: 46px; padding: 0 14px; margin-bottom: 12px;
    border-radius: 9px; border: 1px solid rgba(255, 255, 255, .12); background: #141417; color: #f4f4f5;
    font-size: 16px; outline: none;
  }
  input:focus { border-color: rgba(139, 92, 246, .7); }
  button {
    width: 100%; height: 46px; border: 0; border-radius: 9px; cursor: pointer;
    font-size: 14px; font-weight: 600; color: #09090b;
    background: linear-gradient(135deg, #8b5cf6, #22d3ee);
  }
  button:active { opacity: .85; }
  .foot { margin-top: 18px; font-size: 11.5px; color: #71717a; }
</style>
</head>
<body>
<form method="post" action="/login">
  <div class="badge">AI</div>
  <h1>需要访问口令</h1>
  <p class="hint">这台服务临时开在公网上，先证明你有权访问。</p>
  {{if .Error}}<p class="err">{{.Error}}</p>{{end}}
  <input type="hidden" name="next" value="{{.Next}}">
  <input type="password" name="code" placeholder="访问口令" autocomplete="current-password"
         enterkeyhint="go" autofocus required>
  <button type="submit">进入</button>
  <p class="foot">口令由服务端的 AIVIDEOJ_PASSCODE 决定，登录状态保留 7 天。</p>
</form>
<script>
  document.querySelector('form').addEventListener('submit', function () {
    var next = this.querySelector('input[name=next]');
    if (location.hash && next.value.indexOf('#') < 0) next.value += location.hash;
  });
</script>
</body>
</html>
`))
