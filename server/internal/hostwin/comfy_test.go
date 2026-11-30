package hostwin

import "testing"

func TestParseListening(t *testing.T) {
	// 真实 netstat -ano 的片段（Windows 10/11，含 IPv6 行与相邻端口）
	out := `
Active Connections

  Proto  Local Address          Foreign Address        State           PID
  TCP    0.0.0.0:135            0.0.0.0:0              LISTENING       1120
  TCP    0.0.0.0:8188           0.0.0.0:0              LISTENING       20432
  TCP    0.0.0.0:18188          0.0.0.0:0              LISTENING       9999
  TCP    127.0.0.1:8188         127.0.0.1:52000        ESTABLISHED     20432
  TCP    [::]:8189              [::]:0                 LISTENING       777
`
	if got := parseListening(out, 8188); got != 20432 {
		t.Fatalf("8188 → %d, want 20432（不能被 18188 抢走，也不能取 ESTABLISHED 行）", got)
	}
	if got := parseListening(out, 18188); got != 9999 {
		t.Fatalf("18188 → %d, want 9999", got)
	}
	if got := parseListening(out, 8190); got != 0 {
		t.Fatalf("8190 → %d, want 0", got)
	}
}

func TestBuildArgs(t *testing.T) {
	// 便携版解释器要带 -s，系统 python 不能带
	embedded := buildArgs("/mnt/d/ComfyUI/python_embeded/python.exe", "main.py", "--listen 0.0.0.0 --port 8188")
	want := []string{"-s", "main.py", "--listen", "0.0.0.0", "--port", "8188"}
	if len(embedded) != len(want) {
		t.Fatalf("embedded args = %v, want %v", embedded, want)
	}
	for i := range want {
		if embedded[i] != want[i] {
			t.Fatalf("embedded args = %v, want %v", embedded, want)
		}
	}

	system := buildArgs("/mnt/c/Python312/python.exe", "main.py", "")
	if len(system) != 1 || system[0] != "main.py" {
		t.Fatalf("system args = %v, want [main.py]", system)
	}
}

func TestWinPathToWSL(t *testing.T) {
	// C:\Windows 在本机一定存在，用它验证盘符翻译；不依赖 ComfyUI 装在哪。
	got, err := WinPathToWSL(`C:\Windows`)
	if err != nil {
		t.Skipf("这台机器没有挂载 C 盘：%v", err)
	}
	if got != "/mnt/c/Windows" {
		t.Fatalf("WinPathToWSL(C:\\Windows) = %q", got)
	}
	if p, err := WinPathToWSL("/mnt/c/Windows"); err != nil || p != "/mnt/c/Windows" {
		t.Fatalf("已经是 WSL 路径时应原样返回，got %q, %v", p, err)
	}
	if _, err := WinPathToWSL(`ComfyUI\main.py`); err == nil {
		t.Fatal("没有盘符的相对路径应该报错")
	}
}
