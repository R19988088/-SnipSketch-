//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"sketchshot/internal/winui"
)

const helpText = `速写截图 SketchShot 0.7 — 带压感的截图标注工具

用法:
  sketchshot            常驻托盘，单击图标直接截图，右键菜单“截图 / 打开作品目录 / 设置 / 退出”
  sketchshot --screenshot 直接进入截图（不常驻托盘）
  sketchshot --settings 打开设置页（保存目录 + 画笔参数）
  sketchshot --smoke    冒烟测试（窗口显示 0.9 秒后自动退出）
  sketchshot --selftest 渲染自检（不弹窗，生成两张 PNG）
  sketchshot --probe    压感诊断（WinTab 上下文 / 设备名 / 启动耗时，写入 docs\probe.txt）
  sketchshot --wt-spy   采集 6 秒 WinTab 包（包数写入 %TEMP%\sketchshot-wtspy.txt）
  sketchshot --help     显示帮助

快捷键（只有这四个工具键）:
  B 画笔：再按依次换混合画笔 / 铅笔 / 画笔；其他工具按 B 切回上次用的画笔
  E 橡皮   L 液化   P 网点
  Ctrl+Z 撤销   Ctrl+Shift+Z / Ctrl+Y 重做
  [ ] 调整笔宽
  网点工具：左右拖动工具条里的“密”数值，已画的同图样网点会按原笔迹重放
  混合画笔：拖过已有颜色会把画布颜色带进笔迹，混色 / 稀释 / 持久见设置页
  Enter 完成并复制   Esc 取消（覆盖层立刻收起，复制/存盘在后台完成）

输出:
  自动复制到剪贴板，同时保存到 图片\速写截图\；右键菜单“设置”里可以换成别的目录
`

func main() {
	// DPI 上下文必须在任何窗口/GetDpiForWindow 之前定下来；否则托盘进程会先
	// 被系统固定成 DPI-unaware，截图窗口的坐标和 Screen 尺寸对不上。
	winui.EnableDPIAwareness()
	// 窗口必须和创建它的线程绑定：Go 的 goroutine 可能被调度到别的 OS 线程，
	// 那样 GetMessage 会去等一个不属于该窗口的空消息队列，窗口就永久无响应。
	runtime.LockOSThread()
	directScreenshot := false
	for _, a := range os.Args[1:] {
		switch a {
		case "--screenshot":
			directScreenshot = true
			continue
		case "--trace":
			// 打开运行日志（docs/runtime.log），然后继续正常启动
			os.Setenv("SKETCHSHOT_TRACE", "1")
			continue
		case "-h", "--help", "/?":
			os.Stdout.WriteString(helpText)
			return
		case "--selftest":
			if err := winui.SelfTest("docs"); err != nil {
				fmt.Fprintln(os.Stderr, "自检失败:", err)
				os.Exit(1)
			}
			return
		case "--wt-spy":
			w, err := winui.NewWindow()
			if err != nil {
				fmt.Fprintln(os.Stderr, "启动失败:", err)
				os.Exit(1)
			}
			ready := w.WinTabReady()
			handle := w.WinTabHandle()
			msgBase := w.WinTabMsg()
			w.AutoClose(6000)
			os.WriteFile(filepath.Join(os.TempDir(), "sketchshot-wtspy-start.txt"), []byte("start\n"), 0o644)
			w.Run()
			os.WriteFile(filepath.Join(os.TempDir(), "sketchshot-wtspy-end.txt"), []byte("end\n"), 0o644)
			out := fmt.Sprintf("WinTab=%v handle=%d device=%q packets=%d pressure=%.3f msg=0x%X dll=%q\n",
				ready, handle, winui.WinTabDevice(), w.WinTabPackets(), w.WinTabPressure(), msgBase, winui.WinTabDLLPath())
			os.WriteFile(filepath.Join(os.TempDir(), "sketchshot-wtspy.txt"), []byte(out), 0o644)
			winui.PenLogFlush()
			return
		case "--probe":
			t0 := time.Now()
			w, err := winui.NewWindow()
			elapsed := time.Since(t0)
			if err != nil {
				fmt.Fprintln(os.Stderr, "启动失败:", err)
				os.Exit(1)
			}
			msg := fmt.Sprintf("WinTab=%v handle=%d msg=0x%X device=%q dll=%q selection=%q input=%q startup=%dms\n",
				w.WinTabReady(), w.WinTabHandle(), w.WinTabMsg(), winui.WinTabDevice(), winui.WinTabDLLPath(), winui.WinTabSelection(), winui.InputModeName(), elapsed.Milliseconds())
			os.WriteFile("docs/probe.txt", []byte(msg), 0o644)
			w.CloseNow()
			winui.PenLogFlush()
			return
		case "--settings":
			winui.OpenSettings()
			return
		case "--smoke":
			w, err := winui.NewWindow()
			if err != nil {
				fmt.Fprintln(os.Stderr, "启动失败:", err)
				os.Exit(1)
			}
			w.AutoClose(900)
			w.Run()
			winui.PenLogFlush()
			fmt.Println("冒烟测试通过：窗口创建、抓屏、消息循环、渲染均正常")
			return
		}
	}
	if !directScreenshot {
		if err := winui.RunTray(); err != nil {
			fmt.Fprintln(os.Stderr, "托盘启动失败:", err)
			os.Exit(1)
		}
		// 托盘退出时可能还有一次回车提交在后台写盘，等它写完再结束进程
		winui.WaitPending()
		// 笔/压力日志是异步重写的，退出前补一次同步落盘
		winui.PenLogFlush()
		return
	}
	w, err := winui.NewWindow()
	if err != nil {
		fmt.Fprintln(os.Stderr, "启动失败:", err)
		os.Exit(1)
	}
	w.Run()
	winui.PenLogFlush()
}
