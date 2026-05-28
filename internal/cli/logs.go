package cli

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	hatchet "github.com/hatchet-dev/hatchet/sdks/go"
	"github.com/hatchet-dev/hatchet/pkg/client/rest"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/spf13/cobra"
)

var logsFollow bool

var logsCmd = &cobra.Command{
	Use:   "logs <run-id>",
	Short: "查看工作流运行的日志",
	Args:  cobra.ExactArgs(1),
	Run:   runLogs,
}

func init() {
	logsCmd.Flags().BoolVarP(&logsFollow, "follow", "f", false, "持续输出新日志（先获取历史，再增量追加）")
	rootCmd.AddCommand(logsCmd)
}

func runLogs(cmd *cobra.Command, args []string) {
	ensureHatchetToken()

	runID := args[0]
	c, err := newHatchedClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "连接 Hatchet 失败: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()

	details, err := c.Runs().Get(ctx, runID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "获取运行详情失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("  %s\n", infoLine("Workflow", details.Run.DisplayName))
	fmt.Printf("  %s\n", infoLine("Status", formatRunStatus(string(details.Run.Status))))
	fmt.Printf("  %s\n\n", infoLine("Created", details.Run.CreatedAt.Format("2006-01-02 15:04:05")))

	if logsFollow {
		followLogs(ctx, c, runID, details.Tasks)
	} else {
		printLogs(ctx, c, details.Tasks)
	}
}

func listAllLogs(ctx context.Context, c *hatchet.Client, taskUUID openapi_types.UUID) ([]rest.V1LogLine, error) {
	var allRows []rest.V1LogLine
	var since *time.Time

	for {
		opts := &rest.V1LogLineListParams{}
		if since != nil {
			opts.Since = since
		}
		logs, err := c.Logs().List(ctx, taskUUID, opts)
		if err != nil {
			return allRows, err
		}
		if logs.Rows == nil || len(*logs.Rows) == 0 {
			break
		}
		allRows = append(allRows, *logs.Rows...)
		if logs.Pagination == nil || logs.Pagination.NextPage == nil || *logs.Pagination.NextPage == 0 {
			break
		}
		lastRow := (*logs.Rows)[len(*logs.Rows)-1]
		nextSince := lastRow.CreatedAt.Add(time.Nanosecond)
		since = &nextSince
	}
	return allRows, nil
}

func printLogs(ctx context.Context, c *hatchet.Client, tasks []rest.V1TaskSummary) {
	sortedTasks := sortTasks(tasks)
	for _, task := range sortedTasks {
		taskUUID := task.TaskExternalId
		taskName := task.DisplayName
		taskStatus := string(task.Status)

		fmt.Printf("  %s %s\n", brand.Render("▸"), brand.Render(taskName)+" "+formatTaskStatus(taskStatus))

		rows, err := listAllLogs(ctx, c, taskUUID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  获取日志失败: %v\n", err)
			continue
		}

		if len(rows) == 0 {
			fmt.Println("    " + muted.Render("(无日志)"))
		} else {
			for _, line := range rows {
				level := ""
				if line.Level != nil {
					level = fmt.Sprintf("[%s] ", *line.Level)
				}
				ts := line.CreatedAt.Format("15:04:05")
				fmt.Printf("    %s %s%s\n", dim.Render(ts), dim.Render(level), line.Message)
			}
		}
		fmt.Println()
	}
}

func followLogs(ctx context.Context, c *hatchet.Client, runID string, tasks []rest.V1TaskSummary) {
	seen := make(map[string]int)    // taskID string -> 已读行数
	printed := make(map[string]bool) // taskID string -> 是否已打印 task header

	for {
		details, err := c.Runs().Get(ctx, runID)
		if err == nil {
			tasks = sortTasks(details.Tasks)
		}

		for _, task := range tasks {
			taskUUID := task.TaskExternalId
			taskIDKey := taskUUID.String()
			taskName := task.DisplayName
			taskStatus := string(task.Status)

			rows, err := listAllLogs(ctx, c, taskUUID)
			if err != nil || len(rows) == 0 {
				continue
			}

			prev := seen[taskIDKey]
			if len(rows) <= prev {
				continue
			}

			if !printed[taskIDKey] {
				fmt.Printf("  %s %s\n", brand.Render("▸"), brand.Render(taskName)+" "+formatTaskStatus(taskStatus))
				printed[taskIDKey] = true
			}

			for _, line := range rows[prev:] {
				level := ""
				if line.Level != nil {
					level = fmt.Sprintf("[%s] ", *line.Level)
				}
				ts := line.CreatedAt.Format("15:04:05")
				fmt.Printf("    %s %s%s\n", dim.Render(ts), dim.Render(level), line.Message)
			}
			seen[taskIDKey] = len(rows)
		}

		if details != nil {
			runStatus := string(details.Run.Status)
			if runStatus == "COMPLETED" || runStatus == "FAILED" || runStatus == "CANCELLED" {
				fmt.Printf("\n  %s\n", success.Render("✓ run completed"))
				return
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(1 * time.Second):
		}
	}
}

func sortTasks(tasks []rest.V1TaskSummary) []rest.V1TaskSummary {
	taskOrder := map[string]int{"prepare": 0, "execute": 1, "commit": 2}
	sorted := make([]rest.V1TaskSummary, len(tasks))
	copy(sorted, tasks)
	sort.Slice(sorted, func(i, j int) bool {
		iName := sorted[i].DisplayName
		jName := sorted[j].DisplayName
		iOrder, iOk := taskOrder[strings.SplitN(iName, "-", 2)[0]]
		jOrder, jOk := taskOrder[strings.SplitN(jName, "-", 2)[0]]
		if iOk && jOk {
			return iOrder < jOrder
		}
		if iOk {
			return true
		}
		if jOk {
			return false
		}
		return iName < jName
	})
	return sorted
}

func formatRunStatus(status string) string {
	switch status {
	case "COMPLETED":
		return success.Render(status)
	case "FAILED":
		return danger.Render(status)
	case "CANCELLED":
		return warning.Render(status)
	case "RUNNING":
		return highlight.Render(status)
	default:
		return dim.Render(status)
	}
}

func formatTaskStatus(status string) string {
	switch status {
	case "COMPLETED":
		return success.Render("[COMPLETED]")
	case "FAILED":
		return danger.Render("[FAILED]")
	case "CANCELLED":
		return warning.Render("[CANCELLED]")
	case "RUNNING":
		return highlight.Render("[RUNNING]")
	default:
		return dim.Render("[" + status + "]")
	}
}
