// Package settings holds the user's preferences, saved as JSON in the
// app's data directory.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Retention is how long the history keeps copies: the five steps of
// the slider.
type Retention int

const (
	KeepDay Retention = iota
	KeepWeek
	KeepMonth
	KeepYear
	KeepForever
)

// Cutoff is the oldest copy a retention keeps, now; ok is false forever.
func (r Retention) Cutoff(now time.Time) (time.Time, bool) {
	switch r {
	case KeepDay:
		return now.AddDate(0, 0, -1), true
	case KeepWeek:
		return now.AddDate(0, 0, -7), true
	case KeepMonth:
		return now.AddDate(0, -1, 0), true
	case KeepYear:
		return now.AddDate(-1, 0, 0), true
	}
	return time.Time{}, false
}

// PasteTarget is where choosing an item puts it.
type PasteTarget int

const (
	ToActiveApp PasteTarget = iota // paste into the app the user was in
	ToClipboard                    // only copy, to paste by hand
)

// IgnoredApp is an app whose copies the history leaves out.
type IgnoredApp struct {
	BundleID string `json:"bundleId"`
	Name     string `json:"name"`
}

// Shortcuts are the accelerators of global and in-panel commands, in
// MyGo's syntax ("Shift+Cmd+V"). An empty one is turned off.
type Shortcuts struct {
	Activate      string `json:"activate"`
	PasteStack    string `json:"pasteStack"`
	NextPinboard  string `json:"nextPinboard"`
	PrevPinboard  string `json:"prevPinboard"`
	QuickPasteMod string `json:"quickPasteMod"` // "Cmd", "Alt" or "Ctrl" + 1…9
	PlainTextMod  string `json:"plainTextMod"`  // "Shift", "Alt"
}

// DefaultShortcuts are Arilo's defaults.
var DefaultShortcuts = Shortcuts{
	Activate:      "Shift+Cmd+V",
	PasteStack:    "Shift+Cmd+C",
	NextPinboard:  "Cmd+Right",
	PrevPinboard:  "Cmd+Left",
	QuickPasteMod: "Cmd",
	PlainTextMod:  "Shift",
}

// Settings are the user's preferences.
type Settings struct {
	ShowInMenuBar bool `json:"showInMenuBar"`
	SoundEffects  bool `json:"soundEffects"`

	PasteTarget    PasteTarget `json:"pasteTarget"`
	AlwaysPlain    bool        `json:"alwaysPlainText"`
	KeepHistory    Retention   `json:"keepHistory"`
	StackDirection int         `json:"stackDirection"` // 0: first copied first; 1: last first

	ShowDuringScreenSharing bool         `json:"showDuringScreenSharing"`
	LinkPreviews            bool         `json:"linkPreviews"`
	IgnoreConfidential      bool         `json:"ignoreConfidential"`
	IgnoreTransient         bool         `json:"ignoreTransient"`
	IgnoredApps             []IgnoredApp `json:"ignoredApps"`

	Shortcuts Shortcuts `json:"shortcuts"`

	OnboardingDone bool `json:"onboardingDone"`
	// NoPastePrompt stops asking for Accessibility when a paste can only
	// copy (the prompt's "不再询问").
	NoPastePrompt bool `json:"noPastePrompt"`
	// Tips the user closed in the empty history.
	DismissedTips []string `json:"dismissedTips"`
}

// Default is how Arilo starts.
func Default() Settings {
	return Settings{
		ShowInMenuBar:           true,
		SoundEffects:            true,
		PasteTarget:             ToActiveApp,
		KeepHistory:             KeepMonth,
		ShowDuringScreenSharing: true,
		LinkPreviews:            true,
		IgnoreConfidential:      true,
		IgnoreTransient:         true,
		IgnoredApps: []IgnoredApp{
			{BundleID: "com.apple.Passwords", Name: "密码"},
			{BundleID: "com.apple.keychainaccess", Name: "钥匙串访问"},
		},
		Shortcuts: DefaultShortcuts,
	}
}

// IsIgnored reports whether copies from an app are left out.
func (s Settings) IsIgnored(bundleID string) bool {
	for _, a := range s.IgnoredApps {
		if a.BundleID == bundleID {
			return true
		}
	}
	return false
}

// File keeps settings on disk. Its methods are safe from any goroutine.
type File struct {
	path string
	mu   sync.Mutex
	cur  Settings
}

// Load reads the settings at path, or the defaults when there are none.
func Load(path string) *File {
	f := &File{path: path, cur: Default()}
	if b, err := os.ReadFile(path); err == nil {
		s := Default()
		if json.Unmarshal(b, &s) == nil {
			f.cur = s
		}
	}
	return f
}

// Get returns a copy of the current settings.
func (f *File) Get() Settings {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.cur
	s.IgnoredApps = append([]IgnoredApp(nil), f.cur.IgnoredApps...)
	s.DismissedTips = append([]string(nil), f.cur.DismissedTips...)
	return s
}

// Set replaces the settings and saves them.
func (f *File) Set(s Settings) error {
	f.mu.Lock()
	f.cur = s
	f.mu.Unlock()
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	tmp := f.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f.path)
}

// Update changes the settings with fn and saves them.
func (f *File) Update(fn func(*Settings)) error {
	s := f.Get()
	fn(&s)
	return f.Set(s)
}
