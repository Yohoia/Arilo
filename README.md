<p align="center">
  <img src="assets/readme/hero.svg" alt="Arilo — 为 macOS 打造的剪贴板管理器" width="100%">
</p>

**Arilo** 是一个 macOS 剪贴板管理器：它记录剪贴板内容，在屏幕底部排成一条卡片，随时搜索、预览、粘贴回来。应用使用 Go 和 [MyGo](https://github.com/egoist/mygo) 原生 UI 编写，不用 cgo；资源处理脚本使用 Python。

当前版本为 **0.1.0**，处于本地开发与验收阶段。已完成的验证与待验收项见 [开发进度记录](DEVELOPMENT_STATUS.md)。

<p align="center">
  <img src="assets/readme/panel.png" alt="底部面板：文本、颜色、链接等卡片横向排列，首张卡片处于选中态" width="100%">
</p>

## 功能

- **剪贴板历史**：识别文本、链接、图片、文件、颜色；按内容去重；忽略密码类、临时类内容和指定的 App；在后台识别图片里的文字（Vision OCR）和抓取链接预览。
- **底部面板**（⇧⌘V）：横向排列的卡片、搜索、Pinboard、右键菜单，可以拖动卡片，⌘1…9 快速粘贴。
- **多选与批量操作**：⌘点选、⇧范围选择、⌘A 全选；批量复制、粘贴、删除或固定到 Pinboard。纯文本选择按行合并，图片和混合类型拖出时逐项保留格式；目标 App 决定接收哪些格式。
- **预览**（空格）、**编辑**（⌘E）、**新建文本项**（⌘N）。
- **Arilo Stack**（⇧⌘C）：打开后复制的内容依次排队，每按一次 ⌘V 粘贴下一项。
- **设置**（⌘,）：通用、隐私、键盘快捷键三页；侧栏显示 Arilo 标志、名称和应用版本，首次启动有引导流程。
- **品牌与反馈**：应用及菜单栏采用 Arilo 单色标志；复制时有翻转动画，暂停时显示淡化图标。复制、粘贴提示音可在“设置 → 通用 → 音效”中开关。

不包含订阅付费、iCloud 同步、写作工具、App Intents 和分享菜单。

## 使用

Arilo 常驻菜单栏。打开应用后，可从菜单栏进入设置，或使用以下默认快捷键：

| 操作 | 默认快捷键 |
| --- | --- |
| 打开剪贴板面板 | ⇧⌘V |
| 打开 Arilo Stack | ⇧⌘C |
| 打开设置 | ⌘, |
| 预览选中项 | 空格 |
| 编辑选中项 | ⌘E |
| 新建文本项 | ⌘N |

面板和 Stack 的全局快捷键可在设置中修改。直接粘贴到其他应用需要 macOS 辅助功能权限；未授权时可先复制到剪贴板，再手动粘贴。前台应用识别、自动粘贴与 Stack 连续粘贴仍有待完成的实机验收，具体情况见开发进度记录。

## 开发

需要 Go 1.27.3 以上和 macOS 13 以上。

```sh
go tool mygo dev -sign "Arilo Local Signing"   # 开发版，改代码自动重建
CGO_ENABLED=0 go test -p 1 ./...               # 测试，不开窗口；各包串行使用系统剪贴板
go vet ./... && go tool mygo vet internal/app  # 检查
go tool mygo build                             # 正式版 → build/darwin-arm64/
```

开发版名为 "Arilo Dev"，数据放在 `~/Library/Application Support/Arilo Dev`，和正式版分开。开发版和正式版都会注册 ⇧⌘V，同一时间只开一个。

应用运行后，再次执行同一应用包中的可执行文件可以带这些参数：`--settings` 打开设置，`--onboarding` 打开引导，`--stack` 切换 Stack。例如，本机 Apple Silicon 正式构建完成后：

```sh
open build/darwin-arm64/Arilo.app
build/darwin-arm64/Arilo.app/Contents/MacOS/Arilo --settings
```

这些参数由已运行实例接收；首次启动仍走正常启动流程。当前配置会生成 `Arilo.app` 和 DMG，并使用本机签名证书签名。

## 图标与音效

图标来源为独立的 [Arilo Figma 设计稿](https://www.figma.com/design/xoRBvM96znZ65pTZkytCbz/Arilo)，尺寸、单色配色和组件组织参考 SayRel。项目保存了可编辑 SVG、浅深色 PNG、菜单栏模板及 macOS ICNS：

| 资源 | 尺寸（px） | 位置 |
| --- | --- | --- |
| 页面图标，4 种单色 | 14、16、18、20、48 | `resources/branding/interface/` |
| 黑白菜单栏模板 | 16、32 | `resources/branding/menu-bar/` |
| 浅深色 Dock 图标 | 16、24、32、48、64、128、256、512、1024 | `resources/branding/dock/` |
| 浅深色应用内图标 | 44、72、128、176、256 | `resources/branding/app/` |
| 矢量源文件 | SVG | `resources/branding/source/` |

当前应用默认使用浅色 Dock 图标；深色资源已保留，尚未接入应用图标随系统外观切换。菜单栏使用 macOS 模板机制适配浅深色。设置、“关于”、引导、卡片和提示中的应用标志共用内嵌图标。

当前音效使用用户提供的本地 Paste 应用中的 `Copy.aiff` 和 `Paste.aiff`，分别约 207ms 和 80ms。原文件保存在 `assets/sound-originals/`，无损转换后的 WAV 内嵌在 `internal/app/assets/sound/`；播放保留 60% 的音量倍率。来源、哈希和转换说明见 [原始音效说明](assets/sound-originals/README.md) 与 [运行时音效说明](internal/app/assets/sound/README.md)。

资源更新命令：

```sh
# 图标派生尺寸、动画帧、运行时副本和 ICNS（需要 macOS iconutil）
python3 -m pip install resvg-py Pillow
python3 scripts/generate-branding.py

# 从仓库保留的 AIFF 无损转换 WAV，并校验样本；仅需 Python 标准库
python3 scripts/import-sounds.py
```

图标更新前应先替换 SVG 和两张直接从 Figma 导出的 1024px PNG；生成脚本会保留这两张 PNG。完整规则见 [图标资源说明](resources/branding/README.md)。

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
resources/icon.png     1024px 默认 App 图标
resources/icon.icns    macOS 多尺寸打包图标，mygo.json 显式引用
resources/branding/   Figma 矢量与各尺寸图标资源
assets/sound-originals/  原版 AIFF 音效与来源记录
scripts/               图标生成与音效转换脚本
internal/
  app/                 App 本身：核心逻辑和所有窗口
    app.go             启动、全局快捷键、设置生效
    core.go            记录复制、粘贴、OCR 和链接预览队列
    panel.go           底部面板：状态、键盘、粘贴
    toolbar.go         工具栏：搜索、标签、⋯ 菜单
    cards.go           卡片和右键菜单
    select.go          面板多选与焦点维护
    drag.go            拖动卡片
    tips.go            空历史里的提示卡
    preview.go         预览气泡
    editor.go          编辑窗口、新建文本项
    stack.go           Arilo Stack
    stack_queue.go     Stack 入队顺序、副本标识与延迟回调
    osd.go             操作提示浮层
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

Stack 首次在鼠标所在屏幕的右上角打开，拖动后会记住位置。当前验收结果和后续工作见 [开发进度记录](DEVELOPMENT_STATUS.md)。
