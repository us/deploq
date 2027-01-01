<p align="center">
  <img src="docs/images/hero.jpg" height="120" alt="deploq" />
</p>
<p align="center">轻量级 Docker Compose 项目 Webhook 部署工具。单一二进制文件，只需 git 和 docker。</p>
<p align="center">
  <a href="https://github.com/us/deploq/releases"><img src="https://img.shields.io/github/v/release/us/deploq" alt="Release"></a>
  <a href="https://github.com/us/deploq/actions"><img src="https://img.shields.io/github/actions/workflow/status/us/deploq/ci.yml?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/us/deploq" alt="License"></a>
  <a href="https://github.com/us/deploq/stargazers"><img src="https://img.shields.io/github/stars/us/deploq" alt="Stars"></a>
</p>
<p align="center">
  <a href="#快速开始">快速开始</a> •
  <a href="docs/">文档</a> •
  <a href="CHANGELOG.md">更新日志</a> •
  <a href="README.md">English</a>
</p>

## 最新版本

### v0.0.3
- 事件类型过滤（`trigger: [push, release]`），支持 ping 事件
- 部署失败处理：`/status/{project}` 端点 + `on_failure` Shell 钩子
- CI 状态检查：部署前等待 GitHub CI 通过
- 输入验证和安全性改进

### v0.0.2
- 多平台二进制发布（linux/darwin, amd64/arm64）

[完整更新日志 →](CHANGELOG.md)

## 为什么选择 deploq？

大多数部署工具要么过于复杂（Kubernetes、Ansible），要么过于脆弱（纯 Shell 脚本）。deploq 恰好处于最佳位置：一个接收 Webhook 并运行 `docker compose up` 的单一二进制文件。无代理、无 YAML 模板引擎、无集群管理。

- **单一二进制** — 下载、配置、运行
- **配置驱动** — 支持环境变量插值的 YAML
- **默认安全** — HMAC-SHA256 验证、密钥验证、输入清理
- **生产就绪** — 优雅关闭、部署锁定、失败钩子

## 功能特性

- **GitHub 和通用 Webhook** — HMAC-SHA256 或基于 Token 的验证
- **事件过滤** — 按 `push`、`release` 或两者触发
- **CI 状态检查** — 部署前等待 GitHub CI 通过
- **失败钩子** — 部署失败时运行 Shell 命令（Slack、邮件等）
- **部署状态 API** — `/status/{project}` 返回最近部署结果以及正在运行和等待中的部署
- **并发安全** — 每项目锁定、重复 SHA 检测
- **优雅关闭**：最多等待正在进行的部署 5 分钟，[systemd 下除外](docs/pages/production.md)

## 快速开始

```bash
# 安装
curl -L https://github.com/us/deploq/releases/latest/download/deploq-linux-amd64 -o deploq
chmod +x deploq && sudo mv deploq /usr/local/bin/

# 或通过 Go 安装
go install github.com/us/deploq/cmd/deploq@latest

# 生成配置并启动
deploq init          # 会输出设置项目密钥的 export 命令，请执行它
deploq validate
deploq serve
```

服务器需要 `git`，未设置 `deploy_command` 时还需要 `docker compose`。项目目录是一个 git 克隆，运行 deploq 的用户须能拉取其 `origin`。

## 配置

```yaml
listen: ":9090"

projects:
  backend:
    path: /home/deploy/backend
    branch: main
    secret: "${DEPLOQ_SECRET_BACKEND}"
    compose_file: docker-compose.prod.yml  # 默认: docker-compose.yml
    deploy_timeout: 15m                     # 默认: 15m
    trigger: [push]                         # push 和/或 release，默认: [push]
    require_status_checks: true             # 默认: false，需要 DEPLOQ_GITHUB_TOKEN
    required_check_names: [build, test]     # 必须通过的 GitHub check run 名称
    status_check_max_wait: 10m              # 默认: 5m
    on_failure: |
      curl -s -X POST "${SLACK_WEBHOOK}" -H 'Content-Type: application/json' \
        -d "{\"text\":\"部署失败: $DEPLOQ_PROJECT ($DEPLOQ_STEP)\"}"
```

加载配置时，`$VAR` 和 `${VAR}` 会替换为环境变量，因此密钥不必写入文件。需要普通的 `$` 时请写 `$$`。`DEPLOQ_PROJECT`、`DEPLOQ_SHA`、`DEPLOQ_STEP`、`DEPLOQ_ERROR` 和 `DEPLOQ_OUTPUT` 会保留给你的命令，由 deploq 提供。

使用 `deploy_command` 可运行自己的脚本，代替 `docker compose build` 和 `up -d`。全部设置见 [Configuration](docs/pages/configuration.md)。

使用 `require_status_checks` 时需设置 `DEPLOQ_GITHUB_TOKEN` 环境变量。

## API

| 端点 | 方法 | 说明 |
|------|------|------|
| `/webhook/{project}` | POST | 接收 Webhook，触发部署 |
| `/status/{project}` | GET | 最近部署结果（SHA、步骤、时间戳、错误），以及正在运行和等待中的部署 |
| `/health` | GET | 健康检查（`{"status":"ok"}`） |

## 部署流水线

```
收到 Webhook
  → 验证签名（GitHub 用 HMAC-SHA256，通用方式用 Token）
  → 检查事件类型过滤器（push/release/ping）
  → 检查分支过滤器（release 事件跳过）
  → 检查重复 SHA
  → 若正在部署：返回 202 "coalesced"，结束后若有新提交则部署最新的提交
  → 等待 CI 状态检查（如已启用）
  → git fetch origin <branch>
  → git reset --hard origin/<branch>（启用 CI 状态检查时为已检查的提交）
  → docker compose build
  → docker compose up -d（或以 deploy_command 代替两者）
  → 失败时：运行 on_failure 钩子（如已配置）
```

## Webhook 设置

### GitHub

1. 进入仓库 **Settings → Webhooks → Add webhook**
2. Payload URL：`https://deploy.example.com/webhook/my-app`
3. Content type：`application/json`
4. Secret：与 `DEPLOQ_SECRET_MY_APP` 相同
5. Events：选择 `push` 和/或 `Releases`（与 `trigger` 配置匹配）

### 通用 CI（GitHub Actions、GitLab 等）

```yaml
- run: |
    curl -X POST https://deploy.example.com/webhook/my-app \
      -H "X-Deploq-Token: ${{ secrets.DEPLOQ_TOKEN }}" \
      -H "Content-Type: application/json" \
      -d '{"ref":"${{ github.ref }}","sha":"${{ github.sha }}"}'
```

## CLI 命令

```
deploq serve              # 启动 Webhook 服务器
deploq deploy <project>   # 手动部署
deploq init               # 生成 deploq.yaml
deploq validate           # 验证配置
deploq version            # 打印版本
```

## 生产部署

<details>
<summary><strong>systemd</strong></summary>

```bash
sudo mkdir -p /etc/deploq

sudo tee /etc/deploq/deploq.yaml << 'EOF'
listen: ":9090"
projects:
  my-app:
    path: /home/deploy/my-app
    branch: main
    secret: "${DEPLOQ_SECRET_MY_APP}"
EOF

echo "DEPLOQ_SECRET_MY_APP=$(openssl rand -hex 20)" | sudo tee /etc/deploq/env
sudo chmod 600 /etc/deploq/env

sudo useradd --system --create-home --groups docker deploy
sudo mkdir -p /opt/deploq
sudo curl -fsSL https://raw.githubusercontent.com/us/deploq/main/scripts/deploq.service \
  -o /etc/systemd/system/deploq.service
sudo systemctl daemon-reload
sudo systemctl enable --now deploq
```

</details>

<details>
<summary><strong>Caddy 反向代理</strong></summary>

```
deploy.example.com {
    reverse_proxy localhost:9090
}
```

</details>

## 文档

完整文档请访问 [docs/](docs/)。

## 贡献

欢迎 PR。提交前请运行 `gofmt`、`go vet` 和 `go test ./...`。

## 许可证

MIT
