package i18n

import "testing"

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
}
