// Package i18n 提供启动器后端下发文案的中英文查表（zh-CN / en）。
//
// 设计约定：
//   - zh 表是源文案（与代码中曾有的中文字面量一致），en 表与之对齐；
//     en 缺失自动回退 zh，zh 也缺失时返回 key 本身（开发期暴露漏翻）。
//   - 语言由前端在启动时通过 LauncherService.SetLocale 同步过来
//     （navigator.language / 用户手动切换），Go 侧不做系统语言探测，
//     默认中文（wails 窗口与托盘在 SetLocale 前按中文创建，随后重建）。
//   - 步骤标题按稳定步骤 ID（"step.<id>"）在服务层边界翻译，
//     平台 task.Step 的中文 Title() 保持原样作为回退；标题带参数的
//     步骤（如 "下载安装包 %s"）例外 —— 在自身 Title() 里用 Tf
//     完成带参翻译，服务层边界回退到该自带标题。
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// 语言标识
const (
	LangZh = "zh"
	LangEn = "en"
)

// currentLang 当前语言（"zh" / "en"），默认中文。
var currentLang atomic.Value

func init() {
	currentLang.Store(LangZh)
}

// SetLang 设置当前语言：以 "en" 开头 → 英文，其它值（含 "zh-CN"）一律中文。
func SetLang(lang string) {
	currentLang.Store(normalize(lang))
}

// Lang 返回当前语言（"zh" / "en"）。
func Lang() string {
	return currentLang.Load().(string)
}

// normalize 把任意 locale（如 "en-US"、"zh-CN"）归一为 LangZh / LangEn。
func normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(l, LangEn) {
		return LangEn
	}
	return LangZh
}

// lookup 在当前语言表中查 key：en 未命中回退 zh；两侧都未命中返回 false。
func lookup(key string) (string, bool) {
	if Lang() == LangEn {
		if v, ok := en[key]; ok {
			return v, true
		}
	}
	return zhLookup(key)
}

func zhLookup(key string) (string, bool) {
	v, ok := zh[key]
	return v, ok
}

// T 返回 key 的当前语言文案；无命中时原样返回 key。
func T(key string) string {
	if v, ok := lookup(key); ok {
		return v
	}
	return key
}

// Tf 返回按 T(key) 模板格式化后的文案。
func Tf(key string, args ...any) string {
	return fmt.Sprintf(T(key), args...)
}

// StepTitle 返回步骤标题："step.<id>" 命中时返回翻译，未命中回退
// 平台步骤的原始标题（平台 task.Step 结构体的 Title() 不做改动）。
//
// 模板携带格式动词（如 "下载安装包 %s"）而服务层边界拿不到参数时，
// 同样回退步骤自带标题 —— 此类步骤在自身 Title() 里用 Tf 直接完成
// 带参翻译（如 common.DownloadSetupPackage 的 "下载安装包 Package.zip"）。
func StepTitle(id, fallback string) string {
	v, ok := lookup("step." + id)
	if !ok {
		return fallback
	}
	if strings.Contains(v, "%") {
		return fallback
	}
	return v
}
