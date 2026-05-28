package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "初始化环境，检查依赖和配置",
	Run:   runInit,
}

func init() {
	rootCmd.AddCommand(initCmd)
}

func runInit(cmd *cobra.Command, args []string) {
	var todos []string
	home := getConfigDir()
	cfgPath := home + "/.cw.json"

	// ── 1. 基础工具 ──
	sectionHeader("1. 基础工具")
	checkTool("git", "xcode-select --install", &todos)
	checkTool("node", "brew install node  或  https://nodejs.org", &todos)
	checkTool("npm", "随 Node.js 安装", &todos)
	checkTool("pm2", "npm install -g pm2", &todos)

	// ── 2. CLI 工具 ──
	sectionHeader("2. CLI 工具")
	cliPath := getCCCliPath()
	if cliPath == "claude" {
		if _, err := exec.LookPath("claude"); err != nil {
			fmt.Printf("  %s %s — %s\n", tagFail(), danger.Render("claude"), dim.Render("npm install -g @anthropic-ai/claude-code"))
			todos = append(todos, "安装 claude CLI: npm install -g @anthropic-ai/claude-code")
		} else {
			fmt.Printf("  %s %s\n", tagOK(), success.Render("claude"))
		}
	} else {
		if _, err := os.Stat(cliPath); os.IsNotExist(err) {
			fmt.Printf("  %s %s: %s\n", tagMiss(), danger.Render("cc_cli_path"), dim.Render(cliPath))
			todos = append(todos, "配置 cc_cli_path 指向有效的 Claude CLI")
		} else {
			fmt.Printf("  %s %s: %s\n", tagFound(), success.Render("cc_cli_path"), valueStyle.Render(cliPath))
		}
	}

	duccPath := getDuccCliPath()
	if _, err := os.Stat(duccPath); os.IsNotExist(err) {
		fmt.Printf("  %s %s: %s %s\n", tagMiss(), danger.Render("ducc"), dim.Render(duccPath), dim.Render("(cw up ducc 需要此工具)"))
	} else {
		fmt.Printf("  %s %s: %s\n", tagFound(), success.Render("ducc"), valueStyle.Render(duccPath))
	}

	// ── 3. 配置文件 ──
	sectionHeader("3. 配置文件")
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		fmt.Printf("  %s %s\n", tagWarn(), warning.Render("配置文件 ~/.cw.json 不存在，正在创建默认配置..."))
		defaultCfg := `{"hatchet-client-token": "", "cc_cli_path": "", "ducc_cli_path": "", "notify_webhook_url": "", "slots": 2}`
		if err := os.WriteFile(cfgPath, []byte(defaultCfg), 0644); err != nil {
			fmt.Fprintln(os.Stderr, danger.Render("  创建配置文件失败:"), err)
		} else {
			fmt.Printf("  %s %s\n", tagOK(), infoLine("已创建", cfgPath))
		}
	} else {
		fmt.Printf("  %s %s\n", tagOK(), infoLine("配置文件", cfgPath))
	}

	viper.SetConfigFile(cfgPath)
	viper.ReadInConfig()

	token := getHatchetToken()
	if token == "" {
		fmt.Printf("  %s %s\n", tagFail(), danger.Render("hatchet-client-token")+dim.Render("（在 ~/.cw.json 中配置或设置 HATCHET_CLIENT_TOKEN 环境变量）"))
		todos = append(todos, "在 ~/.cw.json 中填写 hatchet-client-token，或设置环境变量 HATCHET_CLIENT_TOKEN")
	} else {
		fmt.Printf("  %s %s\n", tagOK(), success.Render("hatchet-client-token"))
	}

	// ── 4. 环境变量 ──
	sectionHeader("4. 环境变量")
	fmt.Println("  " + muted.Render("以下环境变量为 cw up 启动 worker 所必需，请写入 ~/.zshrc 或 ~/.bashrc："))
	fmt.Println()

	envs := []struct {
		name string
		req  bool
		desc string
	}{
		{"HATCHET_CLIENT_TOKEN", false, "与 Hatchet 交互（也可在 ~/.cw.json 中配置）"},
		{"ANTHROPIC_AUTH_TOKEN", true, "Claude API Token"},
		{"ANTHROPIC_DEFAULT_HAIKU_MODEL", true, "Haiku 模型 ID"},
		{"ANTHROPIC_DEFAULT_OPUS_MODEL", true, "Opus 模型 ID"},
		{"ANTHROPIC_DEFAULT_SONNET_MODEL", true, "Sonnet 模型 ID"},
		{"ANTHROPIC_MODEL", true, "默认模型 ID"},
		{"ANTHROPIC_BASE_URL", true, "API Base URL"},
		{"NOTIFY_WEBHOOK_URL", false, "Webhook 通知"},
	}

	for _, e := range envs {
		val := os.Getenv(e.name)
		if e.name == "HATCHET_CLIENT_TOKEN" {
			if val != "" || token != "" {
				fmt.Printf("  %s %s\n", tagOK(), infoLine(e.name, e.desc))
			} else {
				fmt.Printf("  %s %s\n", tagFail(), danger.Render(e.name)+dim.Render(" — "+e.desc+" (必需)"))
			}
			continue
		}
		if val == "" {
			tag := dim.Render(" (可选)")
			if e.req {
				tag = danger.Render(" (必需)")
			}
			fmt.Printf("  %s %s\n", tagFail(), danger.Render(e.name)+dim.Render(" — "+e.desc)+tag)
		} else {
			fmt.Printf("  %s %s\n", tagOK(), infoLine(e.name, e.desc))
		}
	}

	// ── 5. 汇总 ──
	fmt.Println()
	sepLine := strings.Repeat("━", 50)
	fmt.Println(brand.Render(sepLine))
	if len(todos) == 0 {
		fmt.Printf("  %s %s\n", tagOK(), success.Render("所有依赖已就绪！可以执行 cw up 启动 worker"))
	} else {
		fmt.Printf("  %s %s\n", tagWarn(), warning.Render("还需要手动完成以下操作："))
		for i, t := range todos {
			fmt.Printf("  %s %d. %s\n", listItemStyle.Render("›"), i+1, valueStyle.Render(t))
		}
		fmt.Println()
		fmt.Println("  " + dim.Render("完成后重新执行 cw init 验证"))
	}
}

func checkTool(name, installHint string, todos *[]string) {
	if _, err := exec.LookPath(name); err != nil {
		fmt.Printf("  %s %s — %s\n", tagFail(), danger.Render(name), dim.Render("安装方式: "+installHint))
		*todos = append(*todos, fmt.Sprintf("安装 %s: %s", name, installHint))
	} else {
		fmt.Printf("  %s %s\n", tagOK(), success.Render(name))
	}
}
