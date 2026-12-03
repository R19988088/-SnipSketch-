package app

// 用户设置持久化：记忆上次用过的笔宽与笔刷不透明度。
// 路径 %APPDATA%\SketchShot\settings.json，与截图输出目录分开，清理图片不会丢手感。

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type userSettings struct {
	Width       float64 `json:"width"`
	Opacity     float64 `json:"opacity"`
	ToneScale   float64 `json:"toneScale"`
	LiqHardness float64 `json:"liqHardness"`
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
	if v := loadSettings().LiqHardness; v >= 0 && v <= 1 {
		return v
	}
	return 0.35
}

func (a *App) saveSettings() {
	body, err := json.Marshal(userSettings{
		Width:       a.Width,
		Opacity:     a.Opacity,
		ToneScale:   a.ToneScale,
		LiqHardness: a.LiqHardness,
	})
	if err != nil {
		return
	}
	_ = os.WriteFile(settingsFile(), body, 0o644)
}
