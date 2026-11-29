//! AIVideoJ 的 Tauri 外壳。
//!
//! 这里**不写业务逻辑**。后端是 Go，编成 `libaivideoj.so`（见
//! `scripts/build-android-go.sh`），在 Android 上由本壳 dlopen 加载，
//! 在宿主进程内起一个 loopback HTTP 服务；前端只跟那个端口说话。
//!
//! 桌面端更简单：Go 单独跑（`pnpm dev:server`），壳只当浏览器用。

#[cfg(target_os = "android")]
mod backend {
    use std::ffi::{c_char, c_int, CString};
    use std::path::{Path, PathBuf};
    use tauri::Manager;

    type StartFn = unsafe extern "C" fn(*const c_char, *const c_char) -> c_int;

    const LIB_NAME: &str = "libaivideoj.so";

    /// 从 `/proc/self/maps` 里找出本进程原生库所在目录。
    ///
    /// 两种打包形态都要照顾：
    /// - `extractNativeLibs=true` → 库被解到 `/data/app/.../lib/arm64/`
    /// - `extractNativeLibs=false`（AGP 默认）→ 直接从 APK 映射，路径里带 `base.apk!`
    ///
    /// 后一种情况下磁盘上根本没有目录，只能靠 soname 让 linker 自己解析，
    /// 所以这里返回 None，调用方跳过绝对路径这一路。
    fn native_lib_dir() -> Option<PathBuf> {
        let maps = std::fs::read_to_string("/proc/self/maps").ok()?;
        for line in maps.lines() {
            let Some(path) = line.split_whitespace().last() else {
                continue;
            };
            if !path.ends_with(".so") || path.contains(".apk!") {
                continue;
            }
            let p = Path::new(path);
            if !p.is_file() {
                continue;
            }
            if let Some(dir) = p.parent() {
                return Some(dir.to_path_buf());
            }
        }
        None
    }

    /// 打开 Go 后端库。
    ///
    /// 先按 soname 交给 linker（app 的 namespace 里已经包含自己 APK 的 lib 目录，
    /// 这是最通用的方式）；失败再试从 maps 推出的绝对路径，覆盖解压安装的情况。
    unsafe fn open_backend() -> Result<libloading::Library, String> {
        let mut tried: Vec<String> = Vec::new();

        match libloading::Library::new(LIB_NAME) {
            Ok(lib) => return Ok(lib),
            Err(e) => tried.push(format!("soname `{LIB_NAME}`: {e}")),
        }

        if let Some(dir) = native_lib_dir() {
            let full = dir.join(LIB_NAME);
            match libloading::Library::new(&full) {
                Ok(lib) => return Ok(lib),
                Err(e) => tried.push(format!("{}: {e}", full.display())),
            }
        } else {
            tried.push("maps 里没找到原生库目录".into());
        }

        Err(tried.join(" | "))
    }

    /// 嵌入式后端没有终端，出错必须落盘，否则只能靠 adb logcat 猜。
    fn save_error(dir: &Path, msg: &str) {
        let path = dir.join("backend-error.log");
        let line = format!("{msg}\n");
        let _ = std::fs::write(path, line);
        eprintln!("[aivideoj] 后端启动失败: {msg}");
    }

    pub fn start(app: &tauri::AppHandle) {
        let dir = match app.path().app_data_dir() {
            Ok(d) => d,
            Err(e) => {
                eprintln!("[aivideoj] 取 app_data_dir 失败: {e}");
                return;
            }
        };
        if let Err(e) = std::fs::create_dir_all(&dir) {
            eprintln!("[aivideoj] 建数据目录失败: {e}");
            return;
        }

        let c_dir = match CString::new(dir.to_string_lossy().as_bytes()) {
            Ok(c) => c,
            Err(e) => {
                save_error(&dir, &format!("数据目录含 NUL 字节: {e}"));
                return;
            }
        };

        unsafe {
            let lib = match open_backend() {
                Ok(l) => l,
                Err(e) => {
                    save_error(&dir, &format!("加载 {LIB_NAME} 失败：{e}"));
                    return;
                }
            };

            let start: libloading::Symbol<StartFn> = match lib.get(b"AIVideojStart\0") {
                Ok(s) => s,
                Err(e) => {
                    save_error(&dir, &format!("找不到 AIVideojStart 符号: {e}"));
                    std::mem::forget(lib);
                    return;
                }
            };

            // 端口传 null 走 Go 侧的默认 127.0.0.1:18080，和 src/main.ts 的基址必须一致。
            let rc = start(c_dir.as_ptr(), std::ptr::null());
            if rc != 0 {
                save_error(&dir, &format!("AIVideojStart 返回 rc={rc}（0 才是成功）"));
            }

            // 库必须活到进程结束：drop 会 dlclose，之前拿到的符号就悬空了。
            // 这里连失败分支一起 forget，因为 Go 侧可能已经起了 goroutine。
            std::mem::forget(lib);
        }
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .setup(|app| {
            // 必须在窗口加载前端之前把后端拉起来，否则首屏几个请求全打空。
            //
            // 失败不再中断启动：让窗口起来，错误已经写进 app_data_dir/backend-error.log，
            // 闪退的话连日志都拿不到。
            #[cfg(target_os = "android")]
            backend::start(app.handle());

            #[cfg(not(target_os = "android"))]
            let _ = app;

            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("运行 Tauri 应用失败");
}
