package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

var stopCmd = &cobra.Command{
	Use:   "stop [ducc]",
	Short: "停止 worker",
	Run:   runStop,
}

func init() {
	rootCmd.AddCommand(stopCmd)
}

func runStop(cmd *cobra.Command, args []string) {
	pm2Name := resolvePM2Name(args, "stop")
	fmt.Printf("  %s %s\n", highlight.Render("⟳"), infoLine("正在停止", pm2Name))
	c := exec.Command("pm2", "stop", pm2Name)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render(fmt.Sprintf("停止 %s 失败: %v", pm2Name, err)))
	}
}

func resolvePM2Name(args []string, action string) string {
	if len(args) > 0 && args[0] == "notify" {
		return getNotifyPM2Name()
	}
	pm2Prefix := "coding-worker"
	if isDucc(args) {
		pm2Prefix = "ducc-worker"
	}
	return getPM2Name(pm2Prefix)
}
