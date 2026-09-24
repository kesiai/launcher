package kesi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// updateYamlSample 模拟 kesi config.yaml 模板的关键形态：
// 裸花括号占位符、空值裸键、行内注释（均不能被改写波及）。
const updateYamlSample = `App:
  RunMode: release
  Gorm:
    DBType: mysql # postgres
    Postgres:
      Host: 127.0.0.1
      Password: {NEW_PASSWORD}
  Redis:
    Password:
    PoolSize: 10
`

func TestUpdateYamlFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(updateYamlSample), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := UpdateYamlFile(path, map[string]string{
		"App.Gorm.DBType": "sqlite3",
	}); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// 仅 DBType 行的值变化；占位符、空值、注释、其余行逐字节保留
	want := strings.Replace(updateYamlSample, "DBType: mysql", "DBType: sqlite3", 1)
	if string(got) != want {
		t.Errorf("更新结果不符合预期:\n got: %q\nwant: %q", got, want)
	}
}

func TestUpdateYamlFileCRLF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	orig := strings.ReplaceAll(updateYamlSample, "\n", "\r\n")
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := UpdateYamlFile(path, map[string]string{"App.Gorm.DBType": "sqlite3"}); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(orig, "DBType: mysql", "DBType: sqlite3", 1)
	if string(got) != want {
		t.Errorf("CRLF 行尾应原样保留:\n got: %q\nwant: %q", got, want)
	}
}

func TestUpdateYamlFileErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(updateYamlSample), 0o644); err != nil {
		t.Fatal(err)
	}

	// 找不到中间 key / 顶层 key；路径指向非叶子键；文件不存在
	for _, key := range []string{"App.NotFound", "NotFound", "App", "App.Gorm"} {
		if err := UpdateYamlFile(path, map[string]string{key: "x"}); err == nil {
			t.Errorf("%s: 期望报错，实际成功", key)
		}
	}
	if err := UpdateYamlFile(filepath.Join(dir, "missing.yaml"), map[string]string{"A": "b"}); err == nil {
		t.Error("文件不存在应报错")
	}
}
