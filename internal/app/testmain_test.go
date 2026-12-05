package app

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain 把所有 app 测试的 settings.json 指到临时目录：
// 某些测试会调用 saveSettings，绝不能改写用户真实的手感配置。
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sketchshot-settings-")
	if err == nil {
		os.Setenv("SKETCHSHOT_SETTINGS", filepath.Join(dir, "settings.json"))
	}
	code := m.Run()
	if err == nil {
		os.RemoveAll(dir)
	}
	os.Exit(code)
}
