package app

// 用户设置持久化：记忆上次用过的笔宽、笔刷不透明度、液化与网点参数。
// 路径 %APPDATA%\SketchShot\settings.json，与截图输出目录分开，清理图片不会丢手感。

import (
	"encoding/json"
	"os"
	"path/filepath"

	"sketchshot/internal/core"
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
	// 混合画笔：笔径与三个混色参数，和普通画笔完全独立。
	MixWidth    *float64 `json:"mixWidth,omitempty"`
	MixBlend    *float64 `json:"mixBlend,omitempty"`
	MixDilution *float64 `json:"mixDilution,omitempty"`
	MixPersist  *float64 `json:"mixPersist,omitempty"`
	// BrushTip 是基础画笔的笔头形状：0 圆形（默认）/ 1 三角。
	BrushTip *float64 `json:"brushTip,omitempty"`
	// BaseOpacity 是方形底色层的透明度（0..1）。
	BaseOpacity *float64 `json:"baseOpacity,omitempty"`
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

// defaultBrushTip 恢复基础画笔的笔头形状：0 圆形（默认）/ 1 三角。
func defaultBrushTip() int {
	if v := loadSettings().BrushTip; v != nil {
		t := int(*v + 0.5)
		if t >= 0 && t <= 1 {
			return t
		}
	}
	return 0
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

// defaultMixWidth 恢复混合画笔笔径，默认 16px。
func defaultMixWidth() float64 {
	if v := loadSettings().MixWidth; v != nil && *v >= 1 && *v <= 500 {
		return *v
	}
	return 16
}

// reloadMixPrefs 重新读取设置页里的混合画笔默认值。
// 设置页改完参数后，下一次切到混合画笔就生效，不用重启截图。
func (a *App) reloadMixPrefs() {
	a.MixWidth = defaultMixWidth()
	p := defaultMixParams()
	a.MixBlend = p.Blend
	a.MixDilution = p.Dilution
	a.MixPersist = p.Persistence
	// 刚和文件同步过，没有本地改动要写回去。
	a.mixTouched = false
}

// defaultMixParams 恢复混合画笔的三个混色参数。
func defaultMixParams() core.MixParams {
	p := core.DefaultMixParams()
	s := loadSettings()
	if v := s.MixBlend; v != nil && *v >= 0 && *v <= 1 {
		p.Blend = *v
	}
	if v := s.MixDilution; v != nil && *v >= 0 && *v <= 1 {
		p.Dilution = *v
	}
	if v := s.MixPersist; v != nil && *v >= 0 && *v <= 1 {
		p.Persistence = *v
	}
	return p
}

// defaultBaseOpacity 恢复方形底色层的透明度，默认 0.8（和工具条上的 80 一致）。
func defaultBaseOpacity() float64 {
	if v := loadSettings().BaseOpacity; v != nil && *v >= 0 && *v <= 1 {
		return *v
	}
	return 0.8
}

func (a *App) saveSettings() {
	hard, strength := a.LiqHardness, a.LiqStrength
	density, angle := a.ToneDensity, a.ToneAngle
	bucket, mosaic := a.BucketTolerance, a.MosaicBlock
	pattern := float64(a.TonePattern)
	toneDiameter := a.ToneDiameter
	liquifyDiameter := a.LiquifyDiameter
	liquifyMode := float64(a.LiquifyMode)
	brushTip := float64(a.BrushTip)
	baseOpacity := a.BaseFillOpacity
	var mixWidth, mixBlend, mixDil, mixPersist *float64
	if a.mixTouched {
		mixWidth = &a.MixWidth
		mixBlend = &a.MixBlend
		mixDil = &a.MixDilution
		mixPersist = &a.MixPersist
	}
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
		BrushTip:        &brushTip,
		BaseOpacity:     &baseOpacity,
		MixWidth:        mixWidth,
		MixBlend:        mixBlend,
		MixDilution:     mixDil,
		MixPersist:      mixPersist,
	})
	if err != nil {
		return
	}
	writeSettingsJSON(body)
}

// writeSettingsJSON 把本包这份设置合并进 settings.json：
// 设置页（winui）也会写同一个文件（保存目录 + 画笔默认值），
// 整份覆盖会互相抹掉对方的字段，所以这里只替换自己认识的键。
func writeSettingsJSON(body []byte) {
	path := settingsFile()
	var mine map[string]json.RawMessage
	if err := json.Unmarshal(body, &mine); err != nil {
		return
	}
	cur := map[string]json.RawMessage{}
	if old, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(old, &cur)
	}
	if cur == nil {
		cur = map[string]json.RawMessage{}
	}
	for k, v := range mine {
		cur[k] = v
	}
	out, err := json.MarshalIndent(cur, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, out, 0o644)
}
