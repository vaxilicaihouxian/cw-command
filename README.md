# cw-command

基于 Hatchet 工作流的命令行工具，内置 coding worker 和 ducc worker，无需额外安装。

## 安装

```bash
go install github.com/vaxilicaihouxian/cw-command/cmd/cw@latest
```

安装后 `cw` 命令可用。确保 `$GOPATH/bin`（默认 `~/go/bin`）在 `PATH` 中。

## 快速开始

### 1. 初始化环境

```bash
cw init
```

自动检查依赖、CLI 工具、配置文件和环境变量。

### 2. 启动 Worker

```bash
cw up          # 启动 coding worker（使用 Claude Code CLI）
cw up ducc     # 启动 ducc worker（内部扩展，需显式配置 ducc CLI）
```

Worker 通过 pm2 管理，进程名格式为 `coding-worker-{目录名}` 或 `ducc-worker-{目录名}`。

### 3. 触发工作流

```bash
cw trigger                       # 交互选择工作流并触发
cw trigger "修复登录bug"          # 自动选择工作流，传入任务描述
cw trigger -d "重构API" -w ./src # 指定描述和工作目录
cw trigger --no-wait             # 异步触发，不等待完成
```

### 4. 查看状态

```bash
cw status
```

展示 pm2 进程状态和最近工作流运行记录。

### 5. 查看运行日志

```bash
cw logs <run-id>          # 查看历史日志
cw logs -f <run-id>       # 持续跟踪新日志
```

日志按执行顺序排列（prepare → execute → commit），`-f` 模式会持续轮询增量输出。

### 6. 停止 / 删除 Worker

```bash
cw stop              # 停止 coding worker
cw stop ducc         # 停止 ducc worker
cw stop notify       # 停止通知 worker
cw delete            # 删除 coding worker
cw delete ducc       # 删除 ducc worker
cw delete notify     # 删除通知 worker
```

### 7. Webhook 通知

```bash
cw notify
```

启动通知 worker，需设置 `NOTIFY_WEBHOOK_URL` 环境变量。

## 配置

配置文件位于 `~/.cw.json`，首次执行 `cw init` 会自动创建。

```json
{
  "hatchet-client-token": "",
  "cc_cli_path": "",
  "ducc_cli_path": "",
  "slots": 2
}
```

| 字段 | 说明 |
|------|------|
| `hatchet-client-token` | Hatchet 令牌，也可通过环境变量 `HATCHET_CLIENT_TOKEN` 设置 |
| `cc_cli_path` | Claude Code CLI 路径，默认 `claude`（即 PATH 中的 claude） |
| `ducc_cli_path` | Ducc CLI 路径，需显式配置 |
| `slots` | Worker 并发槽数，默认 2，可通过环境变量 `CODING_WORKER_SLOTS` 覆盖 |

CLI 路径优先级：环境变量 > 配置文件 > 默认值

| CLI | 环境变量 | 配置字段 | 默认值 |
|-----|---------|---------|--------|
| Claude Code | `CC_CLI_PATH` | `cc_cli_path` | `claude` |
| Ducc | `DUCC_CLI_PATH` | `ducc_cli_path` | 需显式配置（内部扩展） |

## 环境变量

以下变量需写入 `~/.zshrc` 或 `~/.bashrc`：

| 变量 | 必需 | 说明 |
|------|------|------|
| `HATCHET_CLIENT_TOKEN` | 是 | 与 Hatchet 交互（也可在 ~/.cw.json 配置） |
| `ANTHROPIC_AUTH_TOKEN` | 是 | Claude API Token |
| `ANTHROPIC_DEFAULT_HAIKU_MODEL` | 是 | Haiku 模型 ID |
| `ANTHROPIC_DEFAULT_OPUS_MODEL` | 是 | Opus 模型 ID |
| `ANTHROPIC_DEFAULT_SONNET_MODEL` | 是 | Sonnet 模型 ID |
| `ANTHROPIC_MODEL` | 是 | 默认模型 ID |
| `ANTHROPIC_BASE_URL` | 是 | API Base URL |
| `NOTIFY_WEBHOOK_URL` | 否 | Webhook 通知 |
| `CODING_WORKER_SLOTS` | 否 | Worker 并发槽数，覆盖配置文件 |

## 前置依赖

| 工具 | 安装方式 |
|------|---------|
| git | xcode-select --install |
| node / npm | brew install node |
| pm2 | npm install -g pm2 |
| claude | npm install -g @anthropic-ai/claude-code |

## 内置 Worker

`cw worker` 命令注册以下 Hatchet 工作流：

### coding-task-workflow

三步 DAG 工作流：

1. **prepare** — 创建 git worktree 隔离环境（5 分钟执行超时）
2. **execute** — 通过 CLI 驱动 Claude 执行任务（5 小时执行超时）
   - 支持 autopilot 模式：直接执行
   - 支持 ralplan 模式：先规划再执行
3. **commit** — 提交变更并清理 worktree（5 分钟执行超时）

## 命令一览

| 命令 | 说明 |
|------|------|
| `cw init` | 初始化环境，检查依赖和配置 |
| `cw up [ducc]` | 启动 worker |
| `cw stop [ducc\|notify]` | 停止 worker |
| `cw delete [ducc\|notify]` | 删除 worker 进程 |
| `cw trigger [ducc]` | 触发工作流任务 |
| `cw notify` | 启动 Webhook 通知 worker |
| `cw status` | 查看 worker 和工作流状态 |
| `cw logs [-f] <run-id>` | 查看工作流运行日志 |
| `cw worker [ducc]` | 以 worker 模式运行（通常由 pm2 调用） |
| `cw notify-worker` | 以通知 worker 模式运行（通常由 pm2 调用） |
