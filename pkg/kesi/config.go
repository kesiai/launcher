package kesi

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------
// 版本号更新
// ---------------------------------------------------------------------------

// UpdateProgramsYml 更新 programs.yml 中指定服务的 version 值。条目形如：
//
//   - namespace: server
//     name: kesi
//     …
//     version: 1.2.9
//
// 行级替换 version 的值，其余内容（缩进、注释、行尾）逐字节保留。
func UpdateProgramsYml(path string, versions map[string]string) error {
	nameRe := regexp.MustCompile(`^\s*-?\s*name:\s*"?([^\s"]+)"?\s*$`)
	versionRe := regexp.MustCompile(`^(\s*version:\s*).+$`)
	current := ""
	return updateFileLines(path, func(lines []string) ([]string, bool) {
		changed := false
		for i, line := range lines {
			if m := nameRe.FindStringSubmatch(line); m != nil {
				current = m[1]
				continue
			}
			if newLine, replaced := replaceVersion(line, versionRe, current, versions); replaced {
				lines[i] = newLine
				changed = true
			}
		}
		return lines, changed
	})
}

// UpdateSupervisorConf 更新 supervisor.conf 中 [program:<name>] 段的 version 值：
//
//	[program:kesi]
//	version                 = 1.2.9
//
// 行级替换 = 右侧的值，键名与对齐空格保留；非 [program:…] 段（如 [supervisord]）
// 会清空当前服务名，避免其后的 version 行误挂到上一个服务。
func UpdateSupervisorConf(path string, versions map[string]string) error {
	sectionRe := regexp.MustCompile(`^\[([^\]]*)\]`)
	versionRe := regexp.MustCompile(`^(\s*version\s*=\s*).+$`)
	current := ""
	return updateFileLines(path, func(lines []string) ([]string, bool) {
		changed := false
		for i, line := range lines {
			if m := sectionRe.FindStringSubmatch(line); m != nil {
				current = ""
				if name, ok := strings.CutPrefix(m[1], "program:"); ok {
					current = name
				}
				continue
			}
			if newLine, replaced := replaceVersion(line, versionRe, current, versions); replaced {
				lines[i] = newLine
				changed = true
			}
		}
		return lines, changed
	})
}

// replaceVersion 若 line 是 version 行且当前服务在 versions 中，
// 返回替换版本值后的行（保留键名对齐与行尾 \r）。
func replaceVersion(line string, versionRe *regexp.Regexp, current string, versions map[string]string) (string, bool) {
	m := versionRe.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	version, ok := versions[current]
	if !ok {
		return "", false
	}
	// 行尾 \r 保留（CRLF 文件不改动行尾）
	trailing := ""
	if strings.HasSuffix(line, "\r") {
		trailing = "\r"
	}
	newLine := m[1] + version + trailing
	if newLine == line {
		return "", false
	}
	return newLine, true
}

// UpdateExtraConfigPath 在 configs/config.yaml 的 ExtraConfig 节中增加/更新
// ConfigPath 项（固定值），行级编辑，其余内容（缩进、注释、行尾）逐字节保留：
//
//	ExtraConfig:
//	  ConfigPath: "../service/kesi/configs/config.yaml"
//
// 三种情况：节已存在且已有 ConfigPath → 改为固定值；节存在但没有该项 →
// 插入到节首；整节不存在 → 追加到文件末尾。
func UpdateExtraConfigPath(path string) error {
	const configPathValue = `"../service/kesi/configs/config.yaml"`
	const configEntry = `  ConfigPath: ` + configPathValue

	// 顶层 ExtraConfig: 节（不能匹配到缩进的子键）
	sectionRe := regexp.MustCompile(`^ExtraConfig:\s*(#.*)?\r?$`)
	keyRe := regexp.MustCompile(`^([ \t]+ConfigPath:\s*).*$`)

	return updateFileLines(path, func(lines []string) ([]string, bool) {
		// ExtraConfig 节的行范围：空行、缩进行、注释行均视为节内
		inSection := func(s string) bool {
			return s == "" || s == "\r" || s[0] == ' ' || s[0] == '\t' || s[0] == '#'
		}

		for i, line := range lines {
			if !sectionRe.MatchString(line) {
				continue
			}
			// 节内已有 ConfigPath：改为固定值
			for j := i + 1; j < len(lines) && inSection(lines[j]); j++ {
				m := keyRe.FindStringSubmatch(lines[j])
				if m == nil {
					continue
				}
				newLine := m[1] + configPathValue
				if strings.HasSuffix(lines[j], "\r") {
					newLine += "\r"
				}
				if newLine == lines[j] {
					return lines, false
				}
				lines[j] = newLine
				return lines, true
			}
			// 节内没有 ConfigPath：插入到节首（行尾跟随节头）
			entryLine := configEntry
			if strings.HasSuffix(line, "\r") {
				entryLine += "\r"
			}
			lines = append(lines[:i+1], append([]string{entryLine}, lines[i+1:]...)...)
			return lines, true
		}

		// 整个文件没有 ExtraConfig 节：追加到末尾（跟随原文件行尾风格，
		// 结尾空元素代表文件末尾换行，需保持在其后）
		cr := ""
		if n := len(lines); n > 0 {
			last := lines[n-1]
			if last == "" && n > 1 {
				last = lines[n-2]
			}
			if strings.HasSuffix(last, "\r") {
				cr = "\r"
			}
		}
		if n := len(lines); n > 0 && lines[n-1] == "" {
			lines = append(lines[:n-1], "ExtraConfig:"+cr, configEntry+cr, "")
		} else {
			lines = append(lines, "ExtraConfig:"+cr, configEntry+cr)
		}
		return lines, true
	})
}

// AppendOperationLiteConfig 更新 operation 配置文件, 增加 lite 配置
func AppendOperationLiteConfig(path string) error {
	liteCfg := `LiteMode: true
# Lite 模式动态反向代理:安装/升级/卸载带 HTTP 接口的服务时自动维护 kesi 的路由文件
LiteProxy:
  RoutesFile: "../service/kesi/configs/routes.yaml"
  DefaultNamespace: "/rest"`

	cfgBytes, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cfg := fmt.Sprintf("%s\r\n%s", string(cfgBytes), liteCfg)
	return os.WriteFile(path, []byte(cfg), 0755)
}

// UpdateYamlFile 在 YAML 配置文件中按 "A.B.C" 点路径更新叶子键的值。
// 行级替换目标行的值，其余内容（{占位符}、空值、注释、引号、行尾）逐字节
// 保留——不能整文档反序列化重写：`Password: {NEW_PASSWORD}` 的裸花括号
// 占位符是 flow mapping 语法，重序列化会改写成 {NEW_PASSWORD: 空串}，
// 导致后续占位符替换失效。值原样写入，含 YAML 特殊字符时由调用方负责加引号。
// 文件不存在时报错（updateFileLines 的跳过语义面向可选文件，此处文件必需）。
func UpdateYamlFile(path string, updates map[string]string) error {
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("读取 %s 失败, %w", path, err)
	}
	for key, value := range updates {
		if err := updateYamlPath(path, strings.Split(key, "."), value); err != nil {
			return err
		}
	}
	return nil
}

// updateYamlPath 行级更新单个点路径：逐段在父键的缩进块内定位 `Key:` 段头
// （首段认缩进 0 的顶层键），最后一段替换行内 `:` 后的值，保留行内注释与
// 行尾 \r。
func updateYamlPath(path string, segments []string, value string) error {
	// 段头行：`Key:` 后只能跟空白/注释/行尾；叶子键的值由 leafRe 解析
	keyRe := func(seg string) *regexp.Regexp {
		return regexp.MustCompile(`^[ \t]*` + regexp.QuoteMeta(seg) + `:[ \t]*(#.*)?\r?$`)
	}
	leaf := segments[len(segments)-1]
	leafRe := regexp.MustCompile(`^([ \t]*` + regexp.QuoteMeta(leaf) + `:)([ \t]*)(.*?)([ \t]+#.*)?$`)

	var pathErr error
	err := updateFileLines(path, func(lines []string) ([]string, bool) {
		parent, indent := -1, -1
		for _, seg := range segments[:len(segments)-1] {
			re := keyRe(seg)
			root := indent < 0
			j, ok := scanKeyLine(lines, parent+1, indent, func(line string, ind int) bool {
				return (!root || ind == 0) && re.MatchString(line)
			})
			if !ok {
				pathErr = fmt.Errorf("%s: 找不到 key: %s", path, seg)
				return lines, false
			}
			parent, indent = j, indentOfLine(lines[j])
		}

		root := indent < 0
		j, ok := scanKeyLine(lines, parent+1, indent, func(line string, ind int) bool {
			return (!root || ind == 0) && leafRe.MatchString(strings.TrimSuffix(line, "\r"))
		})
		if !ok {
			pathErr = fmt.Errorf("%s: 找不到 key: %s", path, strings.Join(segments, "."))
			return lines, false
		}
		// 叶子键不能带子节点/列表项，写成标量会破坏结构
		if _, hasChild := scanKeyLine(lines, j+1, indentOfLine(lines[j]), func(string, int) bool { return true }); hasChild {
			pathErr = fmt.Errorf("%s: %s 不是叶子键", path, strings.Join(segments, "."))
			return lines, false
		}

		line, trailing := strings.TrimSuffix(lines[j], "\r"), ""
		if line != lines[j] {
			trailing = "\r"
		}
		m := leafRe.FindStringSubmatch(line)
		sep := m[2]
		if sep == "" {
			sep = " " // 裸 `Key:` 行补一个空格，避免 `Key:value`
		}
		newLine := m[1] + sep + value + m[4] + trailing
		if newLine == lines[j] {
			return lines, false
		}
		lines[j] = newLine
		return lines, true
	})
	if pathErr != nil {
		return pathErr
	}
	return err
}

// scanKeyLine 在父键的缩进块内查找 match 的行：从 start 起跳过空行与注释行，
// 遇到缩进不深于 parentIndent 的内容行即块结束。parentIndent < 0 表示顶层，
// 不设块边界（顶层键的缩进 0 由 match 自行约束）。
func scanKeyLine(lines []string, start, parentIndent int, match func(line string, indent int) bool) (int, bool) {
	for j := start; j < len(lines); j++ {
		line := lines[j]
		t := strings.TrimLeft(line, " \t")
		if t == "" || t == "\r" || strings.HasPrefix(t, "#") {
			continue
		}
		ind := len(line) - len(t)
		if parentIndent >= 0 && ind <= parentIndent {
			break
		}
		if match(line, ind) {
			return j, true
		}
	}
	return 0, false
}

// indentOfLine 行首空白（空格/Tab）宽度
func indentOfLine(s string) int {
	return len(s) - len(strings.TrimLeft(s, " \t"))
}

// updateFileLines 行级改写：fn 返回（可能修改过的）行与是否变更；未变更时不落盘。
// 按 \n 切分与拼接、逐行保留 \r，避免改动行尾；文件不存在时跳过
// （全新组装的目标目录可能尚未生成这两个文件，由其它流程提供）。
func updateFileLines(path string, fn func([]string) ([]string, bool)) error {
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			log.Printf("  %s 不存在，跳过版本更新", path)
			return nil
		}
		return fmt.Errorf("读取 %s 失败, %w", path, err)
	}

	lines := strings.Split(string(content), "\n")
	lines, changed := fn(lines)
	if !changed {
		log.Printf("  %s 内容无变化，未改动", path)
		return nil
	}

	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), perm); err != nil {
		return fmt.Errorf("写入 %s 失败, %w", path, err)
	}
	log.Printf("  已更新 %s", path)
	return nil
}
