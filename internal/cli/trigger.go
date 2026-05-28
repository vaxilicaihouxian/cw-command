package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	hatchet "github.com/hatchet-dev/hatchet/sdks/go"
	"github.com/spf13/cobra"
)

var (
	triggerWait     bool
	triggerDesc     string
	triggerWorkDir  string
)

var triggerCmd = &cobra.Command{
	Use:   "trigger [workflow] [description]",
	Short: "触发工作流任务",
	Run:   runTrigger,
}

func init() {
	triggerCmd.Flags().BoolVar(&triggerWait, "wait", false, "触发后等待结果（默认不等待）")
	triggerCmd.Flags().StringVarP(&triggerDesc, "description", "d", "", "任务描述")
	triggerCmd.Flags().StringVarP(&triggerWorkDir, "work-dir", "w", "", "Claude Code 工作目录")

	rootCmd.AddCommand(triggerCmd)
}

func runTrigger(cmd *cobra.Command, args []string) {
	ensureHatchetToken()

	client, err := newHatchedClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建 Hatchet client 失败: %v\n", err)
		os.Exit(1)
	}

	// 获取已注册的 coding-worker-* 工作流
	workflows, err := listCodingWorkflows(client)
	if err != nil {
		fmt.Fprintf(os.Stderr, "获取工作流列表失败: %v\n", err)
		os.Exit(1)
	}

	if len(workflows) == 0 {
		fmt.Fprintln(os.Stderr, "没有已注册的 coding-worker-* 工作流，请先启动 worker: cw up")
		os.Exit(1)
	}

	var workflowName, description string

	switch len(args) {
	case 0:
		// 无位置参数：fuzzy finder 选择或自动选择
		workflowName = runFuzzyFinder(workflows)
		description = resolveDescription(description, triggerDesc)

	case 1:
		// 单参数：可能是 workflow 名或 description
		if contains(workflows, args[0]) {
			// 匹配到工作流名
			workflowName = args[0]
			description = resolveDescription("", triggerDesc)
		} else if len(workflows) == 1 {
			// 不匹配工作流名，但只有1个工作流 → 自动选，参数当 description
			workflowName = workflows[0]
			description = args[0]
			fmt.Printf("  %s %s\n", tagOK(), infoLine("自动选择工作流", workflowName))
		} else {
			// 多个工作流，参数当 description，需交互选择
			fmt.Printf("  %s %s\n", tagMiss(), danger.Render(fmt.Sprintf("\"%s\" 不匹配任何工作流，作为任务描述处理", args[0])))
			description = args[0]
			workflowName = runFuzzyFinder(workflows)
		}

	default:
		// 两个及以上参数：workflow + 描述
		workflowName = args[0]
		if !contains(workflows, workflowName) {
			fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render("未知工作流: "+workflowName)+dim.Render(fmt.Sprintf("\n  可用: %v", workflows)))
			os.Exit(1)
		}
		description = args[1]
	}

	if triggerDesc != "" {
		description = triggerDesc
	}
	if description == "" {
		fmt.Fprintln(os.Stderr, "任务描述不能为空")
		os.Exit(1)
	}

	input := taskInput{
		Description: description,
	}
	if triggerWorkDir != "" {
		input.WorkDir = triggerWorkDir
	}

	fmt.Printf("  %s %s\n", highlight.Render("⟳"), infoLine("触发工作流", workflowName))
	fmt.Printf("  %s %s\n", highlight.Render("→"), infoLine("任务描述", description))

	ref, err := client.RunNoWait(context.Background(), workflowName, input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "触发工作流失败: %v\n", err)
		os.Exit(1)
	}

	runID := ref.RunId
	fmt.Printf("  %s %s\n", tagOK(), infoLine("已触发", fmt.Sprintf("runId=%s", runID)))

	if !triggerWait {
		return
	}

	// 流式输出日志
	fmt.Println("  " + muted.Render("流式日志..."))
	stream := client.Runs().SubscribeToStream(context.Background(), runID)
	hasStream := false
	for chunk := range stream {
		hasStream = true
		fmt.Print(chunk)
	}

	// 如果流式不可用，回退轮询
	if !hasStream {
		pollRunStatus(client, runID)
	}
}


func resolveDescription(positionalDesc, flagDesc string) string {
	if flagDesc != "" {
		return flagDesc
	}
	if positionalDesc != "" {
		return positionalDesc
	}
	fmt.Print("  " + labelStyle.Render("输入任务描述: "))
	scanner := bufio.NewScanner(os.Stdin)
	if scanner.Scan() {
		return scanner.Text()
	}
	return ""
}

func listCodingWorkflows(client *hatchet.Client) ([]string, error) {
	list, err := client.Workflows().List(context.Background(), nil)
	if err != nil {
		return nil, err
	}

	var names []string
	if list.Rows != nil {
		for _, w := range *list.Rows {
			if strings.HasPrefix(w.Name, workflowPrefix) {
				names = append(names, w.Name)
			}
		}
	}
	return names, nil
}

func pollRunStatus(client *hatchet.Client, runID string) {
	var lastStatus string
	for i := 0; i < 360; i++ {
		time.Sleep(5 * time.Second)
		run, err := client.Runs().Get(context.Background(), runID)
		if err != nil {
			continue
		}
		status := string(run.Run.Status)
		if len(run.Tasks) > 0 {
			status = string(run.Tasks[0].Status)
		}
		if status != lastStatus {
			fmt.Printf("  %s %s\n", dim.Render("["+time.Now().Format(time.RFC3339)+"]"), infoLine("status", formatRunStatus(status)))
			lastStatus = status
		}
		if status == "COMPLETED" || status == "FAILED" || status == "CANCELLED" {
			break
		}
	}
}

func contains(slice []string, s string) bool {
	for _, item := range slice {
		if item == s {
			return true
		}
	}
	return false
}
