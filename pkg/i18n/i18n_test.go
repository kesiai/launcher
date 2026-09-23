package i18n

import (
	"regexp"
	"slices"
	"testing"
)

// en 缺失 key（用于回退链测试）：仅存在于 zh 表。
const zhOnlyKey = "test.zh-only"

func init() {
	zh[zhOnlyKey] = "只在中文表"
}

func TestFallbackChain(t *testing.T) {
	SetLang(LangEn)

	if got := T("msg.pending"); got != "Pending" {
		t.Errorf("en 命中: got %q, want %q", got, "Pending")
	}

	if got := T(zhOnlyKey); got != "只在中文表" {
		t.Errorf("en 缺失回退 zh: got %q, want %q", got, "只在中文表")
	}

	if got := T("no.such-key"); got != "no.such-key" {
		t.Errorf("两侧缺失返回 key: got %q, want %q", got, "no.such-key")
	}
}

func TestSetLangNormalize(t *testing.T) {
	cases := map[string]string{
		"en":    LangEn,
		"en-US": LangEn,
		"EN":    LangEn,
		"zh":    LangZh,
		"zh-CN": LangZh,
		"":      LangZh,
		"fr":    LangZh,
	}
	for in, want := range cases {
		SetLang(in)
		if got := Lang(); got != want {
			t.Errorf("SetLang(%q): got %q, want %q", in, got, want)
		}
	}
}

func TestTfFormatting(t *testing.T) {
	SetLang(LangEn)
	if got := Tf("msg.executing", "Download package"); got != "Running Download package" {
		t.Errorf("Tf en: got %q", got)
	}
	SetLang(LangZh)
	if got := Tf("msg.executing", "下载安装包"); got != "正在执行 下载安装包" {
		t.Errorf("Tf zh: got %q", got)
	}
}

func TestStepTitle(t *testing.T) {
	SetLang(LangEn)
	if got := StepTitle("env-check", "fallback"); got != "Environment check" {
		t.Errorf("命中翻译: got %q", got)
	}
	if got := StepTitle("unknown-step", "原始标题"); got != "原始标题" {
		t.Errorf("未命中回退原始标题: got %q", got)
	}
	// 模板带格式动词而边界未提供参数：回退步骤自带标题
	// （带参标题由步骤 Title() 用 Tf 自行翻译）。
	if got := StepTitle("download", "Download package Package.zip"); got != "Download package Package.zip" {
		t.Errorf("带参模板回退自带标题: got %q", got)
	}
}

// verbRe 匹配格式动词（%% 字面量不算动词）。
var verbRe = regexp.MustCompile(`%[-+ #0]*\d*(?:\.\d+)?[a-zA-Z]`)

// TestTableParity 校验 en 与 zh 的 key 集合与格式动词一致，防止两表漂移
// （en 缺 key 会回退中文、缺动词会显示字面 %s）。
func TestTableParity(t *testing.T) {
	for k, v := range zh {
		if k == zhOnlyKey {
			continue // 测试专用：仅存在于 zh 表
		}
		ev, ok := en[k]
		if !ok {
			t.Errorf("en 缺失 key: %s", k)
			continue
		}
		zv, evo := verbRe.FindAllString(v, -1), verbRe.FindAllString(ev, -1)
		if !slices.Equal(zv, evo) {
			t.Errorf("key %s 格式动词不一致: zh=%q en=%q", k, zv, evo)
		}
	}
	for k := range en {
		if _, ok := zh[k]; !ok {
			t.Errorf("zh 缺失 key: %s", k)
		}
	}
}
