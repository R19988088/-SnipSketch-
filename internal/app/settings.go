package app

// 用户设置持久化：记忆上次用过的笔宽、笔刷不透明度、液化与网点参数。
// 路径 %APPDATA%\SketchShot\settings.json，与截图输出目录分开，清理图片不会丢手感。

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// 用指针区分"字段缺失"和"记录值为 0"，否则 0 会被当成有效值覆盖默认（比如网点角度 0° 与默认 45°）。
type userSettings struct {
	Width         float64  `json:"width"`
	Opacity       float64  `json:"opacity"`
	ToneScale     float64  `json:"toneScale"`
	LiqHardness   *float64 `json:"liqHardness,omitempty"`
	LiqStrength   *float64 `json:"liqStrength,omitempty"`
	ToneDensity   *float64 `json:"toneDensity,omitempty"`
	ToneAngle     *float64 `json:"toneAngle,omitempty"`
	WindowOpacity float64  `json:"windowOpacity"`
}

const (
	defaultBrushWidth   = 4.0
	defaultBrushOpacity = 1.0
)

func settingsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "SketchShot")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "settings.json")
}

func loadSettings() userSettings {
	var s userSettings
	body, err := os.ReadFile(settingsFile())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(body, &s)
	return s
}

// defaultWidth 给新建的 App 选初始笔宽：有记忆用记忆，没有用 4px。
func defaultWidth() float64 {
	if w := loadSettings().Width; w >= 1 && w <= 200 {
		return w
	}
	return defaultBrushWidth
}

// defaultOpacity 恢复上次的笔刷不透明度。
func defaultOpacity() float64 {
	if o := loadSettings().Opacity; o >= 0.05 && o <= 1 {
		return o
	}
	return defaultBrushOpacity
}

// saveWidth 记住当前笔宽。只在一次拖动结束或点击滑块时调用，不在移动过程中写盘。
func (a *App) saveWidth() { a.saveSettings() }

// saveOpacity 记住当前不透明度。
func (a *App) saveOpacity() { a.saveSettings() }

// defaultToneScale 恢复网点大小。
func defaultToneScale() float64 {
	if v := loadSettings().ToneScale; v >= 0.1 && v <= 8 {
		return v
	}
	return 1
}

// defaultLiqHardness 恢复液化硬度。
func defaultLiqHardness() float64 {
	if v := loadSettings().LiqHardness; v != nil && *v >= 0 && *v <= 1 {
		return *v
	}
	return 0.35
}

// defaultLiqStrength 恢复液化强度，rust 侧 DEFAULT_STRENGTH = 1.0。
func defaultLiqStrength() float64 {
	if v := loadSettings().LiqStrength; v != nil && *v > 0 && *v <= 1 {
		return *v
	}
	return 1
}

// defaultToneDensity 恢复网点密度，默认对齐 ToneProfile::new(60, 45, 1, 0)。
func defaultToneDensity() float64 {
	if v := loadSettings().ToneDensity; v != nil && *v >= 0 && *v <= 100 {
		return *v
	}
	return 60
}

// defaultToneAngle 恢复网点角度；0° 合法，所以用指针判断是否记录过。
func defaultToneAngle() float64 {
	if v := loadSettings().ToneAngle; v != nil && *v >= 0 && *v <= 90 {
		return *v
	}
	return 45
}

// defaultWindowOpacity 恢复整窗透明度，只接受 picSSS 的 5 档预设值。
func defaultWindowOpacity() float64 {
	v := loadSettings().WindowOpacity
	for _, p := range presetWindowOpacity {
		if v == p {
			return v
		}
	}
	return 1
}

var presetWindowOpacity = []float64{1, 0.8, 0.6, 0.4, 0.2}

func (a *App) saveSettings() {
	hard, strength := a.LiqHardness, a.LiqStrength
	density, angle := a.ToneDensity, a.ToneAngle
	body, err := json.Marshal(userSettings{
		Width:         a.Width,
		Opacity:       a.Opacity,
		ToneScale:     a.ToneScale,
		LiqHardness:   &hard,
		LiqStrength:   &strength,
		ToneDensity:   &density,
		ToneAngle:     &angle,
		WindowOpacity: a.WindowOpacity,
	})
	if err != nil {
		return
	}
	_ = os.WriteFile(settingsFile(), body, 0o644)
}
