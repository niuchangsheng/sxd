# 神仙道助手 Android 客户端（Kotlin + WebView + `sxdcore.aar`）

基于统一响应式 SPA（`ui/`）与 Go 核心引擎（`pkg/mobile` → `sxdcore.aar`）构建的极薄 Android 客户端（支持 Android 8.0–15 / `arm64-v8a`）。

## 核心特性
- **远程为主、本机为辅**：开箱即用，在「节点与设置」填入 Tailscale 内网的 `dev:8080` / `dev:8081` 与 Bearer Token 即可同屏远程操控与看实时日志，耗电极低。
- **手机本机挂机服务（按需启停）**：通过 `SxdEngineService`（`ForegroundService` · `dataSync`）在进程内加载 `sxdcore.aar`（严格遵守 Android 10+ `W^X` 安全限制），自动释放内嵌 `gamedata.db` 至 `filesDir` 并以只读不可变模式打开。
- **后台保活与网络自愈**：
  - 常驻状态栏通知（自带「停止本机引擎」快捷按钮）；
  - 注册 `ConnectivityManager.NetworkCallback`，Wi-Fi ↔ 4G/5G 切换自动防抖回调 `Mobile.notifyNetworkChanged()`；
  - 设置页内置「后台保活自检清单」：通知权限一键申请、忽略电池优化白名单一键跳转、系统应用详情直达。
- **纯 Go 心动登录**：界面内置官方图形验证码登录与 Cookie 热更新，无需 Python。

## 自动构建
无需本机安装 Android SDK / NDK，直接通过 GitHub Actions 工作流 `.github/workflows/android-build.yml` 云端产出 `sxd-helper-android-arm64.apk`。

## 固定 Release 签名（支持直接覆盖升级）

GitHub Actions 的 `ubuntu-latest` Runner 每次都会重置环境，若未配置固定证书会回退生成随机 Debug 签名，导致第二次安装报签名冲突。
在仓库 **Settings → Secrets and variables → Actions** 中配置以下 4 个 Secrets 即可永久固定签名：

| Secret 名称 | 说明 |
| --- | --- |
| `ANDROID_KEYSTORE_BASE64` | `sxd-release.jks` 经 Base64 单行编码后的文本 |
| `ANDROID_KEYSTORE_PASSWORD` | Keystore 密码 |
| `ANDROID_KEY_ALIAS` | 证书别名（例如 `sxd-release`） |
| `ANDROID_KEY_PASSWORD` | 密钥密码（PKCS12 可与 Keystore 密码相同） |

本地生成证书示例（请妥善备份 `.jks` 文件与密码，切勿提交到 Git）：

```bash
keytool -genkeypair -v -storetype PKCS12 \
  -keystore sxd-release.jks -alias sxd-release \
  -keyalg RSA -keysize 2048 -validity 10950 \
  -dname "CN=SXD Helper, OU=Personal, O=SXD, L=Hangzhou, ST=ZJ, C=CN"

base64 -i sxd-release.jks | tr -d '\n'
```

> 从旧的随机 Debug 签名包首次切换到固定 Release 签名包时，需先卸载旧包一次；之后所有新版本 APK 均可直接覆盖升级并保留本地配置与节点列表。
