# src-tauri · AIVideoJ 外壳

壳里**没有业务逻辑**。后端是 Go，两种跑法：

| 场景 | 谁起 Go | 前端怎么连 |
|---|---|---|
| 桌面 / 开发 | `pnpm dev:server`（独立进程，:8080） | Vite 代理 `/api`，同源 |
| Android APK | 壳在 `setup()` 里 dlopen `libaivideoj.so` | 前端基址写 `http://127.0.0.1:18080`（`src/main.ts` 按 `__TAURI_INTERNALS__` 自动切） |

```
APK（单进程，约 18MB）
├── WebView            Vue dist（编译期嵌进 Rust 库，走 Tauri 资源协议）
├── libaivideoj.so     Go 后端 11.7MB，进程内监听 127.0.0.1:18080
└── libaivideoj_shell_lib.so  Rust/Tauri 壳 4.0MB：只 dlopen + 开窗
```

## 关键取舍

**没用 Tauri 的 sidecar（`bundle.externalBin`）。** 那套机制移动端不支持
（tauri-apps/tauri#9774），而且 Android 从 targetSdk 29 起不允许 app 从可写目录
exec 自己带的二进制。唯一稳的形态是把后端编成 `.so` 当库加载，在宿主进程里跑。
顺带的好处：进程死了服务跟着死，不会留孤儿进程。

前端因此不同源（`tauri.localhost` vs `127.0.0.1:18080`），所以 `src/lib/api.ts`
加了 `setApiBase()`，`src/main.ts` 检测到 `__TAURI_INTERNALS__` 才启用；浏览器里
行为完全不变。

## 一条命令出包

```sh
bash scripts/build-android-apk.sh arm64
# → build/apk/aivideoj-0.1.0-arm64.apk （已签名的 release 包）
```

脚本做四件事：Go → jniLibs、Tauri release（unsigned）、zipalign、apksigner。

签名密钥在用户级文件里，**不进仓库**：

```
~/.android/aivideoj-release.keystore
~/.android/keystore.properties      # storeFile / storePassword / keyAlias / keyPassword
```

换密钥就覆盖这两个文件，或用 `AIVIDEOJ_KEYSTORE` / `AIVIDEOJ_KEYSTORE_PROPS` 指别处。
缺密钥脚本直接报错退出，不会产一个装不上的包。

## 工具链（WSL 实测，全程不需要 sudo）

```sh
# Rust（TUNA 镜像，比官方源快一个量级）
export RUSTUP_DIST_SERVER=https://mirrors.tuna.tsinghua.edu.cn/rustup
curl -sSf $RUSTUP_DIST_SERVER/rustup/dist/x86_64-unknown-linux-gnu/rustup-init -o /tmp/rustup-init
chmod +x /tmp/rustup-init && /tmp/rustup-init -y --profile minimal --no-modify-path
rustup target add aarch64-linux-android x86_64-linux-android

# Android SDK（dl.google.com 国内直连就很快）
curl -LO https://dl.google.com/android/repository/commandlinetools-linux-13114758_latest.zip
python3 -c 'import zipfile;zipfile.ZipFile("commandlinetools-linux-13114758_latest.zip").extractall("/tmp/ct")'
mkdir -p ~/Android/Sdk/cmdline-tools && mv /tmp/ct/cmdline-tools ~/Android/Sdk/cmdline-tools/latest
chmod +x ~/Android/Sdk/cmdline-tools/latest/bin/*     # zip 解压丢执行位，必做
yes | sdkmanager --licenses
sdkmanager --install "platform-tools" "platforms;android-36" "build-tools;36.0.0" "ndk;27.2.12479018"
```

环境变量写在 `~/.rust_env.sh` / `~/.android_env.sh`，并在 **`~/.bashrc` 和
`~/.profile` 两处都 source**。只挂 bashrc 不够：`bash -lc` 是非交互登录 shell，
bashrc 开头的 `case $- in *i*)` 会直接 return，脚本里 `cargo` / `sdkmanager` 全都找不到。

## 出包流程里踩过的坑（都已处理）

- **模板默认 `compileSdk = 37`，但 SDK 仓库最高只到 36**（`platforms;android-37`
  不存在）。`gen/android/app/build.gradle.kts` 里已改成 36。SDK 37 发布后可以调回去。
- **`@file:Suppress("DEPRECATION")` 别删。** tauri 模板为了兼容设了
  `android.newDsl=false`，AGP 9 把旧 DSL 的 `android {}` 标成 deprecated，
  Gradle 9 的 Kotlin 脚本编译会把它当**错误**。只要改动这个文件就会命中。
- **Gradle 发行版换腾讯镜像。** 官方 `services.gradle.org` 会 302 到 GitHub，
  实测 32KB/s；`mirrors.cloud.tencent.com/gradle/` 同版本几秒钟下完。
  已写在 `gen/android/gradle/wrapper/gradle-wrapper.properties`。
- **签名不能在 `build.gradle.kts` 里配。** AGP 9 的 `signingConfig` 一旦被读取就
  拒绝修改（`too late to set storeFilePath`），`afterEvaluate` 也救不回来；
  在 `android {}` 里 `create("release")` 又会撞上 AGP 自动建的同名配置。
  所以 release 一律 unsigned，交给 `apksigner`。
- **jniLibs 目录名是 Android ABI 名**（`arm64-v8a`），不是 GOARCH（`arm64`）。
  写错 Gradle 会静默跳过，APK 里根本没有这个 `.so`。
- **`assets/` 里只有 `tauri.conf.json` 是正常的。** 前端在编译期被嵌进
  `libaivideoj_shell_lib.so`，不是以文件形式放在 assets。
- **`--debug` 的 APK 有 260MB+**，因为 Rust 调试符号没剥。要发就用 release。

## 网络配置

`gen/android/app/src/main/res/xml/network_security_config.xml` 只给回环开明文：

```xml
<domain-config cleartextTrafficPermitted="true">
    <domain includeSubdomains="false">127.0.0.1</domain>
    <domain includeSubdomains="false">localhost</domain>
</domain-config>
```

Manifest 里 `usesCleartextTraffic` 的 debug 是 true、release 是 false，靠这份
config 兜住 `127.0.0.1:18080`。**别图省事把 release 也设 true。**

ComfyUI 打的是内网 IP（比如 `192.168.1.x:8188`），如果那台是 http，要把该域也加进
`network_security_config.xml`，否则 release 包里连不上。

## 移动端没有剪辑

APK 里**不塞 ffmpeg**：剪辑 / 抽帧 / 拆音频在移动端不开放。入口保留——资源菜单里
「编辑视频」置灰并标「暂不开放」，点开是说明页；深链 `#/m/…/edit` 落到同一页，
不会把后端那句「找不到 ffmpeg」甩给用户。开关是 `src/mobile/editing.ts` 的
`MOBILE_EDITING_ENABLED`，改 `true` 即恢复入口，届时仍会叠加
`GET /api/capabilities` 的探测结果。

以后要真内置：编静态 arm64 二进制改名 `libffmpeg.so` / `libffprobe.so` 丢进同一个
jniLibs 目录，`server/media.go` 会从 `/proc/self/maps` 认出自己被加载的目录，同级的
这两个文件就当外部工具用，不需要任何 JNI 接线；同时要加
`android:extractNativeLibs="true"`。

## 已知坑（未处理或需真机确认）

- **`<input type="file">`**：资源上传、文本入库都靠它。Android WebView 走
  `onShowFileChooser`，wry 各版本实现有差异，**必须在真机上点一遍**。
- **`<video>` 播放**：mp4/H.264 基本没问题；HEVC 看系统解码器。自动播放被拦，
  需要用户手势。
- **WSL 里连真机**：WSL 没有 USB，把 adb 桥到 Windows 侧——
  `export ADB_SERVER_SOCKET=tcp:$(ip route | grep default | awk '{print $3}'):5037`，
  Windows 先 `adb devices` 把 server 拉起来。
- **dlopen 的两条路都已写进 `src/lib.rs`**：先按 soname 交给 linker（覆盖
  `extractNativeLibs=false` 的 APK 内映射），失败再从 `/proc/self/maps` 推绝对路径
  （覆盖解压安装）。装载失败不再中断启动，错误写 `app_data_dir/backend-error.log`。

## 当前状态

- Go 嵌入式链路**已实测**：linux/amd64 下 dlopen → `AIVideojStart` → `/api/health`
  200 → 写 SQLite → `AIVideojStop`。
- 能力探测**已实测**：有 ffmpeg `{"editing":true}`，指定不存在的路径时
  `{"editing":false,"editingReason":"…"}`。
- Android 交叉编译**已实测**：`libaivideoj.so` 为 ELF aarch64、for Android 24、
  LOAD 对齐 `0x4000`（16KB 页）。
- **APK 已产出并签名**：`build/apk/aivideoj-0.1.0-arm64.apk`，18MB，
  v2 + v3 签名验证通过，targetSdk 36。
- **未验证**：真机上的启动、dlopen、上传、播放。手上没有连接设备，
  `adb devices` 为空。第一次装上去要盯 `adb logcat` 和
  `/data/data/app.aivideoj.workbench/files/backend-error.log`。
