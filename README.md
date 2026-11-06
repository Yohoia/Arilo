<p align="center">
  <img src="assets/readme/hero.svg" alt="Arilo — 为 macOS 打造的剪贴板管理器" width="100%">
</p>

**Arilo** 是一个 macOS 剪贴板管理器：它记录你复制的一切，在屏幕底部排成一条卡片，随时搜索、预览、粘贴回来。用 [MyGo](https://github.com/egoist/mygo) 的原生 UI 编写，整个项目只有 Go 代码，不用 cgo。

<p align="center">
  <img src="assets/readme/panel.png" alt="底部面板：文本、颜色、链接等卡片横向排列，首张卡片处于选中态" width="100%">
</p>

## 功能

- **剪贴板历史**：识别文本、链接、图片、文件、颜色；按内容去重；忽略密码类、临时类内容和指定的 App；在后台识别图片里的文字（Vision OCR）和抓取链接预览。
- **底部面板**（⇧⌘V）：横向排列的卡片、搜索、Pinboard、右键菜单，可以拖动卡片，⌘1…9 快速粘贴。
- **预览**（空格）、**编辑**（⌘E）、**新建文本项**（⌘N）。
- **Arilo Stack**（⇧⌘C）：打开后复制的内容依次排队，每按一次 ⌘V 粘贴下一项。
- **设置**（⌘,）：通用、隐私、键盘快捷键三页；首次启动有引导流程。

不包含订阅付费、iCloud 同步、写作工具、App Intents 和分享菜单。

## 开发

需要 Go 1.27.3 以上和 macOS 13 以上。

```sh
go tool mygo dev -sign "Arilo Local Signing"   # 开发版，改代码自动重建
CGO_ENABLED=0 go test ./...                    # 测试，不开窗口
go vet ./... && go tool mygo vet internal/app  # 检查
go tool mygo build                             # 正式版 → build/darwin-arm64/
```

开发版名为 "Arilo Dev"，数据放在 `~/Library/Application Support/Arilo Dev`，和正式版分开。开发版和正式版都会注册 ⇧⌘V，同一时间只开一个。

开发版运行时，再启动一次它可以带这些参数：`--settings` 打开设置，`--onboarding` 打开引导，`--stack` 打开 Stack。

## 签名

App 用本机自签名证书 "Arilo Local Signing" 签名，签名不变，辅助功能授权就不会每次重建后失效。

- 证书在登录钥匙串里，只能在这台 Mac 上用。查看：`security find-identity -p codesigning`。
- 自签名证书没有 Team ID，而正式版开启了强化运行时，会拒绝加载内置的 SQLite 库。`entitlements.plist` 里的 `disable-library-validation` 就是为了解决这个问题，不能删。
- 正式版（`com.arilo.app`）和开发版（`com.arilo.app.dev`）在 macOS 看来是两个 App，辅助功能要分别授权。

## 目录

```
main.go                入口，只调用 app.Main
mygo.json              App 的名称、标识、签名、Info.plist
entitlements.plist     正式版的权限（见上文"签名"）
resources/icon.png     App 图标
internal/
  app/                 App 本身：核心逻辑和所有窗口
    app.go             启动、全局快捷键、设置生效
    core.go            记录复制、粘贴、OCR 和链接预览队列
    panel.go           底部面板：状态、键盘、粘贴
    toolbar.go         工具栏：搜索、标签、⋯ 菜单
    cards.go           卡片和右键菜单
    drag.go            拖动卡片
    tips.go            空历史里的提示卡
    preview.go         预览气泡
    editor.go          编辑窗口、新建文本项
    stack.go           Arilo Stack
    settings_win.go    设置窗口
    onboarding.go      首次启动引导
    about.go           关于窗口
    tray.go            菜单栏图标和菜单
    shortcut.go        快捷键的解析、显示、录制
    items.go           条目的标题、文字、图片等通用处理
    widgets.go         配色和通用按钮
    assets.go          内嵌的图片、音效、图标
    assets/            图片和音效素材
  capture/             复制内容的分类、监听、来源 App 颜色、链接抓取
  store/               SQLite 存储：条目、Pinboard、来源 App
  settings/            用户设置（JSON）
  l10n/                简体中文文案
  macos/               MyGo 没有封装的 macOS 接口（purego）：剪贴板、
                       前台 App、模拟 ⌘V、辅助功能、OCR、窗口层级
```

## 已知问题

- Stack 窗口第一次出现在屏幕中央，拖动后会记住位置。
