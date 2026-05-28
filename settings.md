# ~/.cw.json 配置项

| Key | 类型 | 用途 | 环境变量覆盖 |
|-----|------|------|-------------|
| `hatchet-client-token` | string | 与 Hatchet 交互的令牌 | `HATCHET_CLIENT_TOKEN` |
| `cc_cli_path` | string | Claude Code CLI 路径，默认 `claude` | `CC_CLI_PATH` |
| `ducc_cli_path` | string | Ducc CLI 路径，需显式配置 | `DUCC_CLI_PATH` |
| `slots` | int | Worker 并发槽数，默认 2 | `CODING_WORKER_SLOTS` |
| `hatchet_host` | string | Hatchet 服务地址（集群模式下用 VIP） | `HATCHET_HOST` |
| `hatchet_tls` | bool | 是否启用 TLS 连接 Hatchet | `HATCHET_TLS` |

`cw init` 创建默认配置时只写入 `hatchet-client-token`、`cc_cli_path`、`ducc_cli_path` 三个空值，其余未写入的 key 使用代码默认值。
