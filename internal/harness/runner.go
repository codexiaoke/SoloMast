package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"solomast/internal/platform/id"
	"solomast/internal/providers/llm"
)

const (
	defaultResearchMaxSteps  = 6
	hardResearchMaxSteps     = 12
	defaultResearchMaxTokens = 32_000
	hardResearchMaxTokens    = 200_000
	defaultResearchTimeout   = 3 * time.Minute
	hardResearchTimeout      = 10 * time.Minute
)

// LoopRequest specifies parameters for executing one bounded Harness reasoning loop.
type LoopRequest struct {
	ExecCtx    toolExecContext
	Messages   []llm.Message
	MaxSteps   int
	MaxTokens  int
	Timeout    time.Duration
	ProgressFn func(step string, progress *int16)
}

// LoopResult captures final assistant content, optional saved report, token usage, and stop reason.
type LoopResult struct {
	Content       string
	TotalTokens   int
	StepsExecuted int
	StopReason    StopReason
	SavedReport   *ResearchReport
	Sources       []ResearchSource
	ToolMessages  []SessionMessage
}

// Runner abstracts the cloud Agent Harness execution engine so future optional
// sandboxed external runtimes can be plugged in behind the same panel boundary.
type Runner interface {
	RunLoop(ctx context.Context, req LoopRequest) (LoopResult, error)
}

// NativeRunner is SoloMast's default zero-dependency Go Agent Harness loop.
type NativeRunner struct {
	svc *Service
}

// RunLoop executes a bounded tool-calling loop with hard caps on steps, total
// token budget, wall-clock timeout, and cancellation while preserving partial
// findings whenever a circuit breaker triggers.
func (r *NativeRunner) RunLoop(ctx context.Context, req LoopRequest) (LoopResult, error) {
	maxSteps := clampInt(req.MaxSteps, defaultResearchMaxSteps, 1, hardResearchMaxSteps)
	maxTokens := clampInt(req.MaxTokens, defaultResearchMaxTokens, 500, hardResearchMaxTokens)
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = defaultResearchTimeout
	}
	if timeout > hardResearchTimeout {
		timeout = hardResearchTimeout
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Resolve model & credentials at invocation time; never auto-switch models.
	model, err := r.svc.ResolveAuthorizedModel(runCtx, req.ExecCtx.ActorID, req.ExecCtx.WorkspaceID, req.ExecCtx.ModelID)
	if err != nil {
		return LoopResult{}, err
	}

	var apiKey string
	if !model.SecretID.IsZero() {
		if r.svc.secretResolver == nil {
			return LoopResult{}, errors.New("secret resolver is not configured")
		}
		apiKey, err = r.svc.secretResolver.ResolveSecretValue(runCtx, req.ExecCtx.ActorID, req.ExecCtx.WorkspaceID, model.SecretID)
		if err != nil {
			return LoopResult{}, err
		}
	}

	provider, err := r.svc.providerFactory(llm.ProviderConfig{
		Provider: string(model.Provider),
		BaseURL:  model.BaseURL,
		APIKey:   apiKey,
		Timeout:  timeout,
	})
	if err != nil {
		return LoopResult{}, fmt.Errorf("init llm provider: %w", err)
	}

	messages := append([]llm.Message(nil), req.Messages...)
	tools := restrictedToolDefinitions(req.ExecCtx.AllowReport)
	state := newToolExecState()

	var (
		accumulatedText []string
		toolMessages    []SessionMessage
		totalTokens     int
		stepsExecuted   int
		stopReason      = StopReasonCompleted
	)

	for step := 1; step <= maxSteps; step++ {
		if err := runCtx.Err(); err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				stopReason = StopReasonCanceled
			} else {
				stopReason = StopReasonTimeout
			}
			break
		}

		// Re-check workspace read permission before every model step so revoked
		// members cannot continue an active session or background run.
		if err := r.svc.access.CanReadWorkspace(runCtx, req.ExecCtx.ActorID, req.ExecCtx.WorkspaceID); err != nil {
			return LoopResult{}, err
		}

		// Re-check monthly budget before every model call without silent failover.
		if _, err := r.svc.ResolveAuthorizedModel(runCtx, req.ExecCtx.ActorID, req.ExecCtx.WorkspaceID, req.ExecCtx.ModelID); err != nil {
			return LoopResult{}, err
		}

		if req.ProgressFn != nil {
			pct := int16((step * 80) / maxSteps) //nolint:gosec // maxSteps <= 12 so pct is in [0, 80]
			req.ProgressFn(fmt.Sprintf("reasoning step %d/%d", step, maxSteps), &pct)
		}

		remainingBudget := maxTokens - totalTokens
		if remainingBudget <= 0 {
			stopReason = StopReasonTokenBudget
			break
		}
		perCallMax := min(int(model.MaxTokensPerRequest), remainingBudget)
		if perCallMax < 64 {
			stopReason = StopReasonTokenBudget
			break
		}

		resp, callErr := provider.Complete(runCtx, llm.Request{
			Model:     model.ModelName,
			Messages:  messages,
			Tools:     tools,
			MaxTokens: perCallMax,
			Stream:    true,
			OnDelta: func(delta string) {
				if r.svc.stream != nil && delta != "" {
					r.svc.stream.PublishWorkspaceEvent(req.ExecCtx.WorkspaceID, "harness.delta", map[string]any{
						"sessionId":   req.ExecCtx.SessionID.String(),
						"taskId":      req.ExecCtx.TaskID.String(),
						"operationId": req.ExecCtx.OperationID.String(),
						"delta":       delta,
					})
				}
			},
		})
		if callErr != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				stopReason = StopReasonCanceled
				break
			}
			if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				stopReason = StopReasonTimeout
				break
			}
			return LoopResult{}, fmt.Errorf("llm complete step %d: %w", step, callErr)
		}

		stepsExecuted = step
		turnTokens := resp.InputTokens + resp.OutputTokens
		if turnTokens <= 0 {
			turnTokens = estimateTokens(resp.Content) + 100
		}
		totalTokens += turnTokens

		// Record every model invocation for workspace token and cost accounting.
		_, _ = r.svc.RecordUsage(context.WithoutCancel(ctx), RecordUsageInput{
			WorkspaceID:  req.ExecCtx.WorkspaceID,
			ModelID:      model.ID,
			ActorID:      req.ExecCtx.ActorID,
			OperationID:  req.ExecCtx.OperationID,
			ProjectID:    req.ExecCtx.ProjectID,
			IdeaID:       req.ExecCtx.IdeaID,
			InputTokens:  int64(max(resp.InputTokens, 0)),
			OutputTokens: int64(max(resp.OutputTokens, 0)),
		})

		if strings.TrimSpace(resp.Content) != "" {
			accumulatedText = append(accumulatedText, strings.TrimSpace(resp.Content))
		}

		messages = append(messages, llm.Message{
			Role:      "assistant",
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		// Hard token budget circuit breaker: stop immediately and preserve partial findings.
		if totalTokens >= maxTokens {
			stopReason = StopReasonTokenBudget
			break
		}

		if len(resp.ToolCalls) == 0 {
			stopReason = StopReasonCompleted
			break
		}

		for _, tc := range resp.ToolCalls {
			toolOut, toolErr := r.svc.executeToolCall(runCtx, req.ExecCtx, state, tc)
			if toolErr != nil {
				if errors.Is(ctx.Err(), context.Canceled) {
					stopReason = StopReasonCanceled
					break
				}
				if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
					stopReason = StopReasonTimeout
					break
				}
				// Permission denial from tool gateway halts the run immediately.
				return LoopResult{}, toolErr
			}

			messages = append(messages, llm.Message{
				Role:       "tool",
				ToolName:   tc.Name,
				ToolCallID: tc.ID,
				Content:    toolOut,
			})
			toolMessages = append(toolMessages, SessionMessage{
				Role:          "tool",
				ToolName:      tc.Name,
				ToolCallID:    tc.ID,
				Content:       toolOut,
				ModelID:       model.ID,
				TokenEstimate: int32(estimateTokens(toolOut)), //nolint:gosec // bounded by tool result length
			})
		}

		if stopReason != StopReasonCompleted {
			break
		}
		if step == maxSteps {
			stopReason = StopReasonStepLimit
		}
	}

	finalContent := strings.Join(accumulatedText, "\n\n")
	if finalContent == "" && state.savedReport != nil {
		finalContent = state.savedReport.Summary
	}

	// For idea research runs, guarantee a persisted report even when stopped early by a
	// circuit breaker (step_limit / token_budget / timeout) so partial conclusions are never lost.
	if req.ExecCtx.AllowReport && state.savedReport == nil && stopReason != StopReasonCanceled && !req.ExecCtx.IdeaID.IsZero() {
		partialMD, summary, openQs := buildSynthesizedReport(req.ExecCtx, finalContent, state.gatheredSources, stopReason)
		report, saveErr := r.svc.store.InsertIdeaResearchReport(context.WithoutCancel(ctx), ResearchReport{
			ID:            id.NewReport(),
			WorkspaceID:   req.ExecCtx.WorkspaceID,
			IdeaID:        req.ExecCtx.IdeaID,
			SessionID:     req.ExecCtx.SessionID,
			TaskID:        req.ExecCtx.TaskID,
			OperationID:   req.ExecCtx.OperationID,
			ActorID:       req.ExecCtx.ActorID,
			ModelID:       req.ExecCtx.ModelID,
			Mode:          req.ExecCtx.Mode,
			Topic:         req.ExecCtx.Topic,
			Question:      req.ExecCtx.Question,
			Summary:       summary,
			MarkdownBody:  partialMD,
			Sources:       append([]ResearchSource(nil), state.gatheredSources...),
			OpenQuestions: openQs,
			StopReason:    stopReason,
		})
		if saveErr != nil {
			return LoopResult{}, fmt.Errorf("persist partial research report: %w", saveErr)
		}
		state.savedReport = &report
	}

	return LoopResult{
		Content:       finalContent,
		TotalTokens:   totalTokens,
		StepsExecuted: stepsExecuted,
		StopReason:    stopReason,
		SavedReport:   state.savedReport,
		Sources:       state.gatheredSources,
		ToolMessages:  toolMessages,
	}, nil
}

func buildSynthesizedReport(
	execCtx toolExecContext,
	findings string,
	sources []ResearchSource,
	reason StopReason,
) (markdownBody, summary string, openQuestions []string) {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", execCtx.Topic)
	if reason != StopReasonCompleted {
		fmt.Fprintf(&b, "> **Partial conclusion**: Research stopped early due to `%s` circuit breaker. Accumulated findings and verified sources are preserved below.\n\n", reason)
		openQuestions = append(openQuestions, fmt.Sprintf("Research stopped early (%s); continue in the session or narrow the query to investigate remaining details.", reason))
	}
	if strings.TrimSpace(findings) != "" {
		b.WriteString("## Findings\n\n")
		b.WriteString(strings.TrimSpace(findings))
		b.WriteString("\n\n")
	} else {
		b.WriteString("## Findings\n\nNo final narrative was emitted before termination; see gathered sources below.\n\n")
	}
	if len(sources) > 0 {
		b.WriteString("## Sources\n\n")
		for _, src := range sources {
			title := src.Title
			if title == "" {
				title = src.URL
			}
			fmt.Fprintf(&b, "- [%s](%s): %s\n", title, src.URL, src.Snippet)
		}
		b.WriteString("\n")
	}

	markdownBody = b.String()
	summary = truncateString(strings.TrimSpace(findings), 220)
	if summary == "" {
		summary = fmt.Sprintf("Partial research conclusion (%s) with %d sources.", reason, len(sources))
	}
	return markdownBody, summary, openQuestions
}

func estimateTokens(text string) int {
	if text == "" {
		return 0
	}
	// Conservative ~4 characters per token heuristic for compaction budgeting.
	return max(len([]rune(text))/4, 1)
}

func clampInt(val, def, minVal, maxVal int) int {
	if val <= 0 {
		val = def
	}
	if val < minVal {
		return minVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}
