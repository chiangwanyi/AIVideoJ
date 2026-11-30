package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

// send 发一个请求。body 非空时按表单提交；mutate 用来加 cookie / 头。
func send(h http.Handler, method, target, body string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if mutate != nil {
		mutate(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func newAuth(t *testing.T) (http.Handler, *passcode) {
	t.Helper()
	p := newPasscode("s3cret")
	if p == nil {
		t.Fatal("配了口令却没有启用到 auth 层")
	}
	return p.middleware(okHandler()), p
}

func TestPasscodeDisabledWhenEmpty(t *testing.T) {
	for _, code := range []string{"", "   ", "\t\n"} {
		if p := newPasscode(code); p != nil {
			t.Fatalf("口令为 %q 时应该不启用", code)
		}
	}
}

func TestPasscodeBlocksAnonymous(t *testing.T) {
	h, _ := newAuth(t)

	// API 必须是 401 JSON，前端才能识别成「没登录」而不是「返回了奇怪的 HTML」
	w := send(h, http.MethodGet, "/api/projects", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("API 未认证应 401，实际 %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("API 未认证应返回 JSON，实际 %q", ct)
	}

	// 页面请求跳登录页，并把原地址带过去
	w = send(h, http.MethodGet, "/p/1", "", nil)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("页面未认证应 303，实际 %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/login?next=%2Fp%2F1" {
		t.Fatalf("跳到登录页的地址不对: %q", loc)
	}
}

// 探活不能被口令挡住，否则隧道脚本和 systemd 会把「要口令」误判成「服务挂了」。
func TestPasscodeAllowsHealth(t *testing.T) {
	h, _ := newAuth(t)
	if w := send(h, http.MethodGet, "/api/health", "", nil); w.Code != http.StatusOK {
		t.Fatalf("健康检查应放行，实际 %d", w.Code)
	}
}

func TestPasscodeLoginFlow(t *testing.T) {
	h, _ := newAuth(t)

	w := send(h, http.MethodGet, "/login", "", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<form") {
		t.Fatalf("登录页没渲染出来: %d %q", w.Code, w.Body.String()[:40])
	}

	// 错口令：401，页面里要能看到提示
	w = send(h, http.MethodPost, "/login", "code=wrong", nil)
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "口令不对") {
		t.Fatalf("错口令应 401 并提示，实际 %d", w.Code)
	}

	// 对的口令：303 落到 next，并下发 cookie
	w = send(h, http.MethodPost, "/login", "code=s3cret&next=%2Fp%2F1", nil)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("正确口令应 303，实际 %d", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/p/1" {
		t.Fatalf("登录后应回原地址，实际 %q", loc)
	}
	cookies := w.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("登录成功却没下发 cookie")
	}
	auth := cookies[0]
	if !auth.HttpOnly || auth.Value == "" {
		t.Fatalf("cookie 属性不对: %+v", auth)
	}

	// 带着 cookie 就能进
	w = send(h, http.MethodGet, "/api/projects", "", func(r *http.Request) {
		r.AddCookie(auth)
	})
	if w.Code != http.StatusOK {
		t.Fatalf("带 cookie 应放行，实际 %d", w.Code)
	}

	// 口令前后有空格的粘贴习惯要容忍
	w = send(h, http.MethodPost, "/login", "code=++s3cret++", nil)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("带空格的口令应该也认，实际 %d", w.Code)
	}
}

func TestPasscodeCookieForgeryAndExpiry(t *testing.T) {
	h, p := newAuth(t)
	now := time.Now()

	// 改签名（保证末位真的变了，否则原值就是 0 时测了个空气）
	raw := p.issue(now)
	repl := byte('0')
	if raw[len(raw)-1] == '0' {
		repl = '1'
	}
	forged := raw[:len(raw)-1] + string(repl)
	if p.valid(forged, now) {
		t.Fatal("改过签名的 cookie 不该通过")
	}

	// 改过期时间（想给自己续命）
	_, sig, _ := strings.Cut(raw, ".")
	future := "9999999999." + sig
	if p.valid(future, now) {
		t.Fatal("改过过期时间的 cookie 不该通过")
	}

	// 真的过期
	stale := p.issue(now.Add(-authTTL - time.Hour))
	if p.valid(stale, now) {
		t.Fatal("过期 cookie 不该通过")
	}

	// 不是自家格式
	for _, bad := range []string{"", "abc", "abc.def", "123."} {
		if p.valid(bad, now) {
			t.Fatalf("垃圾 cookie %q 不该通过", bad)
		}
	}

	w := send(h, http.MethodGet, "/api/projects", "", func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: authCookie, Value: stale})
	})
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("过期 cookie 应 401，实际 %d", w.Code)
	}
}

// next 来自查询串，不校验就是开放重定向：//evil.com 会被浏览器当成协议相对地址。
func TestPasscodeNextSafety(t *testing.T) {
	h, _ := newAuth(t)
	for _, bad := range []string{"//evil.com", "https://evil.com", "javascript:alert(1)"} {
		w := send(h, http.MethodPost, "/login", "code=s3cret&next="+bad, nil)
		if w.Code != http.StatusSeeOther {
			t.Fatalf("next=%q 应该照常登录，实际 %d", bad, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != "/" {
			t.Fatalf("next=%q 应被拦下改成 /，实际 %q", bad, loc)
		}
	}
}

func TestPasscodeRateLimit(t *testing.T) {
	h, _ := newAuth(t)
	for i := 0; i < authMaxFails; i++ {
		if w := send(h, http.MethodPost, "/login", "code=wrong", nil); w.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次失败应 401，实际 %d", i+1, w.Code)
		}
	}
	w := send(h, http.MethodPost, "/login", "code=s3cret", nil)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("超限后应 429（连正确口令也先拒），实际 %d", w.Code)
	}
}

// 不同来源各自计数：CF-Connecting-IP 决定限速归属，不能一个人输错把别人锁了。
func TestPasscodeRateLimitPerSource(t *testing.T) {
	h, _ := newAuth(t)
	for i := 0; i < authMaxFails; i++ {
		send(h, http.MethodPost, "/login", "code=wrong", func(r *http.Request) {
			r.Header.Set("CF-Connecting-IP", "1.1.1.1")
		})
	}
	w := send(h, http.MethodPost, "/login", "code=s3cret", func(r *http.Request) {
		r.Header.Set("CF-Connecting-IP", "2.2.2.2")
	})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("另一个来源不该被牵连，实际 %d", w.Code)
	}
}

func TestPasscodeLogout(t *testing.T) {
	h, p := newAuth(t)
	w := send(h, http.MethodGet, "/logout", "", func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: authCookie, Value: p.issue(time.Now())})
	})
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != loginPath {
		t.Fatalf("登出应回登录页，实际 %d %q", w.Code, w.Header().Get("Location"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) == 0 || cookies[0].MaxAge >= 0 {
		t.Fatalf("登出应清掉 cookie，实际 %+v", cookies)
	}
}
