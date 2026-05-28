package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	hatchet "github.com/hatchet-dev/hatchet/sdks/go"
	"github.com/spf13/cobra"
)

var notifyWorkerCmd = &cobra.Command{
	Use:   "notify-worker",
	Short: "以通知 worker 模式运行（监听工作流完成事件，发送 Webhook 通知）",
	Run:   runNotifyWorker,
}

func init() {
	rootCmd.AddCommand(notifyWorkerCmd)
}

func runNotifyWorker(cmd *cobra.Command, args []string) {
	ensureHatchetToken()

	webhookURL := getWebhookURL()
	if webhookURL == "" {
		fmt.Fprintf(os.Stderr, "  %s %s\n", tagFail(), danger.Render("未设置 NOTIFY_WEBHOOK_URL")+dim.Render("，请在 ~/.cw.json 或环境变量中配置"))
		os.Exit(1)
	}

	notifyName := generateNotifyName()
	codingWorkflowName := generateWorkflowName()
	eventName := finishEventName(codingWorkflowName)

	fmt.Printf("  %s %s\n", highlight.Render("⟳"), infoLine("启动通知 worker", ""))
	fmt.Printf("  %s\n", infoLine("Notify worker name", notifyName))
	fmt.Printf("  %s\n", infoLine("Notify workflow name", notifyName))
	fmt.Printf("  %s\n", infoLine("Listening for event", eventName))

	client, err := newHatchedClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建 Hatchet client 失败: %v\n", err)
		os.Exit(1)
	}

	notifyWorkflow := client.NewWorkflow(notifyName,
		hatchet.WithWorkflowEvents(eventName),
	)

	notifyWorkflow.NewTask("send-webhook-notify", func(ctx hatchet.Context, input finishEventPayload) (map[string]interface{}, error) {
		webhookURL := getWebhookURL()

		header := fmt.Sprintf(
			"# Coding Task Completed\n\n| Field | Value |\n|----|----|\n| Run ID | %s |\n| Workflow | %s |\n| Status | %s |\n| Branch | %s |\n| Committed | %s |\n| Timestamp | %s |",
			input.RunID, input.WorkflowName, input.Status,
			optionalStr(input.Branch), optionalBoolStr(input.Committed),
			input.Timestamp,
		)

		const maxLen = 2000
		budget := maxLen - len(header) - 40
		outputBudget := budget * 85 / 100
		promptBudget := budget - outputBudget

		content := header + "\n\n## Prompt\n" + truncStr(input.Prompt, promptBudget) +
			"\n\n## Output\n\n" + truncStr(input.CodingOutput, outputBudget) + "\n"

		payload := map[string]interface{}{
			"message": map[string]interface{}{
				"header": map[string]interface{}{
					"eventType":    eventName,
					"runId":        input.RunID,
					"workflowName": input.WorkflowName,
					"status":       input.Status,
					"timestamp":    input.Timestamp,
				},
				"body": []map[string]interface{}{
					{"type": "MD", "content": content},
				},
			},
		}

		if err := sendWebhookNotification(webhookURL, payload); err != nil {
			ctx.Log("[Webhook] send failed: " + err.Error())
			return map[string]interface{}{"status": "failed", "error": err.Error()}, nil
		}

		ctx.Log("[Webhook] sent successfully")
		return map[string]interface{}{"status": "sent"}, nil
	})

	w, err := client.NewWorker(notifyName, hatchet.WithWorkflows(notifyWorkflow))
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建通知 worker 失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("  %s %s\n", tagOK(), infoLine("webhook-notify-worker connected", fmt.Sprintf("\"%s\"", notifyName)))
	fmt.Println("  " + muted.Render("Waiting for finish events..."))

	if err := w.StartBlocking(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "通知 worker 启动失败: %v\n", err)
		os.Exit(1)
	}
}

type finishEventPayload struct {
	RunID        string `json:"runId"`
	WorkflowName string `json:"workflowName"`
	Prompt       string `json:"prompt"`
	CodingOutput string `json:"codingOutput"`
	Status       string `json:"status"`
	Branch       string `json:"branch,omitempty"`
	Committed    *bool  `json:"committed,omitempty"`
	Timestamp    string `json:"timestamp"`
}

func finishEventName(workflowName string) string {
	return workflowName + ".finish"
}

func emitFinishEvent(hatchetClient *hatchet.Client, workflowName string, payload finishEventPayload) error {
	if payload.Timestamp == "" {
		payload.Timestamp = time.Now().Format(time.RFC3339)
	}
	event := finishEventName(workflowName)
	return hatchetClient.Events().Push(context.Background(), event, payload)
}

func sendWebhookNotification(webhookURL string, payload interface{}) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化通知内容失败: %w", err)
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("通知接口返回状态码: %d", resp.StatusCode)
	}

	return nil
}

func optionalStr(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func optionalBoolStr(b *bool) string {
	if b == nil {
		return "-"
	}
	if *b {
		return "true"
	}
	return "false"
}

func truncStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
