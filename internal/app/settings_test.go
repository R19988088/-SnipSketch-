package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"sketchshot/internal/core"
	"sketchshot/internal/ui"
)

// 笔头设置：缺省是圆形；读到 1 才用三角，超出范围也回到圆形。
func TestDefaultBrushTip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	t.Setenv("SKETCHSHOT_SETTINGS", p)
	if got := defaultBrushTip(); got != 0 {
		t.Fatalf("没有配置时笔头应为圆形: %d", got)
	}
	if err := os.WriteFile(p, []byte(`{"brushTip":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := defaultBrushTip(); got != 1 {
		t.Fatalf("brushTip=1 应读成三角: %d", got)
	}
	if err := os.WriteFile(p, []byte(`{"brushTip":7}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := defaultBrushTip(); got != 0 {
		t.Fatalf("越界的 brushTip 应回到圆形: %d", got)
	}
}

// 顶部工具条的笔头小格点一下要立即切到对应形状并写回设置。
func TestToolbarBrushTipSwitchPersists(t *testing.T) {
	a := newTestApp(t)
	a.Tool = core.ToolPen
	a.BrushTip = 0
	a.clickToolbar(ui.Hit{Kind: ui.HitBrushTip, Row: 1}, core.Pt{})
	if a.BrushTip != 1 {
		t.Fatalf("点三角没切过去: %d", a.BrushTip)
	}
	if v := loadSettings().BrushTip; v == nil || *v != 1 {
		t.Fatalf("笔头切换没写回设置: %v", v)
	}
	a.clickToolbar(ui.Hit{Kind: ui.HitBrushTip, Row: 0}, core.Pt{})
	if a.BrushTip != 0 {
		t.Fatalf("点圆形没切回来: %d", a.BrushTip)
	}
}

// app 写设置时只合并自己认识的键，设置页写的 brushTip 不能被抹掉。
func TestSaveSettingsKeepsBrushTip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	t.Setenv("SKETCHSHOT_SETTINGS", p)
	if err := os.WriteFile(p, []byte(`{"brushTip":1,"width":4}`), 0o644); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(userSettings{Width: 12})
	if err != nil {
		t.Fatal(err)
	}
	writeSettingsJSON(body)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		BrushTip *float64 `json:"brushTip"`
		Width    float64  `json:"width"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.BrushTip == nil || *got.BrushTip != 1 {
		t.Fatalf("brushTip 被 app 写设置抹掉了: %s", raw)
	}
	if got.Width != 12 {
		t.Fatalf("width 没写进去: %s", raw)
	}
}
