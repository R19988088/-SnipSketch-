//go:build !windows

package main

import "fmt"

// 核心渲染（internal/core）、工具条布局（internal/ui）与标注状态机（internal/app）
// 完全与平台无关；当前只实现了 Windows 后端（internal/winui）。
func main() {
	fmt.Println("SketchShot 0.7 当前只提供 Windows 后端。")
	fmt.Println("core / ui / app 三个包已与平台解耦，新增 macOS 或 Linux 后端时只需实现：")
	fmt.Println("  抓屏、全屏覆盖窗口与消息循环、指针压感、剪贴板、文字渲染与输入框。")
}
