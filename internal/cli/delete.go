package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

var deleteCmd = &cobra.Command{
	Use:   "delete [ducc]",
	Short: "删除 worker 进程",
	Run:   runDelete,
}

func init() {
	rootCmd.AddCommand(deleteCmd)
}

func runDelete(cmd *cobra.Command, args []string) {
	pm2Name := resolvePM2Name(args, "delete")
	fmt.Printf("  %s %s\n", highlight.Render("✕"), infoLine("正在删除", pm2Name))
	c := exec.Command("pm2", "delete", pm2Name)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render(fmt.Sprintf("删除 %s 失败: %v", pm2Name, err)))
	}
}
