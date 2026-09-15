#!/usr/bin/env bash
# 在 WSL 内交叉编译 Linux arm64 安装器。
#
# 为什么要在 WSL 里跑：build/linux 的 build:docker 步骤把仓库挂进 wails-cross 容器
# （-v "$ROOT_DIR:/app"），ROOT_DIR 须是 Docker（WSL2）能识别的 Linux 路径。
# 因此在 WSL 内、于仓库的 Linux 挂载路径（如 /mnt/f/...）执行整个 wails3 task，
# 而不是在 Windows powershell 里执行。
#
# 前置（缺失会提示，不自动装）：
#   1. WSL2 + 内装 Docker（免 Docker Desktop）  — 见 README「Linux arm64 构建（WSL2+Docker）」
#   2. Go / Node(npm) / wails3 CLI（WSL/amd64）
#
# 用法（在 WSL 里）：
#   bash scripts/build_linux_wsl.sh
# 产物：bin/linux_arm64_lite_supervisor_offline
#
# 说明：linux 端 Go 代码若未完成移植（pkg/utils 的 windows 依赖、linux 卸载服务等，
# 见 README「移植待办」），go build 会在此失败 —— 那是代码问题，非本脚本能绕过。

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
echo "== 仓库目录: $ROOT =="

need() { # need <cmd> <提示>
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "缺少: $1 —— $2" >&2
    return 1
  fi
}
need wails3 "Wails v3 CLI。安装: go install github.com/wailsapp/wails/v3/cmd/wails3@latest"
need go     "Go。见 https://go.dev/dl（WSL/amd64）"
need node   "Node/npm。见 https://nodejs.org（WSL/amd64）"
need docker "Docker。WSL2 内装 docker.io 并 sudo service docker start，见 README"

docker info >/dev/null 2>&1 || {
  echo "Docker 守护进程未运行。WSL2: sudo service docker start" >&2
  exit 1
}

ARCH="${ARCH:-arm64}"
IMAGE="wails-cross:linux-${ARCH}"
GOPROXY_ARG="${GOPROXY:+GOPROXY=$GOPROXY}"

# Linux GUI 需 cgo 链接 webkit，镜像内的 gcc/webkit 必须与目标同架构。
# 因此在 amd64 WSL 上交叉 arm64，须构建/运行 arm64 版镜像（--platform linux/arm64），
# 依赖 qemu/binfmt 模拟。
# 每次都执行 docker build：layer 缓存使其近乎秒级，同时保证 Dockerfile（如 cc-retry
# 包装器、build.sh 逻辑）更新后镜像自动跟上 —— 避免"镜像存在就跳过"用到旧脚本。
echo "== 校验/构建 $IMAGE 镜像（有缓存时很快） =="
wails3 task linux:setup:docker ARCH="$ARCH" ${GOPROXY_ARG}

echo "== 交叉编译 linux ${ARCH} 安装器（含内嵌卸载器） =="
wails3 task linux:build ARCH="$ARCH" BINARY=linux_arm64_lite_supervisor_offline/install

echo "== 完成。产物：$ROOT/bin/linux_arm64_lite_supervisor_offline =="
ls -la "$ROOT/bin/linux_arm64_lite_supervisor_offline"
