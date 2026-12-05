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
	Width           float64  `json:"width"`
	Opacity         float64  `json:"opacity"`
	ToneScale       float64  `json:"toneScale"`
	ToneDiameter    *float64 `json:"toneDiameter,omitempty"`
	LiquifyDiameter *float64 `json:"liquifyDiameter,omitempty"`
	LiquifyMode     *float64 `json:"liquifyMode,omitempty"`
	LiqHardness     *float64 `json:"liqHardness,omitempty"`
	LiqStrength     *float64 `json:"liqStrength,omitempty"`
	ToneDensity     *float64 `json:"toneDensity,omitempty"`
	ToneAngle       *float64 `json:"toneAngle,omitempty"`
	BucketTol       *float64 `json:"bucketTolerance,omitempty"`
	MosaicBlock     *float64 `json:"mosaicBlock,omitempty"`
	TonePattern     *float64 `json:"tonePattern,omitempty"`
}

const (
	defaultBrushWidth   = 4.0
	defaultBrushOpacity = 1.0
)

func settingsFile() string {
	// 测试用 SKETCHSHOT_SETTINGS 指定临时文件，避免把测试拖出来的数值写进用户配置。
	if p := os.Getenv("SKETCHSHOT_SETTINGS"); p != "" {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		return p
	}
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
	if w := loadSettings().Width; w >= 1 && w <= 500 {
		return w
	}
	return defaultBrushWidth
}

// defaultOpacity 固定返回 1。
// picSSS 的画图工具条没有不透明度调节，笔迹就该是实色；
// 旧版本留下的 opacity:0.24 会让黑笔看起来是半透明灰，必须无视它。
func defaultOpacity() float64 {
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

// defaultToneDiameter 恢复网点笔径，picSSS 默认 24px。
func defaultToneDiameter() float64 {
	if v := loadSettings().ToneDiameter; v != nil && *v >= 1 && *v <= 500 {
		return *v
	}
	return 24
}

// defaultLiquifyDiameter 恢复液化笔径，picSSS 默认 120px。
func defaultLiquifyDiameter() float64 {
	if v := loadSettings().LiquifyDiameter; v != nil && *v >= 1 && *v <= 500 {
		return *v
	}
	return 120
}

// defaultLiquifyMode 恢复液化模式：0 推动 / 1 膨胀 / 2 收缩。
func defaultLiquifyMode() int {
	if v := loadSettings().LiquifyMode; v != nil && *v >= 0 && *v <= 2 {
		return int(*v)
	}
	return 0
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

// defaultBucketTolerance 恢复油漆桶容差，默认 0.06（与原硬编码一致）。
func defaultBucketTolerance() float64 {
	if v := loadSettings().BucketTol; v != nil && *v >= 0.01 && *v <= 0.5 {
		return *v
	}
	return 0.06
}

// defaultMosaicBlock 恢复马赛克块边长，默认 8px。
func defaultMosaicBlock() float64 {
	if v := loadSettings().MosaicBlock; v != nil && *v >= 3 && *v <= 64 {
		return *v
	}
	return 8
}

// defaultTonePattern 恢复网屏图样，默认 2（密点，picSSS 六预设里的第二个）。
func defaultTonePattern() int {
	if v := loadSettings().TonePattern; v != nil && *v >= 1 && *v <= 6 {
		return int(*v)
	}
	return 2
}

func (a *App) saveSettings() {
	hard, strength := a.LiqHardness, a.LiqStrength
	density, angle := a.ToneDensity, a.ToneAngle
	bucket, mosaic := a.BucketTolerance, a.MosaicBlock
	pattern := float64(a.TonePattern)
	toneDiameter := a.ToneDiameter
	liquifyDiameter := a.LiquifyDiameter
	liquifyMode := float64(a.LiquifyMode)
	body, err := json.Marshal(userSettings{
		Width:           a.Width,
		Opacity:         a.Opacity,
		ToneScale:       a.ToneScale,
		ToneDiameter:    &toneDiameter,
		LiquifyDiameter: &liquifyDiameter,
		LiquifyMode:     &liquifyMode,
		LiqHardness:     &hard,
		LiqStrength:     &strength,
		ToneDensity:     &density,
		ToneAngle:       &angle,
		BucketTol:       &bucket,
		MosaicBlock:     &mosaic,
		TonePattern:     &pattern,
	})
	if err != nil {
		return
	}
	_ = os.WriteFile(settingsFile(), body, 0o644)
}
