# 架构说明

## 分层

```
cmd/sketchshot      入口，只做参数解析与后端装配
   │
internal/app        截图状态机：选区 / 工具 / 撤销栈 / 导出（不碰任何系统 API）
   │
internal/ui         工具条：布局、命中测试、按钮与图标全部自绘（不碰任何系统 API）
   │
internal/core       位图、抗锯齿光栅器、画笔内核、标注模型（不碰任何系统 API）
   │
internal/winui      Windows 后端：窗口 / 抓屏 / WinTab+Ink 压感 / 剪贴板 / 文字 / 贴图
```

`core`、`ui`、`app` 三个包没有任何 `syscall` 或平台相关代码，可以直接被 macOS、Linux 后端复用。

## 数据流

```
BitBlt 抓屏 ──► core.Image（虚拟桌面，物理像素）
                     │
              app.Sel 选区（同坐标系）
                     │
        ┌────────────┴─────────────┐
   选区原图 src              标注层 layer（同选区尺寸，直通 alpha）
        └────────────┬─────────────┘
                 Export() ► *image.RGBA ► PNG / 剪贴板
```

覆盖层的绘制是**脏区增量**的，入口在 `app.Commit()`：

1. `Base` 是启动时一次性预计算的轻微压暗底图（保留 88% 亮度，不是传统截图工具那种半透明黑）；
2. 把 `Base` 的脏区拷进输出缓冲；
3. 脏区与选区相交时，盖回选区原图并按整数 alpha 合成标注层（只在交集内逐像素）；
4. 选区边框、四角把手、尺寸标签（绘制受 `Image.Clip` 限制在脏区内）；
5. 工具条：`Program` 是整条工具条（含阴影）的离屏缓存，只在工具/颜色/笔宽/hover 变化时重建；
6. 放大镜、笔头预览圈、移动参考线等瞬态元素。

`Commit()` 返回本次真正更新过的矩形，窗口只对这一块 `BitBlt`，不再每帧整屏重绘。
脏区来源：笔迹 `Stroke.Move/End` 返回的 stamp 包围盒、拖动图元的旧/新 `ItemBounds`、
工具条矩形、放大镜与笔头圈的旧/新位置。笔的采样率高于刷新率，`Window.refreshMove()` 
以 7ms 为间隔合并刷新；按下/抬起/键盘等低频操作强制立即提交。

窗口后台缓冲直接使用 `CreateDIBSection` 的内存：`core.Image.Pix` 指向 DIB 像素，
`app.Commit` 只写脏区，随后 `BitBlt` 脏区到窗口 DC。

工具条阴影按面板尺寸缓存（`App.ensureShadow`），笔宽拖动时直接复用；GDI 文字按
(内容, 字号, 粗体, 颜色) 缓存位图，避免重复排版。

## 压感链路

双模式，两条链路互不替代：

1. **WinTab**（`winui/wintab.go`）：`WTOpenW` 在窗口上开一个 context（`CXO_SYSTEM|CXO_MESSAGES`，`PK_NORMAL_PRESSURE`），`WT_PACKET`（默认消息基址 `0x7FF0`）到达时用 `WTPacket` 读压力并归一化。它只提供压力和笔尖按下状态，坐标仍来自 Ink 或鼠标——与 PhotoCraft 的 `crates/tablet/wintab.rs` 同一策略。`wintab32.dll` 缺失或没有数位板时 `WTOpen` 返回 0，自动退回纯 Ink。
2. **Windows Ink**（`winui/window.go`）：
   `WM_POINTERDOWN / UPDATE / UP` → `GetPointerInfo` 取屏幕坐标；
   `GetPointerPenInfo(id, &penMask, &penInfo)` 取 `pressure`（0–1024）与 `penFlags`；第二个参数必须是显式的 `PEN_MASK` 指针，否则参数错位；
3. 合并规则：WinTab 采样在 250ms 内新鲜、且（笔尖按下，或笔事件压力 > 0.02）时用 WinTab 压力，否则用事件自带压力；鼠标事件只在笔尖按下时才借用 WinTab。
4. `core.Stabilizer`：
   - dead zone 裁剪 + `maximumPressure` 归一化到 16 位；
   - SAI 式曲线 `rise/(rise + elasticity·(1-x)^1.19)`（默认 elasticity 4.24）；
   - 压力与坐标分别做因果滑动平均（压力窗口 5、坐标窗口 8）；
5. `BrushPreset.SizeForPressure` 把压力映射成直径：`minSize + (1-minSize)·p^gamma`；
6. `Stroke.stampAt` 沿路径按 `spacing·直径` 的间距盖圆章，覆盖率写入笔迹遮罩并把增量合到标注层。
   单次采样的章数上限 64（超出按 1.5×最细半径拉长步长），瞬移硬上限 512，避免一次事件涂几千万像素。

笔迹内部不会重复加深：同一笔的所有 stamp 在遮罩里取 `max`（喷枪/马克笔用叠加流量），
抬笔后从遮罩一次性合成，保证半透明颜色也正确。

## 新增平台后端要实现的清单

| 能力 | Windows 实现 | 说明 |
| --- | --- | --- |
| 抓屏 | `winui/capture.go`：`BitBlt` + `CAPTUREBLT` | 输出 `*core.Image` + 虚拟桌面原点 |
| 覆盖层窗口 | `winui/window.go`：`WS_POPUP` + `WS_EX_TOPMOST` | 全屏、无边框、抢焦点 |
| 指针与压感 | `winui/window.go`：`WM_POINTER` + `GetPointerPenInfo`；`winui/wintab.go`：`WTOpenW` + `WT_PACKET` | 需要输出 `(x, y, pressure, isPen)`；WinTab 只补压力，坐标由 Ink 或鼠标给 |
| 文字渲染 | `winui/text.go`：GDI `TextOutW` 到 DIB | 实现 `core.TextRenderer` |
| 文字输入 | `winui/textinput.go`：原生 `EDIT` 子类化 | 必须支持输入法 |
| 剪贴板 | `winui/clipboard.go`：`CF_DIB`（自底向上行序）+ PNG | 先写 DIB 让粘贴立刻可用，再按私有标记补 PNG；macOS 对应 `NSPasteboard` |
| 结果提示 | `winui/toast.go`：独立线程自绘胶囊窗（Per-Monitor V2） | 回车收起覆盖层后贴光标显示 1.4 秒，不抢焦点、鼠标穿透 |
| 贴图 | `winui/pin.go`：独立置顶小窗口 | 拖动移动，双击/右键关闭；主覆盖层关闭后进程继续服务贴图 |
| 定时退出 | `winui/window.go`：`SetTimer` | 仅冒烟测试使用 |

macOS 建议：`CGDisplayCreateImage` 抓屏、`NSWindow`（`borderless` + `level: .screenSaver`）、
`NSEvent` 的 `pressure` 属性（`NSEvent.subtype == .tabletPoint`）、`NSPasteboard`、
`CoreText` 渲染文字。Linux 建议：`XShade`/`PipeWire` 抓屏、X11 或 Wayland 覆盖层、
`XInput2` 的 `valuator` 取压力。

## 关键文件

| 文件 | 职责 |
| --- | --- |
| `core/brush_pressure.go` | 压感归一化、SAI 曲线、坐标/压力平滑 |
| `core/brush_presets.go` | 6 种笔头的参数化定义 |
| `core/brush_stroke.go` | stamp 采样、遮罩累积、增量合成 |
| `core/raster.go` | SDF 抗锯齿：圆、圆角矩形、椭圆、胶囊线、多边形 |
| `core/annot.go` | 标注模型与渲染（含 123 序号徽章） |
| `ui/toolbar.go` | 两行工具条布局与绘制 |
| `ui/icons.go` | 15 个工具的矢量图标 |
| `app/app.go` | 选区、工具状态机、撤销栈、导出 |
| `winui/window.go` | 窗口、消息循环、指针与键盘 |
| `winui/wintab.go` | WinTab 上下文、`WT_PACKET` 解析、压力归一化 |
| `winui/pin.go` | 置顶贴图小窗口 |
