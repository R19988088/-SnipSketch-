package winui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 环形队列只保留最近 20 笔，第 21 笔起淘汰最旧的一笔。
func TestPenLogKeepsRecentTwenty(t *testing.T) {
	var entries []string
	for i := 1; i <= 25; i++ {
		entries = append(entries, fmt.Sprintf("[#%d] 第 %d 笔", i, i))
		entries = trimPenEntries(entries, penLogKeep)
	}
	if len(entries) != penLogKeep {
		t.Fatalf("应只保留 %d 笔，实际 %d 笔", penLogKeep, len(entries))
	}
	if !strings.HasPrefix(entries[0], "[#6]") || !strings.HasPrefix(entries[len(entries)-1], "[#25]") {
		t.Fatalf("保留区间应为 #6..#25，实际 %q..%q", entries[0], entries[len(entries)-1])
	}
}

// 笔的首针是程序固定值，不能混进最小/平均/最大压力统计；来源计数仍要包含首针。
func TestPenStrokePressureStatsSkipFixedDab(t *testing.T) {
	s := &penStrokeRecord{dabFixed: true}
	s.add(0.010, "WT")
	s.add(0.500, "WT")
	s.add(0.200, "Ink")
	s.add(0.800, "无当前压力")

	if s.samples != 4 {
		t.Fatalf("采样数应为 4，得到 %d", s.samples)
	}
	if s.firstDab != 0.010 {
		t.Fatalf("首针应记录 0.010，得到 %v", s.firstDab)
	}
	if s.statN != 3 {
		t.Fatalf("固定首针不应进统计，统计样本应为 3，得到 %d", s.statN)
	}
	if s.min != 0.200 || s.max != 0.800 {
		t.Fatalf("压力最小/最大应为 .200/.800，得到 %v/%v", s.min, s.max)
	}
	if got := s.sum / float64(s.statN); got != 0.500 {
		t.Fatalf("平均压力应为 .500，得到 %v", got)
	}
	if s.last != 0.800 {
		t.Fatalf("末值应为 .800，得到 %v", s.last)
	}
	if s.srcWT != 2 || s.srcInk != 1 || s.srcFallback != 1 {
		t.Fatalf("来源计数错误: WT=%d Ink=%d 兜底=%d", s.srcWT, s.srcInk, s.srcFallback)
	}
}

// 曲线抽样必须保留整笔首尾，否则长笔迹的收笔压力会被截掉。
func TestSampleCurveKeepsFirstAndLast(t *testing.T) {
	vals := make([]float64, 1000)
	for i := range vals {
		vals[i] = float64(i) / 1000
	}
	out := sampleCurve(vals, penLogCurvePoints)
	if len(out) != penLogCurvePoints {
		t.Fatalf("应抽成 %d 个点，得到 %d", penLogCurvePoints, len(out))
	}
	if out[0] != ".000" || out[len(out)-1] != ".999" {
		t.Fatalf("首尾点应保留，得到 %q..%q", out[0], out[len(out)-1])
	}
}

// 日志正文要能直接看出识别结果、压力统计和来源，方便用户只发文件就能排查。
func TestRenderPenLogContainsStrokeDetail(t *testing.T) {
	rec := penStrokeRecord{
		seq:      3,
		start:    time.Date(2026, 12, 6, 12, 5, 31, 0, time.Local),
		dur:      840 * time.Millisecond,
		path:     "Pointer",
		kind:     "笔（WinTab 认回）",
		via:      "PointerType=鼠标(4)，penInfo=成功，按下前已悬停认笔，WinTab 悬停/按下包认出",
		wintab:   true,
		dabFixed: true,
		x0:       412, y0: 338, x1: 520, y1: 400,
	}
	rec.add(0.010, "WT")
	rec.add(0.500, "WT")
	rec.add(0.200, "Ink")

	text := renderPenLog(penLogHeader{
		version: "0.7",
		started: time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local),
		env: penLogEnv{
			wintabReady: true,
			ctx: wtContextInfo{
				Open: true, MsgBase: wtDefBase, PktData: wtPacketData,
				AxisOK: true, Axis: wtAxis{Max: 32767}, AxisIndex: 15,
			},
			devices: []wtDeviceInfo{{
				Index: 0, Name: "WACOM Tablet", AxisOK: true,
				Axis: wtAxis{Max: 32767}, AxisIndex: 15,
			}},
		},
	}, []string{renderPenStroke(rec)}, 0)

	for _, want := range []string{
		"只保留最近 20 笔",
		"WACOM Tablet",
		"[#3] 2026-12-06 12:05:31.000",
		"识别=笔（WinTab 认回）",
		"按下前已悬停认笔",
		"首针 .010（固定）",
		"最小 .200",
		"平均 .350",
		"来源 WT=2  Ink=1",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("日志缺少 %q:\n%s", want, text)
		}
	}
}

// Pointer 侧统计要能区分“Mask 没有压力位”和“有压力位但值为 0”。
func TestPenStrokePointerMaskStats(t *testing.T) {
	s := &penStrokeRecord{}
	s.notePointer(pointerPenInfo{PenMask: penMaskPressure, Pressure: 0}, true, pointerFlagInContact)
	s.notePointer(pointerPenInfo{PenMask: penMaskPressure, Pressure: 900}, true, pointerFlagInContact)
	if s.inkSamples != 2 || s.inkFails != 0 {
		t.Fatalf("笔信息样本应为 2，得到 %d（失败 %d）", s.inkSamples, s.inkFails)
	}
	if s.inkMaskSamples != 2 || s.inkPositive != 1 {
		t.Fatalf("Mask 压力位/正压力计数错误: mask=%d positive=%d", s.inkMaskSamples, s.inkPositive)
	}
	if s.penMaskAny&penMaskPressure == 0 {
		t.Fatalf("任意一帧的 Mask 压力位应被保留: 0x%X", s.penMaskAny)
	}
	text := renderPenStroke(*s)
	for _, want := range []string{"Mask 含压力位=2", "Pressure>0=1", "原始压力 0..900 末 900"} {
		if !strings.Contains(text, want) {
			t.Fatalf("日志缺少 %q:\n%s", want, text)
		}
	}
}

// WinTab 包计数、首末包和原始压力必须写进单笔正文，远程日志才能判断驱动有没有发包。
func TestPenStrokeWintabDetail(t *testing.T) {
	rec := penStrokeRecord{
		seq: 1, start: time.Now(), path: "Pointer", kind: "笔", via: "PointerType=笔(3)",
		wintab: true, wtMsgCalls: 1,
	}
	rec.add(0.500, "WT")
	raw := wtRawPacket{Valid: true, Pressure: 1200, Down: true, Near: true}
	raw.Words[0] = 3 // proximity + 其它位
	raw.Words[7] = 1 // 笔尖接触
	raw.Words[11] = 1200
	rec.noteWintab(raw, true, true)
	text := renderPenStroke(rec)
	for _, want := range []string{
		"WinTab 包 消息=1 有效=1 空包=0 轮询=0",
		"按下包=1 悬停包=1",
		"原始压力 1200..1200",
		"首包 00000003",
		"末包 00000003",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("日志缺少 %q:\n%s", want, text)
		}
	}
}

// 一笔没画时也要有文件，正文给出明确提示，用户不用怀疑日志是不是没开。
func TestRenderPenLogEmpty(t *testing.T) {
	text := renderPenLog(penLogHeader{version: "0.7", started: time.Now()}, nil, 0)
	if !strings.Contains(text, "暂无记录") {
		t.Fatalf("空日志应有提示:\n%s", text)
	}
}

// 重启后要接上旧文件里的笔迹，不能一启动就把历史清空。
func TestLoadPenEntriesKeepsHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pen-input.log")
	var b strings.Builder
	b.WriteString("速写截图 0.7 · 笔识别与压力输入记录\n")
	b.WriteString("------------------------------------------------\n")
	for i := 1; i <= 22; i++ {
		fmt.Fprintf(&b, "[#%d] 第 %d 笔\n      来源 WT=%d\n\n", i, i, i)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, maxSeq := loadPenEntries(path)
	if len(entries) != penLogKeep {
		t.Fatalf("恢复后应只留 %d 笔，实际 %d 笔", penLogKeep, len(entries))
	}
	if maxSeq != 22 {
		t.Fatalf("应读出最大序号 22，实际 %d", maxSeq)
	}
	if !strings.HasPrefix(entries[0], "[#3]") || !strings.HasPrefix(entries[len(entries)-1], "[#22]") {
		t.Fatalf("应保留 #3..#22，实际 %q..%q", entries[0], entries[len(entries)-1])
	}
}

// 端到端：一笔从按下到抬笔，flush 后文件里必须真的有识别、统计和来源。
func TestPenStrokeWritesLogFile(t *testing.T) {
	dir := t.TempDir()
	oldPath := penLogPathOverride
	oldMax := wtPressureMax
	penLogPathOverride = filepath.Join(dir, "pen-input.log")
	wtPressureMax = 32767
	defer func() {
		penLogPathOverride = oldPath
		wtPressureMax = oldMax
	}()

	var w Window
	w.wtCtx = 1
	w.beginPenStroke(penStrokeStart{
		path:        "Pointer",
		pointerType: pointerTypePen,
		penInfoOK:   true,
		kind:        "笔",
		via:         "PointerType=笔(3)，penInfo=成功",
		pen:         true,
		x:           412,
		y:           338,
	}, penFirstDabPressure, "WT")
	w.notePenStroke(0.420, "WT", 500, 360)
	w.notePenStroke(0.730, "Ink", 520, 380)
	w.endPenStroke("")
	PenLogFlush()

	body, err := os.ReadFile(penLogPathOverride)
	if err != nil {
		t.Fatalf("日志文件未写出: %v", err)
	}
	text := string(body)
	for _, want := range []string{
		"[#",
		"识别=笔",
		"首针 .010（固定）",
		"最小 .420",
		"平均 .575",
		"最大 .730",
		"来源 WT=2  Ink=1",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("文件缺少 %q:\n%s", want, text)
		}
	}
}
