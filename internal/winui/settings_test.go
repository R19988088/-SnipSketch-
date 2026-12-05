package winui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestPersistSettingsRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "SketchShot", "settings.json")
	want := settingsData{SaveDir: `E:\作品\截图速写`}
	if err := persistSettings(p, want); err != nil {
		t.Fatalf("persistSettings: %v", err)
	}

	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("读回配置: %v", err)
	}
	var got settingsData
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("解析配置: %v", err)
	}
	if got.SaveDir != want.SaveDir {
		t.Fatalf("save_dir = %q, want %q", got.SaveDir, want.SaveDir)
	}

	// 空目录（恢复默认）也要能正常写进去
	if err := persistSettings(p, settingsData{}); err != nil {
		t.Fatalf("persistSettings(empty): %v", err)
	}
	raw, _ = os.ReadFile(p)
	if err := json.Unmarshal(raw, &got); err != nil || got.SaveDir != "" {
		t.Fatalf("恢复默认后 save_dir = %q (err=%v)", got.SaveDir, err)
	}
}

func TestDefaultSaveDirShape(t *testing.T) {
	d := defaultSaveDir()
	if filepath.Base(d) != "速写截图" {
		t.Fatalf("默认目录 = %q", d)
	}
	if filepath.Base(filepath.Dir(d)) != "Pictures" {
		t.Fatalf("默认目录不在 图片 下: %q", d)
	}
}

func TestSaveFilePathName(t *testing.T) {
	p := saveFilePath()
	if !regexp.MustCompile(`^SketchShot_\d{8}_\d{6}\.png$`).MatchString(filepath.Base(p)) {
		t.Fatalf("文件名不对: %q", filepath.Base(p))
	}
	if _, err := os.Stat(filepath.Dir(p)); err != nil {
		t.Fatalf("保存目录不存在: %v", err)
	}
}
