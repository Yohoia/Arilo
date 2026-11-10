// Package l10n holds Arilo's interface strings, in Simplified Chinese. Most
// live in zh-Hans.json; the rest, which need plural rules or which Arilo
// adds, are written here.
package l10n

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

//go:embed zh-Hans.json
var catalog []byte

var strs = func() map[string]string {
	m := map[string]string{}
	if err := json.Unmarshal(catalog, &m); err != nil {
		panic("l10n: " + err.Error())
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}()

// extra are the strings the catalog lacks.
var extra = map[string]string{
	"general.pin-to":                          "固定到",
	"general.delete-pinboard":                 "删除 Pinboard",
	"general.pinboard-color":                  "颜色",
	"general.share":                           "分享",
	"general.paste-stack":                     "Arilo Stack",
	"general.paste-stack.empty":               "空",
	"general.action.copy-as-plain-text":       "复制为纯文本",
	"general.action.duplicate":                "创建副本",
	"general.action.select-all":               "全选",
	"general.action.deselect-all":             "取消全选",
	"general.action.manage-pinboards":         "管理 Pinboards…",
	"general.selected-format":                 "已选 %@ 项",
	"general.copied":                          "已复制",
	"general.paste-paused":                    "Arilo 已暂停",
	"general.paste-resumed":                   "Arilo 已恢复",
	"general.do-not-ask-again":                "不再询问",
	"general.unlimited":                       "无限",
	"alert.delete-selected-items.title":       "删除所选的 %@ 项？",
	"alert.delete-selected-items.text":        "已固定的项目也会一并删除。此操作无法撤销。",
	"paste-prompt.title":                      "直接粘贴到“%@”？",
	"paste-prompt.text":                       "Arilo 需要辅助功能权限，才能把项目直接粘贴到你正在使用的 App。",
	"paste-prompt.enable":                     "启用辅助功能",
	"paste-prompt.copy":                       "暂不，复制到剪贴板",
	"shortcut-recorder.error.used-in-menu":    "“%@”已使用这个快捷键。",
	"settings.general.history.unlimited-tip":  "永久保留会占用更多磁盘空间。",
	"general.action.open-with-menu":           "打开方式",
	"general.action.open-default":             "%s（默认）",
	"general.stack.direction":                 "粘贴顺序",
	"general.stack.fifo":                      "先复制的先粘贴",
	"general.stack.lifo":                      "后复制的先粘贴",
	"general.stack.needs-access":              "允许辅助功能后，每次 ⌘V 粘贴下一项",
	"general.ocr.copy":                        "复制图片中的文字",
	"general.ocr.recognizing":                 "正在识别文字…",
	"general.ocr.none":                        "图片中没有文字",
	"general.recognized-text":                 "识别的文字",
	"general.files":                           "文件",
	"general.rename-pinboard":                 "重命名 Pinboard",
	"general.new-pinboard":                    "新建 Pinboard",
	"general.search.placeholder":              "搜索",
	"general.quick-paste.hint":                "按住 ⌘ 并按数字键快速粘贴",
	"general.about.version":                   "版本 %s",
	"settings.general.history.day":            "天",
	"settings.general.history.week":           "周",
	"settings.general.history.month":          "个月",
	"settings.general.history.year":           "年",
	"settings.ignore-apps.add":                "添加应用程序…",
	"pause.minutes":                           "%d 分钟",
	"pause.hours":                             "%d 小时",
	"pause.until-resumed":                     "直到手动恢复",
	"onboarding.accessibility.title":          "启用辅助功能",
	"onboarding.accessibility.open":           "打开系统设置",
	"onboarding.accessibility.later":          "稍后",
	"shortcut.error.modifier":                 "快捷键须包含 ⌘、⌃ 或 ⌥",
	"settings.ignore-apps.remove":             "移除所选应用程序",
	"settings.accessibility.granted":          "已允许 Arilo 直接粘贴到其他应用。",
	"settings.accessibility.missing":          "需要辅助功能权限才能直接粘贴。",
	"settings.shortcuts.quick-paste.modifier": "按住 %s 并按 1…9",
	"settings.shortcuts.plain-text.modifier":  "粘贴时按住 %s",
	"time.now":                                "现在",
	"time.minutes-ago":                        "%d 分钟前",
	"time.hours-ago":                          "%d 小时前",
	"time.yesterday":                          "昨天",
	"time.days-ago":                           "%d 天前",
}

// T returns the string of a key, or the key itself when there is none, so
// that a missing string shows where it is missing.
func T(key string) string {
	if s, ok := strs[key]; ok {
		return s
	}
	return key
}

// Has reports whether the catalog has a string for key.
func Has(key string) bool {
	_, ok := strs[key]
	return ok
}

// F formats the string of a key, whose %@ placeholders take the args in order.
func F(key string, args ...any) string {
	return fmt.Sprintf(strings.ReplaceAll(T(key), "%@", "%v"), args...)
}

// Chars, Words, Lines and Files are the counts a card's footer shows, in
// Chinese.
func Chars(n int) string { return fmt.Sprintf("%d 个字符", n) }
func Words(n int) string { return fmt.Sprintf("%d 单词", n) }
func Lines(n int) string { return fmt.Sprintf("%d 行", n) }
func Items(n int) string { return fmt.Sprintf("%d 条目", n) }
func Files(n int) string {
	if n == 1 {
		return "文件"
	}
	return fmt.Sprintf("%d 个文件", n)
}

// Ago says how long ago a time was, as a card's header does.
func Ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return T("time.now")
	case d < time.Hour:
		return fmt.Sprintf(T("time.minutes-ago"), int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf(T("time.hours-ago"), int(d/time.Hour))
	}
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.AddDate(0, 0, -1).Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return T("time.yesterday")
	}
	if d < 7*24*time.Hour {
		return fmt.Sprintf(T("time.days-ago"), int(d/(24*time.Hour)))
	}
	if t.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
	}
	return fmt.Sprintf("%d年%d月%d日", t.Year(), t.Month(), t.Day())
}

// Bytes writes a size as Finder does, in decimal units.
func Bytes(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d 字节", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.0f KB", float64(n)/1000)
	case n < 1000*1000*1000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.2f GB", float64(n)/1e9)
}
