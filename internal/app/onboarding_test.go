package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOnboardingSteps(t *testing.T) {
	p := testPanel(t)
	o := &onboarding{a: p.a, keep: 2}
	tt := ui.NewTester(o.view, 544, 680)
	out := os.Getenv("ARILO_RENDER_DIR")
	want := map[int]string{onbIntro: "一种更好的复制和粘贴方法", onbSetup: "快速启动", onbAccess: "粘贴到任何应用"}
	for step := onbIntro; step <= onbAccess; step++ {
		for _, dark := range []bool{false, true} {
			o.step = step
			tt.SetDark(dark)
			tt.Frame()
			if !tt.HasText(want[step]) {
				t.Errorf("step %d lacks %q: %q", step, want[step], tt.Texts())
			}
			if out != "" {
				name := filepath.Join(out, "onboarding-"+string(rune('0'+step)))
				if dark {
					name += "-dark"
				}
				f, _ := os.Create(name + ".png")
				png.Encode(f, tt.Image())
				f.Close()
			}
		}
	}
	// The intro's button goes to the setup.
	o.step = onbIntro
	tt.SetDark(false)
	tt.Frame()
	if err := tt.Click("开始使用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if o.step != onbSetup {
		t.Errorf("after 开始使用 the step is %d", o.step)
	}
	if !tt.HasText("1 个月") {
		t.Errorf("setup does not show the retention: %q", tt.Texts())
	}
}
