package winui

// 运行期诊断日志：只有 SKETCHSHOT_TRACE=1（或 --trace）时才写。
// 每个阶段都有 enter/leave 标记，外加 400ms 心跳；卡死时最后一条 enter
// 和 STUCK 行就能定位卡在哪个调用里。日志落在 exe 同级 docs/runtime.log。

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

var (
	traceMu      sync.Mutex
	traceFile    *os.File
	traceOn      bool
	traceSeq     atomic.Int64
	tracePending atomic.Int64
	tracePhase   atomic.Value
	tracePhaseAt atomic.Int64
)

// TraceInit 打开运行日志。
func TraceInit() {
	if os.Getenv("SKETCHSHOT_TRACE") == "" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Join(filepath.Dir(exe), "docs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "runtime.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	traceFile = f
	traceOn = true
	tracePhase.Store("start")
	tracePhaseAt.Store(time.Now().UnixMilli())
	tracef("=== start pid=%d %s ===", os.Getpid(), time.Now().Format("2006-01-02 15:04:05"))
	go traceWatch()
}

func tracef(format string, args ...any) {
	if !traceOn || traceFile == nil {
		return
	}
	line := time.Now().Format("15:04:05.000") + " " + fmt.Sprintf(format, args...) + "\n"
	traceMu.Lock()
	traceFile.WriteString(line)
	traceMu.Unlock()
}

// traceEnter 标记进入一个阶段。正常路径不写日志（否则 240Hz 的笔事件会淹掉文件）；
// 只有这个阶段耗时超过 12ms 才补一行 SLOW，永久卡死则由心跳的 STUCK 行暴露。
func traceEnter(name string) func() {
	if !traceOn {
		return func() {}
	}
	id := traceSeq.Add(1)
	tracePending.Add(1)
	tracePhase.Store(name)
	at := time.Now()
	tracePhaseAt.Store(at.UnixMilli())
	return func() {
		tracePending.Add(-1)
		if d := time.Since(at); d >= 12*time.Millisecond {
			tracef("SLOW#%d %s %v", id, name, d.Round(time.Microsecond))
		}
	}
}

func traceSlow(name string, d time.Duration, extra string) {
	if !traceOn || d < 15*time.Millisecond {
		return
	}
	tracef("SLOW %s %v %s", name, d.Round(time.Microsecond), extra)
}

// traceWatch 心跳：主线程卡住时这里仍在写，能把"进程还活着但消息循环不转"区分出来。
func traceWatch() {
	start := time.Now()
	for {
		time.Sleep(400 * time.Millisecond)
		if !traceOn {
			return
		}
		phase, _ := tracePhase.Load().(string)
		held := time.Now().UnixMilli() - tracePhaseAt.Load()
		tracef("alive +%dms phase=%s held=%dms pending=%d seq=%d",
			time.Since(start).Milliseconds(), phase, held, tracePending.Load(), traceSeq.Load())
		if tracePending.Load() > 0 && held > 2000 {
			tracef("STUCK phase=%s held=%dms seq=%d", phase, held, traceSeq.Load())
		}
	}
}
