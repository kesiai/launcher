// build/build.go —— 平台资产组装脚本。
//
// 用法：
//
//	go run ./build -package lite -goos windows -goarch amd64
//
// 流程（以 package=lite 为例）：
//  1. 读取 build/assets.yaml，取 -package 对应的资产包配置（lite、normal…）；
//  2. 将顶层 data 目录（Assets/data）复制到 <package>.data 目录
//     （Assets/lite/{GOOS}-{GOARCH}/data）；
//  3. 请求 url 获取各服务的最新版本，按 groupName/repoName 与 packages 配置匹配
//     （server/front 对应 groupName，kesi/operation 等对应 repoName），
//     按 {name}-{GOOS}-{GOARCH}.zip|.tar.gz 规则定位资产并下载、解压到 path；
//  4. 对 updateVersion: true 的服务，更新 <package>.data 下
//     lib/operation/programs.yml 与 lib/supervisor/supervisor.conf 中的版本号
//     （只替换版本值，文件其余内容逐字节保留）。
//
// 说明：目录名使用 Go 风格架构名（amd64/arm64），发布资产使用 x86_64/aarch64，
// 匹配资产时自动互转；darwin 平台仅提供 -binary.tar.gz 变体时自动回退；
// 前端包（front 组）资产名不带平台后缀（如 kesi_admin.zip），同样自动匹配；
// 平台无关的数据包（如 i18n-errcode）用 asset 固定资产名 + subdir 只取包内
// 子目录，见 PkgEntry 字段说明。
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------------------
// assets.yaml 配置
// ---------------------------------------------------------------------------

// Config assets.yaml 顶层结构：固定字段 url/data 之外，其余顶层键均为资产包
// （lite、normal…），由 loadConfig 解析到 Pkgs。
type Config struct {
	URL  string
	Data string
	Pkgs map[string]*PkgConfig
}

// PkgConfig 单个资产包配置：data 为公共数据目录的复制目标（含 {GOOS}/{GOARCH}
// 占位符），packages 按 groupName（server/front）列出需要下载的服务与前端包。
type PkgConfig struct {
	Data     string                `yaml:"data"`
	Packages map[string][]PkgEntry `yaml:"packages"`
}

// PkgEntry 一个待下载包：name 对应发布的 repoName，path 为解压目标目录；
// updateVersion 为 true 的服务在组装完成后更新其在 programs.yml /
// supervisor.conf 中的版本号。
//
// 可选字段：
//   - asset  固定资产名（如 i18n-errcode-windows-x86_64.zip）：平台无关的数据包，
//     跳过 {name}-{GOOS}-{GOARCH} 平台匹配，直接按名称定位资产
//   - subdir 只解压包内该目录下的文件到 path（前缀剥离），如 i18n-errcode
//     包内的 i18n 目录 → data/i18n
//   - updateConfigPath 为 true 时在 <path>/configs/config.yaml 的 ExtraConfig
//     节中增加/更新 ConfigPath 项（固定值，如 operation）
type PkgEntry struct {
	Name             string `yaml:"name"`
	Path             string `yaml:"path"`
	UpdateVersion    bool   `yaml:"updateVersion"`
	Asset            string `yaml:"asset"`
	Subdir           string `yaml:"subdir"`
	UpdateConfigPath bool   `yaml:"updateConfigPath"`
	AppendLiteConfig bool   `yaml:"appendLiteConfig"`
}

// ---------------------------------------------------------------------------
// 发布信息（url 返回的 JSON）
// ---------------------------------------------------------------------------

type Release struct {
	RepoName  string         `json:"repoName"`
	TagName   string         `json:"tagName"`
	GroupName string         `json:"groupName"`
	Assets    []ReleaseAsset `json:"assets"`
}

type ReleaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

func main() {
	log.SetFlags(0)

	pkgName := flag.String("package", "", "资产包名（assets.yaml 顶层键，如 lite、normal）")
	goos := flag.String("goos", runtime.GOOS, "目标平台（如 windows、linux、darwin）")
	goarch := flag.String("goarch", runtime.GOARCH, "目标架构（如 amd64、arm64，目录名沿用 Go 命名）")
	flag.Parse()

	if *pkgName == "" {
		flag.Usage()
		log.Fatalf("必须通过 -package 指定资产包名")
	}

	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("读取 assets.yaml 失败, %+v", err)
	}
	pkgCfg, ok := cfg.Pkgs[*pkgName]
	if !ok {
		log.Fatalf("assets.yaml 中不存在资产包 '%s'", *pkgName)
	}
	if cfg.URL == "" || cfg.Data == "" || pkgCfg.Data == "" {
		log.Fatalf("assets.yaml 中 url / data / %s.data 均不能为空", *pkgName)
	}

	// {GOOS}/{GOARCH} 占位符展开
	expand := func(s string) string {
		return strings.NewReplacer("{GOOS}", *goos, "{GOARCH}", *goarch).Replace(s)
	}

	// 1. 复制公共数据目录：Assets/data → Assets/lite/{GOOS}-{GOARCH}/data
	dataDst := expand(pkgCfg.Data)
	log.Printf("复制数据目录 %s → %s", cfg.Data, dataDst)
	if err := copyDir(cfg.Data, filepath.Join(dataDst, filepath.Base(filepath.Clean(cfg.Data)))); err != nil {
		log.Fatalf("复制数据目录失败, %+v", err)
	}

	// 2. 获取各服务最新版本信息
	releases, err := fetchReleases(cfg.URL)
	if err != nil {
		log.Fatalf("获取版本信息失败, %+v", err)
	}

	// 3. 逐包下载解压；记录 updateVersion 为 true 的服务版本
	versions := map[string]string{}
	for _, group := range slices.Sorted(maps.Keys(pkgCfg.Packages)) {
		for _, entry := range pkgCfg.Packages[group] {
			if entry.Name == "" || entry.Path == "" {
				log.Fatalf("资产包 '%s' 的 %s 组存在 name/path 为空的条目", *pkgName, group)
			}
			rel := findRelease(releases, group, entry.Name)
			if rel == nil {
				log.Fatalf("版本信息中找不到 %s/%s", group, entry.Name)
			}
			// 固定资产名（asset）直接按名称定位；否则按 GOOS/GOARCH 平台匹配
			var assetURL string
			if entry.Asset != "" {
				assetURL, err = findNamedAssetURL(rel, entry.Asset)
				if err != nil {
					log.Fatalf("定位 %s %s 的资产 '%s' 失败, %+v", entry.Name, rel.TagName, entry.Asset, err)
				}
			} else {
				assetURL, err = findAssetURL(rel, *goos, *goarch)
				if err != nil {
					log.Fatalf("定位 %s %s 的 %s/%s 资产失败, %+v", entry.Name, rel.TagName, *goos, *goarch, err)
				}
			}
			dest := expand(entry.Path)
			log.Printf("下载 %s %s（%s/%s）", entry.Name, rel.TagName, group, entry.Name)
			archivePath, err := download(assetURL)
			if err != nil {
				log.Fatalf("下载 %s 失败, %+v", entry.Name, err)
			}
			if entry.Subdir != "" {
				log.Printf("解压包内 %s 目录到 %s", entry.Subdir, dest)
			} else {
				log.Printf("解压到 %s", dest)
			}
			if err := extract(archivePath, dest, entry.Subdir); err != nil {
				os.Remove(archivePath)
				log.Fatalf("解压 %s 失败, %+v", entry.Name, err)
			}
			os.Remove(archivePath)

			// 更新 ExtraConfig.ConfigPath（如 operation 的 configs/config.yaml）
			if entry.UpdateConfigPath {
				if err := updateExtraConfigPath(filepath.Join(dest, "configs", "config.yaml")); err != nil {
					log.Fatalf("更新 %s 的 configs/config.yaml 失败, %+v", entry.Name, err)
				}
			}

			if entry.AppendLiteConfig && *goos != "darwin" {
				if err := appendOperationLiteConfig(filepath.Join(dest, "configs", "config.yaml")); err != nil {
					log.Fatalf("更新 %s 的 configs/config.yaml 失败, %+v", entry.Name, err)
				}
			}

			if entry.UpdateVersion {
				versions[entry.Name] = rel.TagName
			}
		}
	}

	// 4. 更新版本号（只改 updateVersion 为 true 的服务，其余内容不动）
	if len(versions) > 0 {
		log.Printf("更新版本号: %s", formatVersions(versions))
		if err := updateProgramsYml(filepath.Join(dataDst, "lib", "operation", "programs.yml"), versions); err != nil {
			log.Fatalf("更新 programs.yml 失败, %+v", err)
		}
		if err := updateSupervisorConf(filepath.Join(dataDst, "lib", "supervisor", "supervisor.conf"), versions); err != nil {
			log.Fatalf("更新 supervisor.conf 失败, %+v", err)
		}
	}

	download("")

	log.Printf("资产包 '%s'（%s/%s）组装完成", *pkgName, *goos, *goarch)
}

// formatVersions 按 name 排序输出版本表（日志用）。
func formatVersions(versions map[string]string) string {
	parts := make([]string, 0, len(versions))
	for _, name := range slices.Sorted(maps.Keys(versions)) {
		parts = append(parts, fmt.Sprintf("%s=%s", name, versions[name]))
	}
	return strings.Join(parts, ", ")
}

// ---------------------------------------------------------------------------
// 配置读取
// ---------------------------------------------------------------------------

// loadConfig 读取 assets.yaml（优先 build/assets.yaml，其次当前目录）。
// 顶层除 url/data 外的键均视为资产包（lite、normal…），逐个解码为 PkgConfig。
func loadConfig() (*Config, error) {
	var path string
	for _, candidate := range []string{"build/assets.yaml", "assets.yaml"} {
		if _, err := os.Stat(candidate); err == nil {
			path = candidate
			break
		}
	}
	if path == "" {
		return nil, fmt.Errorf("找不到 assets.yaml（已尝试 build/assets.yaml、assets.yaml）")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败, %w", path, err)
	}

	var raw map[string]yaml.Node
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("解析 %s 失败, %w", path, err)
	}

	cfg := &Config{Pkgs: map[string]*PkgConfig{}}
	for key, node := range raw {
		switch key {
		case "url":
			if err := node.Decode(&cfg.URL); err != nil {
				return nil, fmt.Errorf("解析 %s 的 url 失败, %w", path, err)
			}
		case "data":
			if err := node.Decode(&cfg.Data); err != nil {
				return nil, fmt.Errorf("解析 %s 的 data 失败, %w", path, err)
			}
		default:
			var pc PkgConfig
			if err := node.Decode(&pc); err != nil {
				return nil, fmt.Errorf("解析 %s 的资产包 '%s' 失败, %w", path, key, err)
			}
			cfg.Pkgs[key] = &pc
		}
	}
	return cfg, nil
}

// ---------------------------------------------------------------------------
// 目录复制
// ---------------------------------------------------------------------------

// copyDir 递归复制 src 目录到 dst（src 目录本身落入 dst，即 dst/<src 基名>/…，
// 与 cp -r 语义一致），已存在的同名文件覆盖，符号链接等非常规文件跳过。
func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func copyFile(src, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

// ---------------------------------------------------------------------------
// 版本信息查询与资产定位
// ---------------------------------------------------------------------------

// fetchReleases 请求 url 获取全部服务的最新版本信息。
func fetchReleases(url string) ([]Release, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("请求 %s 返回状态 %s", url, resp.Status)
	}

	var releases []Release
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("解析版本信息失败, %w", err)
	}
	return releases, nil
}

// findRelease 按 groupName/repoName 查找发布记录。
func findRelease(releases []Release, group, repo string) *Release {
	for i := range releases {
		if releases[i].GroupName == group && releases[i].RepoName == repo {
			return &releases[i]
		}
	}
	return nil
}

// archAliases 目录名使用 Go 架构名（amd64/arm64），发布资产使用 x86_64/aarch64，
// 匹配时两种拼写都尝试。
func archAliases(goarch string) []string {
	switch goarch {
	case "amd64":
		return []string{"amd64", "x86_64"}
	case "x86_64":
		return []string{"x86_64", "amd64"}
	case "arm64":
		return []string{"arm64", "aarch64"}
	case "aarch64":
		return []string{"aarch64", "arm64"}
	default:
		return []string{goarch}
	}
}

// findNamedAssetURL 按固定名称定位资产（平台无关的数据包，如
// i18n-errcode-windows-x86_64.zip，任何 GOOS/GOARCH 都下载同一个包）。
func findNamedAssetURL(rel *Release, name string) (string, error) {
	for _, asset := range rel.Assets {
		if asset.Name == name && asset.URL != "" {
			return asset.URL, nil
		}
	}
	return "", fmt.Errorf("资产列表 %v 中没有名为 '%s' 的包", assetNames(rel), name)
}

// findAssetURL 按发布命名定位资产，按优先级尝试：
//  1. {name}-{GOOS}-{arch}.zip / .tar.gz（标准平台包）
//  2. {name}-{GOOS}-{arch}-binary.tar.gz（darwin 仅提供 -binary 变体）
//  3. {name}.zip / .tar.gz（前端包与平台无关，如 kesi_admin.zip）
func findAssetURL(rel *Release, goos, goarch string) (string, error) {
	// 如果是前端包, 直接返回第一个文件
	if rel.GroupName == "front" {
		return rel.Assets[0].URL, nil
	}
	for _, arch := range archAliases(goarch) {
		candidates := []string{
			fmt.Sprintf("%s-%s-%s.zip", rel.RepoName, goos, arch),
			fmt.Sprintf("%s-%s-%s.tar.gz", rel.RepoName, goos, arch),
			fmt.Sprintf("%s-%s-%s-binary.tar.gz", rel.RepoName, goos, arch),
			rel.RepoName + ".zip",
			rel.RepoName + ".tar.gz",
		}
		for _, name := range candidates {
			for _, asset := range rel.Assets {
				if asset.Name == name && asset.URL != "" {
					return asset.URL, nil
				}
			}
		}
	}
	return "", fmt.Errorf("资产列表 %v 中没有匹配的包", assetNames(rel))
}

func assetNames(rel *Release) []string {
	names := make([]string, 0, len(rel.Assets))
	for _, asset := range rel.Assets {
		names = append(names, asset.Name)
	}
	return names
}

// ---------------------------------------------------------------------------
// 下载与解压
// ---------------------------------------------------------------------------

// download 下载 url 到临时文件并返回路径（调用方负责删除）。
// 大文件不设整体超时，由传输层控制连接。
func download(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("返回状态 %s", resp.Status)
	}

	// 临时文件保留原始扩展名：extract 按后缀区分 zip / tar.gz
	tmp, err := os.CreateTemp("", "assets-download-*"+filepath.Ext(strings.Split(url, "?")[0]))
	if err != nil {
		return "", err
	}
	n, copyErr := io.Copy(tmp, resp.Body)
	closeErr := tmp.Close()
	if copyErr != nil {
		os.Remove(tmp.Name())
		return "", copyErr
	}
	if closeErr != nil {
		os.Remove(tmp.Name())
		return "", closeErr
	}
	log.Printf("  已下载 %s（%.1f MB）", filepath.Base(url), float64(n)/1024/1024)
	return tmp.Name(), nil
}

// extract 按扩展名解压压缩包（.zip / .tar.gz）到 dest；
// subdir 非空时只解压包内该目录下的文件（前缀剥离），为空时解压整个包。
func extract(archivePath, dest, subdir string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if strings.HasSuffix(archivePath, ".zip") {
		return extractZip(archivePath, dest, subdir)
	}
	return extractTarGz(archivePath, dest, subdir)
}

// entryTarget 计算压缩包内条目在 dest 下的相对路径：subdir 非空时只保留
// 该目录下的条目并剥离其前缀（i18n/zh/xx → zh/xx），其余条目返回 false 跳过。
func entryTarget(name, subdir string) (string, bool) {
	cleaned := path.Clean(filepath.ToSlash(name))
	if cleaned == "." || cleaned == "/" {
		return "", false
	}
	if subdir == "" {
		return cleaned, true
	}
	prefix := path.Clean(filepath.ToSlash(subdir)) + "/"
	if !strings.HasPrefix(cleaned, prefix) {
		return "", false
	}
	return strings.TrimPrefix(cleaned, prefix), true
}

// safeJoin 将压缩包内条目名映射到 dest 下的安全路径：
// 绝对路径与 ".." 折叠为相对路径，防止路径穿越。
func safeJoin(dest, name string) string {
	return filepath.Join(dest, filepath.Clean("/"+filepath.ToSlash(name)))
}

func extractZip(archivePath, dest, subdir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, file := range r.File {
		rel, ok := entryTarget(file.Name, subdir)
		if !ok {
			continue
		}
		target := safeJoin(dest, rel)
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, file.Mode()); err != nil {
				return err
			}
			continue
		}
		if err := extractZipFile(file, target); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(file *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	in, err := file.Open()
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, file.Mode())
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}

func extractTarGz(archivePath, dest, subdir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		// pax 扩展头不是文件条目，跳过
		if hdr.Typeflag == tar.TypeXGlobalHeader || hdr.Typeflag == tar.TypeXHeader {
			continue
		}

		rel, ok := entryTarget(hdr.Name, subdir)
		if !ok {
			continue
		}
		target := safeJoin(dest, rel)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, hdr.FileInfo().Mode()); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := extractTarFile(tr, target, hdr.FileInfo().Mode()); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// Windows 宿主机无法创建符号链接，失败时跳过（Linux/macOS 构建机上正常创建）
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				log.Printf("  跳过符号链接 %s（%v）", hdr.Name, err)
			}
		default:
			// 硬链接、设备文件等不处理
		}
	}
}

func extractTarFile(r io.Reader, target string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, r)
	return err
}

// ---------------------------------------------------------------------------
// 版本号更新
// ---------------------------------------------------------------------------

// updateProgramsYml 更新 programs.yml 中指定服务的 version 值。条目形如：
//
//   - namespace: server
//     name: kesi
//     …
//     version: 1.2.9
//
// 行级替换 version 的值，其余内容（缩进、注释、行尾）逐字节保留。
func updateProgramsYml(path string, versions map[string]string) error {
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

// updateSupervisorConf 更新 supervisor.conf 中 [program:<name>] 段的 version 值：
//
//	[program:kesi]
//	version                 = 1.2.9
//
// 行级替换 = 右侧的值，键名与对齐空格保留；非 [program:…] 段（如 [supervisord]）
// 会清空当前服务名，避免其后的 version 行误挂到上一个服务。
func updateSupervisorConf(path string, versions map[string]string) error {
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

// updateExtraConfigPath 在 configs/config.yaml 的 ExtraConfig 节中增加/更新
// ConfigPath 项（固定值），行级编辑，其余内容（缩进、注释、行尾）逐字节保留：
//
//	ExtraConfig:
//	  ConfigPath: "../service/kesi/configs/config.yaml"
//
// 三种情况：节已存在且已有 ConfigPath → 改为固定值；节存在但没有该项 →
// 插入到节首；整节不存在 → 追加到文件末尾。
func updateExtraConfigPath(path string) error {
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
func appendOperationLiteConfig(path string) error {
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
