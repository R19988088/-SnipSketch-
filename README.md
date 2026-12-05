# 速写截图 SketchShot

带压感的截图标注工具，Go 编写，Windows 后端已可用，核心层为跨平台设计。

## 功能

- **压感**：WinTab + Windows Ink 双模式。WinTab（`wintab32.dll`）只补压力和笔尖状态，坐标仍来自 Windows Ink 或鼠标；驱动关掉 Windows Ink 时也能拿到真实笔压。两条链路都不可用时退化为恒定宽度。
- **截图**：常驻托盘，单击图标直接进全屏覆盖层（右键菜单保留「截图 / 退出」）；拖拽选区即原位标注，不先落临时截图文件。选区外只轻微压暗（保留 88% 亮度），不会把桌面变黑。
- **工具条**：单行浮动面板，直接合成在全屏覆盖层里（不自绘底图，也不再单独建顶层窗口，避免被主窗口压住或抢焦点）。顺序严格对齐 picSSS：移动 / 橡皮 / 画笔 / 铅笔 / 网点 / 填充 / 液化，后面是清空与保存。
- **数值就在按钮里**：画笔和铅笔显示当前直径，网点显示 `大小 比例 密`（默认 `24.0 1.00 密60`）；选中网点时工具条紧跟着排出六个网屏缩略图，点一下即套用。密度数值可直接左右拖动，已画好的同图样网点会按笔迹几何原地重放，不会把网点烧成像素。所有参数写进每个标注图元，重放与撤销还原的是当时的值。
- **最小压力 1px**：画笔和铅笔的大笔径也按真实笔压起笔，压感设备最轻一档（实测 0.02~0.05）落到 1px，不会因为笔径大就变成 6~10px。
- **4K 不卡**：脏区按多条细边/多段笔迹分别提交，不再一有动静就合成整屏；4K 全屏区长笔迹不再出现整块 3711×2008 的重绘。
- Undo / Redo、Ctrl+C、Ctrl+S、Enter 完成、Esc 取消。回车只做一次导出就收起覆盖层，PNG 编码、剪贴板与写盘都在后台线程完成（4K 全屏选区也不会再卡约 1 秒）；托盘模式下结果用光标旁的小提示告知。

## 构建

```powershell
.\build.ps1
```

或：

```powershell
go build -o sketchshot.exe .\cmd\sketchshot
```

无第三方依赖，`go.mod` 为空依赖，可离线编译。

## 运行

```powershell
.\sketchshot.exe
```

默认常驻托盘，不弹窗、不留控制台：

1. 单击托盘图标直接进入全屏截图；右键菜单也有「截图 / 退出」，双击图标同样可截图。
2. 拖拽选择区域，松手即进入标注。
3. 工具条默认在选区下方；选区伸到屏幕下半段或下方放不下时，优先翻到选区上方。
4. 用笔或鼠标标注，`Enter` 完成并复制，`Esc` 取消；覆盖层立刻收起，复制到剪贴板、PNG 编码和写盘都在后台完成。托盘常驻时，成功后会在光标旁弹一条 1.4 秒的自绘小提示，失败则弹对话框说明原因。
5. 工具条右侧的七色圆点是颜色选择，点一下即换当前标注颜色。

> 剪贴板里的 `CF_DIB` 按 BITMAPINFOHEADER 的正高度自底向上写出，Office / 画图等按 DIB 读取的应用粘贴出来不会再上下颠倒；随后还会补一个 PNG 格式，现代应用优先读它。

也可以直接全屏截图、跳过托盘：

```powershell
.\sketchshot.exe --screenshot
```

## 自检

```powershell
.\sketchshot.exe --selftest
```

不弹窗，输出两张图：`selftest-canvas.png`（纯标注结果）与 `selftest-overlay.png`（含工具条的完整覆盖层），并在控制台打印压感曲线采样。

```powershell
.\sketchshot.exe --smoke
```

窗口显示 0.9 秒后自动退出，用于验证抓屏、窗口与消息循环。

## 渲染与性能

覆盖层不是每帧整屏重画，而是**脏区增量 + 分层缓存**：

- 未选区只做「轻微压暗」：启动时一次性把桌面按 88% 亮度预计算成 `Base`，不是一个不断重算的半透明黑罩；
- 每次只重绘脏区（笔迹 stamp 包围盒、拖动图元旧/新包围盒、工具条矩形、放大镜与笔头圈），窗口只 `BitBlt` 这一块；
- 工具条整条（含投影）烤进离屏位图，只在工具/颜色/笔宽/hover 变化时重建；投影按面板尺寸单独缓存；
- 文字位图按（内容、字号、粗体、颜色）缓存，不重复走 GDI；
- 笔迹增量写入标注层，抬笔不再重放全部历史；放序号/文字也只增量画一个新图元；
- 单次采样最多盖 `maxStampSteps`（64）个章，超过就把步长拉伸到 1.5 倍最细半径；丢事件导致的瞬移最多 `hardMaxSteps`（512）章。这样一次事件不会因为「4000 步 × 每步一个直径 2r 的圆」变成几千万像素，把消息队列压死；
- 指针移动按 6ms 合并刷新，被跳过的那帧用 9ms 定时器兜底，保证最后一个采样一定落屏；
- **回车提交不占消息循环**：导出用整数 alpha（直通 alpha + 32 位整字写入，4K 全屏约 30ms），然后立刻投 `WM_CLOSE`；PNG 只编码一次（BestSpeed 无损档）并复用到剪贴板与文件，DIB 打包、写盘、补 PNG 全在后台线程，窗口退出前用 WaitGroup 等它们写完；
- 剪贴板先写 `CF_DIB`（4K 约 20ms），粘贴立刻可用；PNG 在后台补进同一个剪贴板，补之前用私有格式标记确认剪贴板还归本次截图，不会覆盖别人刚复制的内容。
- 结果提示是独立线程按物理像素创建的胶囊小窗（Per-Monitor V2，4K/175% 缩放下不会被虚拟化拉糊），贴在光标旁 1.4 秒后自毁；`WS_EX_TRANSPARENT` 让鼠标点击穿透，不抢焦点。

实测（1986×1076 虚拟桌面，1100×640 选区，`go test ./internal/app/ -v -run Cost`）：
单帧笔迹约 74µs、选区拖拽约 2.4ms、工具条整体重建约 6.8ms（原来单帧全屏约 40ms）。

## 压感排查

工具条右下角和笔尖旁边会显示当前压感链路：

| 显示 | 含义 |
| --- | --- |
| `WT` | WinTab 正在提供压力（最可靠，笔迹不会突然变恒定宽度） |
| `Ink` | 走 Windows Ink（`WM_POINTER` + `GetPointerPenInfo`） |
| `WT·待包` | WinTab 上下文已打开，但还没收到任何包 —— 笔可能不在感应区，或驱动只认 Windows Ink |
| `WT·无包` | 有指针事件，但 WinTab 一直没发包 —— 驱动没把笔交给 WinTab |
| `鼠标` | 没检测到笔，按恒定宽度画 |

笔尖旁的百分比随力度变化就说明压感生效；一直是 `100%` 说明系统把这支笔当成了普通鼠标。

诊断命令：

```powershell
.\sketchshot.exe --probe
```

会写出 `docs/probe.txt`，内容是 WinTab 上下文是否打开、设备名（例如 `WACOM Tablet`）、消息基址和启动耗时。没有 `wintab32.dll` 或没有数位板时 `WinTab=false`，程序自动退回纯 Windows Ink。

```powershell
.\sketchshot.exe --wt-spy
```

全屏 6 秒，统计期间收到的 WinTab 包数，写入 `%TEMP%\sketchshot-wtspy.txt`。`packets=0` 说明驱动一个包都没发——笔不在感应区，或驱动只走 Windows Ink。

**签名提醒**：`GetPointerPenInfo` 只有两个参数 `(pointerId, *POINTER_PEN_INFO)`。`penMask` 是结构体里的出参，不是入参；按 MSDN 里 `PEN_MASK` 的说法多传一个 mask 指针，系统会把那块 4 字节内存当成 120 字节结构体写，直接写穿栈——表现就是"下笔一次就卡死"。

日志：

- `%TEMP%\sketchshot-pen.log`：前 40 个指针事件，格式 `pointerType mask pressure flags`；
  `pointerType = 1` 是笔、`2` 触摸、`3` 鼠标。
- `%TEMP%\sketchshot-wintab.log`：前 20 个 WinTab 包，`0.xxx down=true/false`。文件不存在说明一个包都没收到。

如果 WinTab 和某个绘图软件抢笔导致异常，可临时关掉它：

```powershell
$env:SKETCHSHOT_NO_WINTAB="1"; .\sketchshot.exe
```

## 目录

```
cmd/sketchshot/      入口（windows / 其他平台两个构建标签版本）
internal/core/       纯 Go：位图、抗锯齿光栅器、画笔内核、标注模型（跨平台）
internal/ui/         纯 Go：工具条布局、命中测试、图标与自绘（跨平台）
internal/app/        纯 Go：截图状态机、撤销栈、导出（跨平台）
internal/winui/      Windows 后端：窗口、BitBlt 抓屏、WinTab/Ink 双路压感、GDI 文字、剪贴板、贴图
docs/ARCHITECTURE.md 分层与新增平台后端的接口清单
```

## 已知限制

- 目前只有 Windows 后端；macOS / Linux 需要按 `docs/ARCHITECTURE.md` 的接口清单补齐。
- 托盘图标使用系统通用图标，尚未内置专属 ico。
- 未注册全局热键，截图入口是托盘左键单击（右键菜单保留「截图 / 退出」）。
