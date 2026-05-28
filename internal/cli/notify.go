package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

var notifyCmd = &cobra.Command{
	Use:   "notify",
	Short: "启动 Webhook 通知 worker",
	Run:   runNotify,
}

func init() {
	rootCmd.AddCommand(notifyCmd)
}

func getNotifyPM2Name() string {
	return getPM2Name("notify-coding-worker")
}

func runNotify(cmd *cobra.Command, args []string) {
	ensureHatchetToken()

	if getWebhookURL() == "" {
		fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render("未设置 NOTIFY_WEBHOOK_URL")+dim.Render("，请在 ~/.cw.json 或环境变量中配置"))
		os.Exit(1)
	}

	pm2Name := getNotifyPM2Name()
	cwBin := getCwBinary()

	fmt.Printf("  %s %s\n", highlight.Render("⟳"), infoLine("正在启动通知 worker", pm2Name))
	c := exec.Command("pm2", "start", cwBin, "--name", pm2Name, "--", "notify-worker")
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render(fmt.Sprintf("启动通知 worker 失败: %v", err)))
		os.Exit(1)
	}

	fmt.Println()
	c = exec.Command("pm2", "status")
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Run()
}
