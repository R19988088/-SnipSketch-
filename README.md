# 速写截图 SketchShot

带压感的截图标注工具，Go 编写，Windows 后端已可用，核心层为跨平台设计。

## 功能

- **压感**：WinTab + Windows Ink 双模式。WinTab（`wintab32.dll`）只补压力和笔尖状态，坐标仍来自 Windows Ink 或鼠标；驱动关掉 Windows Ink 时也能拿到真实笔压。两条链路都不可用时退化为恒定宽度。
- **多笔头**：墨水笔、铅笔（颗粒）、马克笔、喷枪、水彩、针管笔，参数化笔头（硬度/流量/间距/压力响应/颗粒）。
- **截图**：全屏覆盖层 + 拖拽选区 + 放大镜与十六进制取色 + 尺寸标签；选区外只轻微压暗（保留 88% 亮度），不会把桌面变黑。
- **工具条**：两行浮动面板，13 个工具 + 撤销/重做 + 复制/保存/取消/完成 + 色板 + 笔宽滑块 + 压感开关。
- **标准 123 序号标记**：点击即落一个圆形数字徽章，编号取「现有最大 + 1」，撤销后不跳号。
- **贴图**：工具条上的「贴图」把当前选区钉在屏幕最上层，可拖动，双击或右键关闭；主覆盖层随即退出。
- 矩形、椭圆、箭头、文字、高亮、马赛克、橡皮（擦除标注）。
- Undo / Redo、Ctrl+C、Ctrl+S、Enter 完成、Esc 取消。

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

启动即进入全屏截图：

1. 拖拽选择区域（松手进入标注）。
2. 工具条出现在选区下方（空间不足时自动翻到上方）。
3. 用笔或鼠标标注，`Enter` 完成并复制，`Esc` 取消。
4. 结果同时复制到剪贴板并保存到 `图片\速写截图\`。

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
- 指针移动按 6ms 合并刷新，被跳过的那帧用 9ms 定时器兜底，保证最后一个采样一定落屏。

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

## 压感数学

与 PhotoCraft 的 `TabletPressureFilter`、picSSS 的 `InputFilter`、SnapClick 的 `AnnotationInputStabilizer` 同一套三层链路：

1. dead zone 与 maximum pressure 归一化到 16 位；
2. SAI 式曲线：`rise/(rise + elasticity·(1-p)^1.19)`，默认 `elasticity = 4.24`；
3. 压力与坐标各自做因果滑动平均（默认压力窗口 5、坐标窗口 8），只使用已经到达的采样，因此不引入额外延迟。

默认参数：`deadZone 0.06 / elasticity 4.24 / 坐标平滑 8 / 压力平滑 5`，与 picSSS 画板一致。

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
- 未注册全局热键与托盘常驻，需手动启动。
