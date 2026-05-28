package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/hatchet-dev/hatchet/pkg/client/rest"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "展示 worker 和工作流执行状态",
	Run:   runStatus,
}

func init() {
	rootCmd.AddCommand(statusCmd)
}

func runStatus(cmd *cobra.Command, args []string) {
	ensureHatchetToken()

	// 1. 展示 pm2 进程状态
	sectionHeader("PM2 进程状态")
	c := exec.Command("pm2", "status")
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Run()

	// 2. 展示最近运行
	sectionHeader("最近工作流运行")
	showRecentRuns()
}

func showRecentRuns() {
	c, err := newHatchedClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接 Hatchet 失败: %v\n", err)
		return
	}

	since := time.Now().Add(-24 * time.Hour)
	limit := int64(20)

	runs, err := c.Runs().List(context.Background(), rest.V1WorkflowRunListParams{
		Since: since,
		Limit: &limit,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "查询工作流运行失败: %v\n", err)
		return
	}

	if len(runs.Rows) == 0 {
		fmt.Println("  " + muted.Render("最近 24 小时内无工作流运行"))
		return
	}

	headerFmt := brand.Bold(true)
	sepFmt := dim

	fmt.Printf("  %s\n", headerFmt.Render(fmt.Sprintf("%-36s %-40s %-12s %-20s", "Run ID", "Workflow", "Status", "Created At")))
	fmt.Printf("  %s\n", sepFmt.Render(strings.Repeat("-", 110)))
	for i := range runs.Rows {
		r := runs.Rows[i]
		runID := r.Metadata.Id
		workflowName := ""
		if r.WorkflowName != nil {
			workflowName = *r.WorkflowName
		}
		status := string(r.Status)
		createdAt := r.CreatedAt.Format("01-02 15:04:05")

		var statusDisplay string
		switch status {
		case "COMPLETED":
			statusDisplay = success.Render("COMPLETED")
		case "FAILED":
			statusDisplay = danger.Render("FAILED")
		case "CANCELLED":
			statusDisplay = warning.Render("CANCELLED")
		case "RUNNING":
			statusDisplay = highlight.Render("RUNNING")
		default:
			statusDisplay = dim.Render(status)
		}

		fmt.Printf("  %-36s %-40s %-12s %-20s\n", dim.Render(runID), valueStyle.Render(workflowName), statusDisplay, createdAt)
	}
}
