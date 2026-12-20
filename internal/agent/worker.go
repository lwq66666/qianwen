package agent

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"tongzhou.local/app/internal/store"
)

const defaultPollInterval = 350 * time.Millisecond

type Worker struct {
	store    *store.Store
	runner   TeamRunner
	now      func() time.Time
	interval time.Duration
}

func NewWorker(st *store.Store, runner TeamRunner) *Worker {
	return &Worker{
		store: st, runner: runner, now: func() time.Time { return time.Now().UTC() },
		interval: defaultPollInterval,
	}
}

// Run 是生产进程里长期运行的循环；测试可以直接调用 Tick 或 ProcessNext 驱动。
func (w *Worker) Run(ctx context.Context) {
	if count, err := w.store.RequeueRunningAgentRuns(ctx, w.now()); err != nil {
		log.Printf("agent worker: requeue interrupted runs: %v", err)
	} else if count > 0 {
		log.Printf("agent worker: 已恢复 %d 条中断的 queued 运行", count)
	}
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		if err := w.Tick(ctx); err != nil {
			log.Printf("agent worker: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Tick 先派发已解锁的 Agent 任务，再处理完当前所有 queued 运行。
// 测试也能直接调用它，无需启动后台循环。
func (w *Worker) Tick(ctx context.Context) error {
	if _, err := w.store.DispatchReadyAgentTasks(ctx, w.now()); err != nil {
		return err
	}
	for {
		processed, err := w.ProcessNext(ctx)
		if err != nil {
			return err
		}
		if !processed {
			return nil
		}
	}
}

// ProcessNext 认领并处理一条 queued 运行。返回 processed=false 表示当前队列为空。
func (w *Worker) ProcessNext(ctx context.Context) (bool, error) {
	run, err := w.store.ClaimNextAgentRun(ctx, w.now())
	if err != nil {
		return false, err
	}
	if run == nil {
		return false, nil
	}
	switch {
	case run.AgentKey == store.ProjectManagerAgentKey:
		return w.processProjectManagerRun(ctx, run)
	case store.IsTaskAgentKey(run.AgentKey):
		return w.processTaskAgentRun(ctx, run)
	case true:
		_ = w.store.FailAgentRun(ctx, run.ID, "不支持的 Agent 类型", projectManagerGenericFailureReply(), w.now())
		return true, nil
	}
	return true, nil
}

func (w *Worker) processProjectManagerRun(ctx context.Context, run *store.AgentRun) (bool, error) {
	if run.TriggeredByUserID == nil {
		_ = w.store.FailAgentRun(ctx, run.ID, "触发人类账号已不可用", projectManagerGenericFailureReply(), w.now())
		return true, nil
	}

	var input ProjectManagerInput
	if err := json.Unmarshal([]byte(run.InputJSON), &input); err != nil {
		_ = w.store.FailAgentRun(ctx, run.ID, "无法读取运行输入", projectManagerGenericFailureReply(), w.now())
		return true, err
	}
	output, err := w.runner.Draft(ctx, input)
	if err != nil {
		_ = w.store.FailAgentRun(ctx, run.ID, "项目经理 Agent 运行失败", projectManagerGenericFailureReply(), w.now())
		return true, err
	}
	output.Simulated = w.runner.Simulated()
	outputJSON, err := json.Marshal(output)
	if err != nil {
		_ = w.store.FailAgentRun(ctx, run.ID, "无法编码运行输出", projectManagerGenericFailureReply(), w.now())
		return true, err
	}

	err = w.store.CompleteProjectManagerRun(ctx, run, outputItemsForStore(output),
		projectManagerSuccessReplyFor(input, output.Simulated), string(outputJSON), w.now())
	if errors.Is(err, store.ErrAgentRunCancelled) {
		_ = w.store.FinishCancelledAgentRun(ctx, run.ID, "这次项目经理 Agent 运行已按请求取消，没有生成任务方案。", w.now())
		return true, nil
	}
	if errors.Is(err, store.ErrPlanExists) {
		_ = w.store.FailAgentRun(ctx, run.ID, "项目已有任务方案，Agent 不会覆盖人类内容", projectManagerPlanExistsReply(), w.now())
		return true, nil
	}
	if err != nil {
		log.Printf("agent worker: complete run %d: %v", run.ID, err)
		_ = w.store.FailAgentRun(ctx, run.ID, "保存任务方案草案时发生内部错误", projectManagerGenericFailureReply(), w.now())
		return true, err
	}
	return true, nil
}

func (w *Worker) processTaskAgentRun(ctx context.Context, run *store.AgentRun) (bool, error) {
	if run.TaskID == nil || run.TriggeredByUserID != nil {
		_ = w.store.FailAgentRun(ctx, run.ID, "任务运行缺少任务信息", "这次任务运行的信息不完整，没有产生修订。", w.now())
		return true, nil
	}
	var input TaskAgentInput
	if err := json.Unmarshal([]byte(run.InputJSON), &input); err != nil {
		_ = w.store.FailAgentRun(ctx, run.ID, "无法读取任务运行输入", taskAgentGenericFailureReply("未知任务"), w.now())
		return true, err
	}
	tasks, err := w.store.ListTasks(ctx, run.ProjectID)
	if err != nil {
		return true, err
	}
	var task *store.Task
	for i := range tasks {
		if tasks[i].ID == *run.TaskID {
			task = &tasks[i]
			break
		}
	}
	if task == nil || task.Status != "in_progress" || task.AssigneeAgentKey == nil || *task.AssigneeAgentKey != run.AgentKey {
		_ = w.store.FailAgentRun(ctx, run.ID, "任务已不在进行中或已改派", taskAgentTaskStateFailureReply(input.TaskTitle), w.now())
		return true, nil
	}

	documents, err := w.store.ListDocuments(ctx, run.ProjectID)
	if err != nil {
		return true, err
	}
	var currentDocument *store.Document
	for i := range documents {
		if documents[i].TaskID == task.ID {
			currentDocument = &documents[i]
			break
		}
	}
	if currentDocument != nil && len(currentDocument.Revisions) > 0 {
		latest := currentDocument.Revisions[0]
		switch latest.Status {
		case "changes_requested":
			input.PreviousContent = latest.Content
			input.ReviewComment = latest.ReviewComment
			input.PreviousRevisionNo = latest.RevisionNo
		case "pending":
			_ = w.store.FailAgentRun(ctx, run.ID, "已有待审核修订", taskAgentGenericFailureReply(input.TaskTitle), w.now())
			return true, nil
		default:
			_ = w.store.FailAgentRun(ctx, run.ID, "文档状态不允许继续修订", taskAgentTaskStateFailureReply(input.TaskTitle), w.now())
			return true, nil
		}
	}
	hits, err := w.store.SearchKnowledge(ctx, run.ProjectID, "", 50)
	if err != nil {
		return true, err
	}
	for _, hit := range hits {
		if currentDocument != nil && hit.DocumentID == currentDocument.ID {
			continue
		}
		input.ApprovedKnowledge = append(input.ApprovedKnowledge, KnowledgeExcerpt{
			DocumentID: hit.DocumentID, Title: hit.Title, RevisionNo: hit.RevisionNo,
			Content: clipRunes(hit.Content, 1800),
		})
	}

	output, err := w.runner.DraftTask(ctx, input)
	if err != nil {
		log.Printf("agent worker: task run %d (agent=%s) failed: %v", run.ID, run.AgentKey, err)
		_ = w.store.FailAgentRun(ctx, run.ID, "Agent 任务运行失败", taskAgentGenericFailureReply(input.TaskTitle), w.now())
		return true, err
	}
	output.Simulated = w.runner.Simulated()
	outputJSON, err := json.Marshal(output)
	if err != nil {
		_ = w.store.FailAgentRun(ctx, run.ID, "无法编码运行输出", taskAgentGenericFailureReply(input.TaskTitle), w.now())
		return true, err
	}
	revisionNo := input.PreviousRevisionNo + 1
	if revisionNo < 1 {
		revisionNo = 1
	}
	err = w.store.CompleteTaskAgentRun(ctx, run, output.Content, string(outputJSON),
		taskAgentSuccessReply(input, revisionNo, output.Simulated), w.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrAgentRunCancelled):
			_ = w.store.FinishCancelledAgentRun(ctx, run.ID, taskAgentCancelledReply(input.TaskTitle), w.now())
			return true, nil
		case errors.Is(err, store.ErrAgentTaskState), errors.Is(err, store.ErrDocumentState), errors.Is(err, store.ErrRevisionPending):
			_ = w.store.FailAgentRun(ctx, run.ID, "任务或文档状态已变化，产出未保存", taskAgentTaskStateFailureReply(input.TaskTitle), w.now())
			return true, nil
		case errors.Is(err, store.ErrAgentRunNotRunning):
			return true, nil
		default:
			log.Printf("agent worker: complete task run %d: %v", run.ID, err)
			_ = w.store.FailAgentRun(ctx, run.ID, "保存 Agent 修订时发生内部错误", taskAgentGenericFailureReply(input.TaskTitle), w.now())
			return true, err
		}
	}
	return true, nil
}
