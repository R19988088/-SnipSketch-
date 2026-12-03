package app

// 用户设置持久化：目前记忆上次用过的笔宽。
// 路径 %APPDATA%\SketchShot\settings.json，与截图输出目录分开，卸载/清理图片不会丢手感。

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type userSettings struct {
	Width float64 `json:"width"`
}

func settingsFile() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "SketchShot")
	_ = os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, "settings.json")
}

const defaultBrushWidth = 4.0

// defaultWidth 给新建的 App 选初始笔宽：有记忆用记忆，没有用 4px。
func defaultWidth() float64 {
	if w := loadWidth(); w > 0 {
		return w
	}
	return defaultBrushWidth
}

// loadWidth 返回上次使用的笔宽；没有记录或值非法时返回 0，由调用方给默认值。
func loadWidth() float64 {
	body, err := os.ReadFile(settingsFile())
	if err != nil {
		return 0
	}
	var s userSettings
	if json.Unmarshal(body, &s) != nil {
		return 0
	}
	if s.Width < 1 || s.Width > 200 {
		return 0
	}
	return s.Width
}

// saveWidth 记住当前笔宽。只在一次拖动结束或点击滑块时调用，不在移动过程中写盘。
func (a *App) saveWidth() {
	body, err := json.Marshal(userSettings{Width: a.Width})
	if err != nil {
		return
	}
	_ = os.WriteFile(settingsFile(), body, 0o644)
}
