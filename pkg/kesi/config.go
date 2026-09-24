package kesi

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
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

// UpdateYamlByPath 在 yaml.Node 树里按 "a.b.c" 路径设置值
func UpdateYamlByPath(node *yaml.Node, path []string, value string) error {
	if node.Kind == yaml.DocumentNode {
		node = node.Content[0]
	}

	for i := range path {
		if node.Kind != yaml.MappingNode {
			return fmt.Errorf("路径 %v 不是 map", path[:i+1])
		}
		var next *yaml.Node
		for j := 0; j < len(node.Content); j += 2 {
			k := node.Content[j]
			v := node.Content[j+1]
			if k.Value == path[i] {
				next = v
				break
			}
		}

		if next == nil {
			return fmt.Errorf("找不到 key: %s", path[i])
		}
		node = next
	}

	// 改最后一级的值
	node.Value = value
	node.Tag = "!!str" // 视类型可改成 !!int / !!bool
	return nil
}

func UpdateYamlFile(path string, updates map[string]string) (string, bool, error) {
	data, _ := os.ReadFile(path)
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return "", false, err
	}

	for key, value := range updates {
		paths := strings.Split(key, ".")
		if err := UpdateYamlByPath(&root, paths, value); err != nil {
			return "", false, err
		}
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	defer enc.Close()

	if err := enc.Encode(&root); err != nil {
		return "", false, err
	}
	return buf.String(), false, nil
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
