package winui

import (
	"os"
	"strings"
)

// inputModeConfig 是进程级的笔输入通道选择。默认两个都开，保留原来的兼容行为；
// 测试 Wacom 的 Wintab / Windows Ink 时可以只开其中一个，避免一条通道掩盖另一条。
//
//	SKETCHSHOT_INPUT=both   默认：Pointer + WinTab
//	SKETCHSHOT_INPUT=ink    只走 Windows Ink / WM_POINTER，不打开 WinTab
//	SKETCHSHOT_INPUT=wintab 只走 WinTab，忽略 WM_POINTER（坐标走 WM_MOUSE 兜底）
type inputModeConfig struct {
	Name   string
	Ink    bool
	Wintab bool
}

var inputMode = readInputMode()

func readInputMode() inputModeConfig {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("SKETCHSHOT_INPUT")))
	switch raw {
	case "ink", "windowsink", "pointer":
		return inputModeConfig{Name: "ink", Ink: true, Wintab: false}
	case "wintab", "wt":
		return inputModeConfig{Name: "wintab", Ink: false, Wintab: true}
	case "", "auto", "both":
		return inputModeConfig{Name: "both", Ink: true, Wintab: true}
	default:
		return inputModeConfig{Name: "both", Ink: true, Wintab: true}
	}
}

// InputModeName 返回当前输入模式，供诊断输出使用。
func InputModeName() string { return inputMode.Name }
