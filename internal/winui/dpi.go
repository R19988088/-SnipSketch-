package winui

// EnableDPIAwareness 必须在创建任何窗口前调用。
// 托盘常驻进程会先建隐藏窗口；如果等 NewWindow 再设置，进程 DPI 上下文已经固定，
// 后续截图窗口会拿到逻辑坐标 + 物理尺寸的混合结果（表现为工具条跑到屏幕外、
// 选框和光标对不上）。放在 main 最前面，保证整个进程统一用物理像素。
func EnableDPIAwareness() {
	if err := pSetProcessDpiAwarenessContext.Find(); err == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
		pSetProcessDpiAwarenessContext.Call(uintptr(0xFFFFFFFFFFFFFFFC))
	}
}
