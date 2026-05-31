package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

var upCmd = &cobra.Command{
	Use:     "up [ducc]",
	Short:   "启动 worker",
	Aliases: []string{"start"},
	Run:     runUp,
}

var upSlots int
var upTimeout int
var upRetry int

func init() {
	upCmd.Flags().IntVarP(&upSlots, "slots", "s", 0, "Worker 并发槽数（默认 2）")
	upCmd.Flags().IntVarP(&upTimeout, "timeout", "t", 0, "无消息超时时间（分钟，默认 5）")
	upCmd.Flags().IntVarP(&upRetry, "retry", "r", 0, "超时重试次数（默认 3）")
	rootCmd.AddCommand(upCmd)
}

func runUp(cmd *cobra.Command, args []string) {
	ensureHatchetToken()
	ducc := isDucc(args)

	// 1. 检查 git 项目目录
	if err := checkGitDir(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}

	// 2. 检查环境变量
	missing := false
	if getHatchetToken() == "" {
		fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render("HATCHET_CLIENT_TOKEN")+dim.Render(" (可通过环境变量或 ~/.cw.json 配置)"))
		missing = true
	} else {
		fmt.Printf("  %s %s\n", tagOK(), success.Render("HATCHET_CLIENT_TOKEN"))
	}

	var envs []string
	if !ducc {
		envs = []string{
			"ANTHROPIC_DEFAULT_HAIKU_MODEL",
			"ANTHROPIC_DEFAULT_OPUS_MODEL",
			"ANTHROPIC_DEFAULT_SONNET_MODEL",
			"ANTHROPIC_MODEL",
			"ANTHROPIC_AUTH_TOKEN",
			"ANTHROPIC_BASE_URL",
		}
	}

	for _, name := range envs {
		val := os.Getenv(name)
		if val == "" {
			fmt.Printf("  %s %s\n", tagFail(), danger.Render(name)+dim.Render(" (必需)"))
			missing = true
		} else {
			fmt.Printf("  %s %s\n", tagOK(), success.Render(name))
		}
	}
	if missing {
		fmt.Fprintln(os.Stderr, "\n  "+warning.Render("存在未设置的环境变量，请设置后重试"))
		os.Exit(1)
	}

	// 3. 检查 CLI
	cliPath := getCCCliPath()
	pm2Prefix := "coding-worker"
	if ducc {
		cliPath = getDuccCliPath()
		pm2Prefix = "ducc-worker"
	}

	if _, err := exec.LookPath(cliPath); err != nil {
		fmt.Fprintf(os.Stderr, "  %s %s: %s\n", tagFail(), danger.Render("CLI"), dim.Render(cliPath))
		os.Exit(1)
	}
	fmt.Printf("  %s %s: %s\n", tagFound(), success.Render("CLI"), valueStyle.Render(cliPath))

	// 4. 启动 worker
	pm2Name := getPM2Name(pm2Prefix)
	cwBin := getCwBinary()

	workerArgs := []string{"worker"}
	if ducc {
		workerArgs = append(workerArgs, "ducc")
	}
	if upSlots > 0 {
		workerArgs = append(workerArgs, "--slots", fmt.Sprintf("%d", upSlots))
	}
	if upTimeout > 0 {
		workerArgs = append(workerArgs, "--timeout", fmt.Sprintf("%d", upTimeout))
	}
	if upRetry > 0 {
		workerArgs = append(workerArgs, "--retry", fmt.Sprintf("%d", upRetry))
	}

	fmt.Printf("  %s %s\n", highlight.Render("⟳"), fmt.Sprintf("正在启动 worker (%s, slots: %d)...", brand.Render(pm2Name), resolveSlots()))
	pm2Args := []string{"start", cwBin, "--name", pm2Name, "--"}
	pm2Args = append(pm2Args, workerArgs...)

	c := exec.Command("pm2", pm2Args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render("启动 worker 失败")+fmt.Sprintf(": %v", err))
		os.Exit(1)
	}

	fmt.Println()
	c = exec.Command("pm2", "status")
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Run()
}

func checkGitDir() error {
	if _, err := os.Stat(".git"); os.IsNotExist(err) {
		return fmt.Errorf(danger.Render("当前目录不是 git 项目目录。可执行 git init 初始化"))
	}
	out, err := exec.Command("git", "status", "--porcelain").Output()
	if err != nil {
		return fmt.Errorf("%s", danger.Render(fmt.Sprintf("执行 git status 失败: %v", err)))
	}
	if len(out) > 0 {
		fmt.Printf("  %s %s\n", tagWarn(), warning.Render("工作空间不是干净的，建议执行 git add . && git commit"))
	}
	return nil
}
