package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	claudecode "github.com/severity1/claude-agent-sdk-go"
	hatchet "github.com/hatchet-dev/hatchet/sdks/go"
	"github.com/hatchet-dev/hatchet/pkg/client/types"
	"github.com/spf13/cobra"
)

var workerCmd = &cobra.Command{
	Use:   "worker [ducc]",
	Short: "以 worker 模式运行（注册 Hatchet 工作流）",
	Run:   runWorker,
}

var workerSlots int
var workerTimeout int
var workerRetry int

func init() {
	workerCmd.Flags().IntVarP(&workerSlots, "slots", "s", 0, "Worker 并发槽数（默认 2）")
	workerCmd.Flags().IntVarP(&workerTimeout, "timeout", "t", 0, "无消息超时时间（分钟，默认 5）")
	workerCmd.Flags().IntVarP(&workerRetry, "retry", "r", 0, "超时重试次数（默认 3）")
	rootCmd.AddCommand(workerCmd)
}

func runWorker(cmd *cobra.Command, args []string) {
	ensureHatchetToken()
	ducc := isDucc(args)

	cliPath := getCCCliPath()
	if ducc {
		cliPath = getDuccCliPath()
	}

	workerName := generateWorkerName()
	workflowName := generateWorkflowName()

	fmt.Printf("  %s %s\n", highlight.Render("⟳"), infoLine("启动 worker", fmt.Sprintf("cli: %s", cliPath)))
	fmt.Printf("  %s\n", infoLine("Worker name", workerName))
	fmt.Printf("  %s\n", infoLine("Workflow name", workflowName))
	fmt.Printf("  %s\n", infoLine("DEBUG_MODE", os.Getenv("DEBUG_MODE")))
	fmt.Printf("  %s\n", infoLine("Timeout", fmt.Sprintf("%d min", resolveTimeout())))
	fmt.Printf("  %s\n", infoLine("Retry", fmt.Sprintf("%d", resolveRetry())))

	client, err := newHatchedClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建 Hatchet client 失败: %v\n", err)
		os.Exit(1)
	}

	// 注册 coding-task-workflow: prepare → execute → commit
	// 和 coding-worker TS 实现一致，worker 名 = workflow 名
	codingWorkflow := client.NewWorkflow(workflowName, hatchet.WithWorkflowStickyStrategy(types.StickyStrategy_HARD))

	prepareTask := codingWorkflow.NewTask("prepare", func(ctx hatchet.Context, input taskInput) (prepareOutput, error) {
		return doPrepare(ctx, input)
	}, hatchet.WithExecutionTimeout(5*time.Minute), hatchet.WithScheduleTimeout(10*time.Hour))

	executeTask := codingWorkflow.NewTask("execute", func(ctx hatchet.Context, input taskInput) (executeOutput, error) {
		return doExecute(ctx, input, cliPath)
	}, hatchet.WithParents(prepareTask), hatchet.WithExecutionTimeout(300*time.Minute), hatchet.WithScheduleTimeout(10*time.Hour))

	codingWorkflow.NewTask("commit", func(ctx hatchet.Context, input taskInput) (commitOutput, error) {
		return doCommit(ctx, input, client, workflowName)
	}, hatchet.WithParents(executeTask), hatchet.WithExecutionTimeout(5*time.Minute), hatchet.WithScheduleTimeout(10*time.Hour))

	// 创建 worker 并注册工作流
	slots := resolveWorkerSlots()
	w, err := client.NewWorker(workerName, hatchet.WithWorkflows(codingWorkflow), hatchet.WithSlots(slots))
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建 worker 失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("  %s %s\n", tagOK(), infoLine("coding-worker connected", fmt.Sprintf("\"%s\" (slots: %d)", workerName, slots)))
	fmt.Printf("  %s\n", infoLine("Workflow", workflowName))
	fmt.Println("  " + muted.Render("Waiting for tasks..."))

	if err := w.StartBlocking(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "worker 启动失败: %v\n", err)
		os.Exit(1)
	}
}

type taskInput struct {
	Description string `json:"description"`
	WorkDir     string `json:"workDir,omitempty"`
}

type prepareOutput struct {
	WorkDir      string `json:"workDir"`
	Branch       string `json:"branch"`
	IsWorktree   bool   `json:"isWorktree"`
	BaseCommitID string `json:"baseCommitId,omitempty"`
}

type executeOutput struct {
	WorkDir       string      `json:"workDir"`
	Mode          string      `json:"mode"`
	Result        string      `json:"result"`
	LastClaudeMsg string      `json:"lastClaudeMsg"`
	Steps         []stepEntry `json:"steps"`
	SessionID     string      `json:"sessionId,omitempty"`
	Model         string      `json:"model,omitempty"`
	// ralplan mode only
	Plan      string      `json:"plan,omitempty"`
	PlanSteps []stepEntry `json:"planSteps,omitempty"`
}

type commitOutput struct {
	Committed bool   `json:"committed"`
	Branch    string `json:"branch,omitempty"`
	WorkDir   string `json:"workDir"`
	Result    string `json:"result,omitempty"`
}

func doPrepare(ctx hatchet.Context, input taskInput) (prepareOutput, error) {
	baseDir := input.WorkDir
	if baseDir == "" {
		baseDir, _ = os.Getwd()
	}

	ctx.Log("[Prepare] baseDir=" + baseDir)

	if _, err := os.Stat(filepath.Join(baseDir, ".git")); os.IsNotExist(err) {
		ctx.Log("[Prepare] not a git repo, skipping worktree isolation")
		return prepareOutput{WorkDir: baseDir, IsWorktree: false}, nil
	}

	// 记录当前 HEAD commit ID（用于后续判断 execute 阶段是否已 commit）
	headCmd := exec.Command("git", "rev-parse", "HEAD")
	headCmd.Dir = baseDir
	headOut, _ := headCmd.Output()
	baseCommitID := strings.TrimSpace(string(headOut))

	branch := fmt.Sprintf("coding-%d-%s", time.Now().Unix(), randomSuffix())
	worktreeDir := filepath.Join(baseDir, ".worktrees", branch)

	if err := os.MkdirAll(filepath.Dir(worktreeDir), 0755); err != nil {
		return prepareOutput{}, fmt.Errorf("创建 worktree 目录失败: %w", err)
	}

	cmd := exec.Command("git", "worktree", "add", "-b", branch, worktreeDir, "HEAD")
	cmd.Dir = baseDir
	if out, err := cmd.CombinedOutput(); err != nil {
		return prepareOutput{}, fmt.Errorf("创建 worktree 失败: %s: %w", string(out), err)
	}

	gitignore := filepath.Join(baseDir, ".gitignore")
	content, _ := os.ReadFile(gitignore)
	if !strings.Contains(string(content), ".worktrees") {
		prefix := "\n"
		if len(content) == 0 || content[len(content)-1] == '\n' {
			prefix = ""
		}
		if f, err := os.OpenFile(gitignore, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); err == nil {
			f.WriteString(prefix + ".worktrees\n")
			f.Close()
		}
	}

	ctx.Log("[Prepare] worktree created: branch=" + branch + ", baseCommit=" + baseCommitID)
	return prepareOutput{WorkDir: worktreeDir, Branch: branch, IsWorktree: true, BaseCommitID: baseCommitID}, nil
}

func doExecute(ctx hatchet.Context, input taskInput, cliPath string) (executeOutput, error) {
	var prep prepareOutput
	if err := ctx.StepOutput("prepare", &prep); err == nil && prep.WorkDir != "" {
	} else {
		prep.WorkDir = input.WorkDir
		if prep.WorkDir == "" {
			prep.WorkDir, _ = os.Getwd()
		}
	}

	mode, task := parseMode(input.Description)

	ctx.Log("[Execute] mode=" + mode + ", workDir=" + prep.WorkDir)

	if mode == "autopilot" {
		result, err := runClaudeWithWatchdog(cliPath, prep.WorkDir, "/autopilot "+task, ctx)
		if err != nil {
			ctx.Log("[Execute] autopilot failed: " + err.Error())
			return executeOutput{}, err
		}
		return executeOutput{WorkDir: prep.WorkDir, Mode: "autopilot", Result: result.Summary, LastClaudeMsg: result.LastClaudeMsg, Steps: result.Steps, SessionID: result.SessionID, Model: result.Model}, nil
	}

	// ralplan: plan first, then resume session to execute
	ctx.Log("[Execute] ralplan — planning")
	planResult, err := runClaudeWithWatchdog(cliPath, prep.WorkDir, "/ralplan "+task, ctx)
	if err != nil {
		ctx.Log("[Execute] ralplan plan failed: " + err.Error())
		return executeOutput{}, err
	}

	ctx.Log("[Execute] ralplan — executing (resuming session " + planResult.SessionID + ")")
	execResult, err := runClaudeResumeWithWatchdog(cliPath, prep.WorkDir, planResult.SessionID, "/team ralph 按你规划的去实现吧！", ctx)
	if err != nil {
		ctx.Log("[Execute] ralplan execute failed: " + err.Error())
		return executeOutput{}, err
	}

	return executeOutput{
		WorkDir:       prep.WorkDir,
		Mode:          "ralplan",
		Plan:          planResult.Summary,
		PlanSteps:     planResult.Steps,
		Result:        execResult.Summary,
		LastClaudeMsg: execResult.LastClaudeMsg,
		Steps:         execResult.Steps,
		SessionID:     execResult.SessionID,
		Model:         execResult.Model,
	}, nil
}

func doCommit(ctx hatchet.Context, input taskInput, hatchetClient *hatchet.Client, workflowName string) (commitOutput, error) {
	var prep prepareOutput
	workDir, _ := os.Getwd()
	if err := ctx.StepOutput("prepare", &prep); err == nil && prep.WorkDir != "" {
		workDir = prep.WorkDir
	}

	var execOut executeOutput
	ctx.StepOutput("execute", &execOut)

	result := execOut.LastClaudeMsg
	if result == "" {
		result = execOut.Result
	}
	if result == "" {
		result = execOut.Plan
	}

	var committed bool

	if !prep.IsWorktree {
		ctx.Log("[Commit] not a worktree, skipping git commit")
	} else {
		statusCmd := exec.Command("git", "status", "--porcelain")
		statusCmd.Dir = workDir
		status, _ := statusCmd.Output()
		if len(status) == 0 {
			// 检查 execute 阶段是否已经自行 commit（HEAD 比 baseCommitID 新）
			if prep.BaseCommitID != "" {
				headCmd := exec.Command("git", "rev-parse", "HEAD")
				headCmd.Dir = workDir
				headOut, _ := headCmd.Output()
				currentHead := strings.TrimSpace(string(headOut))
				if currentHead != prep.BaseCommitID {
					committed = true
					ctx.Log("[Commit] execute phase already committed, HEAD=" + currentHead[:min(len(currentHead), 8)] + " (base=" + prep.BaseCommitID[:min(len(prep.BaseCommitID), 8)] + ")")
				} else {
					ctx.Log("[Commit] no changes to commit on branch " + prep.Branch)
				}
			} else {
				ctx.Log("[Commit] no changes to commit on branch " + prep.Branch)
			}
			debugLog(ctx, "[Commit] workDir="+workDir)
			// 检查是否存在嵌套 worktree（Claude Code 可能内部创建）
			nestedWT := exec.Command("git", "worktree", "list")
			nestedWT.Dir = workDir
			if wtOut, err := nestedWT.Output(); err == nil {
				debugLog(ctx, "[Commit] worktree list: "+strings.TrimSpace(string(wtOut)))
			}
		} else {
			ctx.Log("[Commit] committing changes on branch " + prep.Branch)
			cmd := exec.Command("git", "add", "-A")
			cmd.Dir = workDir
			cmd.Run()

			commitMsg := "coding-worker: " + truncate(input.Description, 72)
			cmd = exec.Command("git", "commit", "-m", commitMsg)
			cmd.Dir = workDir
			if out, err := cmd.CombinedOutput(); err != nil {
				ctx.Log("[Commit] commit failed: " + strings.TrimSpace(string(out)))
			} else {
				committed = true
			}
		}

		// 始终清理 worktree
		baseDir := input.WorkDir
		if baseDir == "" {
			baseDir, _ = os.Getwd()
		}
		cmd := exec.Command("git", "worktree", "remove", workDir)
		cmd.Dir = baseDir
		cmd.Run()
		ctx.Log("[Commit] worktree removed, branch " + prep.Branch + " preserved")
	}

	// emit finish event (与 coding-worker TS 实现一致)
	committedPtr := &committed
	if !prep.IsWorktree {
		committedPtr = nil
	}
	if err := emitFinishEvent(hatchetClient, workflowName, finishEventPayload{
		RunID:        ctx.WorkflowRunId(),
		WorkflowName: workflowName,
		Prompt:       input.Description,
		CodingOutput: result,
		Status:       "completed",
		Branch:       prep.Branch,
		Committed:    committedPtr,
	}); err != nil {
		ctx.Log("[Commit] finish event emit failed: " + err.Error())
	} else {
		ctx.Log("[Commit] finish event emitted for run " + ctx.WorkflowRunId())
	}

	return commitOutput{Committed: committed, Branch: prep.Branch, WorkDir: workDir, Result: result}, nil
}

func randomSuffix() string {
	return fmt.Sprintf("%04d", time.Now().Nanosecond()%10000)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func permissionMode() claudecode.PermissionMode {
	if isRoot() {
		return claudecode.PermissionModeAcceptEdits
	}
	return claudecode.PermissionModeBypassPermissions
}

func debugLog(ctx hatchet.Context, msg string) {
	if os.Getenv("DEBUG_MODE") == "1" {
		ctx.Log(msg)
	}
}

type stepEntry struct {
	Step    int    `json:"step"`
	Type    string `json:"type"` // thinking, tool_call, tool_result, result, error
	Content string `json:"content"`
}

type claudeResult struct {
	Steps         []stepEntry `json:"steps"`
	Summary       string      `json:"summary"`
	LastClaudeMsg string      `json:"lastClaudeMsg"`
	SessionID     string      `json:"sessionId,omitempty"`
	Model         string      `json:"model,omitempty"`
}

var errWatchdogTimeout = errors.New("watchdog: no messages received within timeout")

func runClaudeWithWatchdog(cliPath, workDir, prompt string, ctx hatchet.Context) (*claudeResult, error) {
	maxRetry := resolveRetry()

	result, err := runClaude(cliPath, workDir, prompt, ctx)
	if err == nil {
		return result, nil
	}
	if !errors.Is(err, errWatchdogTimeout) {
		return nil, err
	}

	sessionID := ""
	if result != nil {
		sessionID = result.SessionID
	}
	if sessionID == "" {
		ctx.Log("[Watchdog] timeout but no session ID available, cannot resume")
		return nil, fmt.Errorf("watchdog timeout without session ID: %w", err)
	}

	for attempt := 1; attempt <= maxRetry; attempt++ {
		ctx.Log(fmt.Sprintf("[Watchdog] retry %d/%d, resuming session %s", attempt, maxRetry, sessionID))
		result, err = runClaudeResume(cliPath, workDir, sessionID, "继续执行", ctx)
		if err == nil {
			return result, nil
		}
		if !errors.Is(err, errWatchdogTimeout) {
			return nil, err
		}
		if result != nil && result.SessionID != "" {
			sessionID = result.SessionID
		}
	}

	ctx.Log(fmt.Sprintf("[Watchdog] all %d retries exhausted", maxRetry))
	return nil, fmt.Errorf("watchdog: exhausted %d retries, last session: %s", maxRetry, sessionID)
}

func runClaudeResumeWithWatchdog(cliPath, workDir, sessionID, prompt string, ctx hatchet.Context) (*claudeResult, error) {
	maxRetry := resolveRetry()

	result, err := runClaudeResume(cliPath, workDir, sessionID, prompt, ctx)
	if err == nil {
		return result, nil
	}
	if !errors.Is(err, errWatchdogTimeout) {
		return nil, err
	}

	if result != nil && result.SessionID != "" {
		sessionID = result.SessionID
	}

	for attempt := 1; attempt <= maxRetry; attempt++ {
		ctx.Log(fmt.Sprintf("[Watchdog] retry %d/%d, resuming session %s", attempt, maxRetry, sessionID))
		result, err = runClaudeResume(cliPath, workDir, sessionID, "继续执行", ctx)
		if err == nil {
			return result, nil
		}
		if !errors.Is(err, errWatchdogTimeout) {
			return nil, err
		}
		if result != nil && result.SessionID != "" {
			sessionID = result.SessionID
		}
	}

	ctx.Log(fmt.Sprintf("[Watchdog] all %d retries exhausted", maxRetry))
	return nil, fmt.Errorf("watchdog: exhausted %d retries, last session: %s", maxRetry, sessionID)
}

func getCliVersion(cliPath string) string {
	out, err := exec.Command(cliPath, "--version").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func runClaude(cliPath, workDir, prompt string, ctx hatchet.Context) (*claudeResult, error) {
	ctx.Log("[runClaude] starting, cliPath=" + cliPath + ", workDir=" + workDir + ", version=" + getCliVersion(cliPath))

	cliCtx := ctx
	queryCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	opts := []claudecode.Option{
		claudecode.WithPermissionMode(permissionMode()),
		claudecode.WithCwd(workDir),
		claudecode.WithCLIPath(cliPath),
		claudecode.WithSettingSources(claudecode.SettingSourceUser, claudecode.SettingSourceProject),
		claudecode.WithStderrCallback(func(line string) {
			cliCtx.Log("[CLI stderr] " + line)
		}),
	}

	iterator, err := claudecode.Query(queryCtx, prompt, opts...)
	if err != nil {
		ctx.Log("[runClaude] Query failed: " + err.Error())
		return nil, fmt.Errorf("启动 CLI 失败: %w", err)
	}
	defer iterator.Close()

	ctx.Log("[runClaude] Query started, draining output...")
	timeout := time.Duration(resolveTimeout()) * time.Minute
	return drainClaudeOutput(iterator, ctx, cancel, timeout)
}

func runClaudeResume(cliPath, workDir, sessionID, prompt string, ctx hatchet.Context) (*claudeResult, error) {
	ctx.Log("[runClaudeResume] starting, cliPath=" + cliPath + ", workDir=" + workDir + ", sessionId=" + sessionID + ", version=" + getCliVersion(cliPath))

	cliCtx := ctx
	queryCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	opts := []claudecode.Option{
		claudecode.WithPermissionMode(permissionMode()),
		claudecode.WithCwd(workDir),
		claudecode.WithCLIPath(cliPath),
		claudecode.WithResume(sessionID),
		claudecode.WithSettingSources(claudecode.SettingSourceUser, claudecode.SettingSourceProject),
		claudecode.WithStderrCallback(func(line string) {
			cliCtx.Log("[CLI stderr] " + line)
		}),
	}

	iterator, err := claudecode.Query(queryCtx, prompt, opts...)
	if err != nil {
		ctx.Log("[runClaudeResume] Query failed: " + err.Error())
		return nil, fmt.Errorf("启动 CLI 失败: %w", err)
	}
	defer iterator.Close()

	ctx.Log("[runClaudeResume] Query started, draining output...")
	timeout := time.Duration(resolveTimeout()) * time.Minute
	return drainClaudeOutput(iterator, ctx, cancel, timeout)
}

func drainClaudeOutput(iterator claudecode.MessageIterator, ctx hatchet.Context, cancel context.CancelFunc, timeout time.Duration) (*claudeResult, error) {
	var steps []stepEntry
	var stepCount int
	var sessionID string
	var model string
	var lastClaudeMsg string

	addStep := func(typ, content string) {
		stepCount++
		steps = append(steps, stepEntry{Step: stepCount, Type: typ, Content: content})
	}

	// watchdog timer: cancel context if no messages within timeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	timedOut := false
	go func() {
		<-timer.C
		timedOut = true
		cancel()
	}()

	for {
		msg, err := iterator.Next(context.Background())
		if errors.Is(err, claudecode.ErrNoMoreMessages) {
			debugLog(ctx, fmt.Sprintf("[drainClaudeOutput] no more messages, steps=%d, sessionID=%s, model=%s", len(steps), sessionID, model))
			break
		}
		if err != nil {
			if timedOut {
				ctx.Log(fmt.Sprintf("[Watchdog] timeout after %v with no messages, sessionID=%s", timeout, sessionID))
				return &claudeResult{Steps: steps, Summary: "", LastClaudeMsg: lastClaudeMsg, SessionID: sessionID, Model: model}, errWatchdogTimeout
			}
			debugLog(ctx, "[drainClaudeOutput] iterator error: "+err.Error())
			return nil, fmt.Errorf("执行中断: %w", err)
		}

		// reset watchdog timer on each message
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(timeout)

		debugLog(ctx, "[drainClaudeOutput] received message type: "+fmt.Sprintf("%T", msg))

		if msg == nil {
			debugLog(ctx, "[drainClaudeOutput] received nil message, skipping")
			continue
		}

		switch m := msg.(type) {
		case *claudecode.SystemMessage:
			if m.Subtype == "init" {
				if v, ok := m.Data["model"]; ok {
					model = fmt.Sprintf("%v", v)
				}
				if v, ok := m.Data["session_id"]; ok {
					sessionID = fmt.Sprintf("%v", v)
				}
				ctx.Log("[System] session init, model=" + model + ", sessionId=" + sessionID)
				fmt.Printf("  %s %s\n", highlight.Render("[Claude]"), infoLine("使用模型", model))
			} else if m.Subtype == "success" {
				result := ""
				if v, ok := m.Data["result"]; ok {
					result = fmt.Sprintf("%v", v)
				}
				addStep("result", result)
				ctx.Log("[System] success")
			} else {
				ctx.Log("[System] subtype=" + m.Subtype)
			}

		case *claudecode.AssistantMessage:
			for _, block := range m.Content {
				switch b := block.(type) {
				case *claudecode.TextBlock:
					addStep("text", b.Text)
					ctx.Log("[Claude] " + b.Text)
					lastClaudeMsg = b.Text
				case *claudecode.ThinkingBlock:
					addStep("thinking", b.Thinking)
					debugLog(ctx, "[Thinking] "+truncate(b.Thinking, 500))
				case *claudecode.ToolUseBlock:
					addStep("tool_call", "调用工具: "+b.Name)
					ctx.Log("[Tool] " + b.Name)
				case *claudecode.ToolResultBlock:
					raw := truncate(fmt.Sprintf("%v", b.Content), 500)
					addStep("tool_result", raw)
					ctx.Log("[ToolResult] " + truncate(raw, 200))
				default:
					debugLog(ctx, "[ContentBlock] unknown type: "+fmt.Sprintf("%T: %v", block, block))
				}
			}

		case *claudecode.UserMessage:
			if m.HasToolUseResult() {
				raw := ""
				if stdout, ok := m.ToolUseResult["stdout"]; ok {
					raw = fmt.Sprintf("%v", stdout)
				} else if stderr, ok := m.ToolUseResult["stderr"]; ok {
					raw = fmt.Sprintf("%v", stderr)
				} else {
					raw = truncate(fmt.Sprintf("%v", m.ToolUseResult), 500)
				}
				if len(raw) > 500 {
					raw = raw[:497] + "..."
				}
				addStep("tool_result", raw)
				ctx.Log("[ToolResult] " + truncate(raw, 200))
			} else {
				debugLog(ctx, "[User] non-tool message: "+truncate(fmt.Sprintf("%v", m.Content), 200))
			}

		case *claudecode.ResultMessage:
			if m.IsError {
				ctx.Log("[Result] error: " + fmt.Sprintf("%v", m.Result))
				return nil, fmt.Errorf("执行出错: %v", m.Result)
			}
			sessionID = m.SessionID
			costInfo := ""
			if m.TotalCostUSD != nil {
				costInfo = fmt.Sprintf(", cost=$%.4f", *m.TotalCostUSD)
			}
			ctx.Log(fmt.Sprintf("[Result] completed, turns=%d, duration=%dms%s", m.NumTurns, m.DurationMs, costInfo))

		case *claudecode.RateLimitEventMessage:
			if !m.IsAllowed() {
				ctx.Log("[RateLimit] throttled: " + m.RateLimitInfo.Status)
			} else {
				debugLog(ctx, "[RateLimit] ok")
			}

		case *claudecode.StreamEvent:
			debugLog(ctx, "[StreamEvent] "+fmt.Sprintf("%v", m.Event))

		default:
			debugLog(ctx, "[Unknown] "+fmt.Sprintf("%T: %v", msg, msg))
		}
	}

	explicitResult := joinStepContent(steps, "result")
	textSummary := joinStepContent(steps, "text")
	summary := explicitResult
	if summary == "" {
		summary = textSummary
	}

	return &claudeResult{Steps: steps, Summary: summary, LastClaudeMsg: lastClaudeMsg, SessionID: sessionID, Model: model}, nil
}

func joinStepContent(steps []stepEntry, typ string) string {
	var parts []string
	for _, s := range steps {
		if s.Type == typ && s.Content != "" {
			parts = append(parts, s.Content)
		}
	}
	return strings.Join(parts, "\n")
}

func parseMode(description string) (mode string, task string) {
	task = description
	mode = "autopilot"
	trimmed := strings.TrimSpace(description)
	if strings.HasPrefix(trimmed, "autopilot ") {
		task = trimmed[len("autopilot "):]
		return
	}
	if strings.HasPrefix(trimmed, "ralplan ") {
		mode = "ralplan"
		task = trimmed[len("ralplan "):]
		return
	}
	return
}
