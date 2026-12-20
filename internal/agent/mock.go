package agent

import (
	"context"
	"fmt"
	"strings"

	"tongzhou.local/app/internal/store"
)

type ProjectManagerInput struct {
	ProjectName     string `json:"projectName"`
	BriefRevisionID int64  `json:"briefRevisionId"`
	BriefVersion    int    `json:"briefVersion"`
	Goal            string `json:"goal"`
	Deliverables    string `json:"deliverables"`
	FocusAreas      string `json:"focusAreas"`
	Constraints     string `json:"constraints"`
	DueDate         string `json:"dueDate"`
}

type ProjectManagerOutput struct {
	Simulated bool       `json:"simulated"`
	Model     string     `json:"model,omitempty"`
	Summary   string     `json:"summary"`
	Items     []PlanItem `json:"items"`
}

type TaskAgentInput struct {
	ProjectName        string             `json:"projectName"`
	BriefRevisionID    int64              `json:"briefRevisionId"`
	BriefVersion       int                `json:"briefVersion"`
	Goal               string             `json:"goal"`
	Deliverables       string             `json:"deliverables"`
	FocusAreas         string             `json:"focusAreas"`
	Constraints        string             `json:"constraints"`
	DueDate            string             `json:"dueDate"`
	TaskID             int64              `json:"taskId"`
	TaskTitle          string             `json:"taskTitle"`
	TaskDescription    string             `json:"taskDescription"`
	AgentKey           string             `json:"agentKey"`
	PreviousContent    string             `json:"-"`
	ReviewComment      string             `json:"-"`
	PreviousRevisionNo int                `json:"-"`
	ApprovedKnowledge  []KnowledgeExcerpt `json:"-"`
}

type KnowledgeExcerpt struct {
	DocumentID int64  `json:"documentId"`
	Title      string `json:"title"`
	RevisionNo int    `json:"revisionNo"`
	Content    string `json:"content"`
}

type TaskAgentOutput struct {
	Content   string `json:"content"`
	Simulated bool   `json:"simulated"`
	Model     string `json:"model,omitempty"`
}

type TeamRunner interface {
	ProjectManagerRunner
	DraftTask(ctx context.Context, input TaskAgentInput) (TaskAgentOutput, error)
	Simulated() bool
}

type PlanItem struct {
	ClientKey      string   `json:"clientKey"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	AssigneeUserID *int64   `json:"assigneeUserId"`
	DueDate        *string  `json:"dueDate"`
	DependsOn      []string `json:"dependsOn"`
}

// ProjectManagerRunner 是 Agent 运行时的边界。v0.3 只有确定性的 Mock 实现；
// 以后接真实模型时替换实现，但不能绕过“输出只是草案、由人类确认”的约束。
type ProjectManagerRunner interface {
	Draft(ctx context.Context, input ProjectManagerInput) (ProjectManagerOutput, error)
}

// MockProjectManager 不调用模型或网络，按固定步骤模板生成四步调研任务方案。
// 它只读取项目简报快照，并明确在输出和界面消息里标记 simulated。
type MockProjectManager struct{}

func (MockProjectManager) Simulated() bool { return true }

func cleanBriefExcerpt(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func clipRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

func (MockProjectManager) Draft(_ context.Context, input ProjectManagerInput) (ProjectManagerOutput, error) {
	focus := cleanBriefExcerpt(input.FocusAreas)
	if focus == "" {
		focus = "项目目标涉及的重点范围"
	}
	deliverable := cleanBriefExcerpt(input.Deliverables)
	if deliverable == "" {
		deliverable = "项目简报约定的交付物"
	}
	var finalDue *string
	if due := strings.TrimSpace(input.DueDate); due != "" {
		finalDue = &due
	}
	focus = clipRunes(focus, 70)
	deliverable = clipRunes(deliverable, 70)

	items := []PlanItem{
		{
			ClientKey: "pm_1", Title: "搜集行业现状素材",
			Description: fmt.Sprintf("围绕“%s”搜集行业现状资料、关键数据与可引用案例。", focus),
			DependsOn:   []string{},
		},
		{
			ClientKey: "pm_2", Title: "搜集技术趋势与风险素材",
			Description: fmt.Sprintf("围绕“%s”补充技术趋势、风险挑战与对应素材。", focus),
			DependsOn:   []string{},
		},
		{
			ClientKey: "pm_3", Title: "撰写调研报告草稿",
			Description: fmt.Sprintf("整合前两项调研素材，形成「%s」的草稿，并逐项回应项目简报目标。", deliverable),
			DependsOn:   []string{"pm_1", "pm_2"},
		},
		{
			ClientKey: "pm_4", Title: "校对并生成终稿",
			Description: "检查结构、格式与错别字，对照项目简报逐项确认后提交终稿。",
			DependsOn:   []string{"pm_3"}, DueDate: finalDue,
		},
	}
	summary := fmt.Sprintf("项目经理 Agent（模拟）根据项目简报 v%d 起草任务方案：两路调研并行，随后汇合写作与校对。", input.BriefVersion)
	return ProjectManagerOutput{Simulated: true, Summary: summary, Items: items}, nil
}

func outputItemsForStore(output ProjectManagerOutput) []store.PlanItemInput {
	items := make([]store.PlanItemInput, 0, len(output.Items))
	for _, item := range output.Items {
		deps := append([]string(nil), item.DependsOn...)
		if deps == nil {
			deps = []string{}
		}
		items = append(items, store.PlanItemInput{
			ClientKey: item.ClientKey, Title: item.Title, Description: item.Description,
			AssigneeUserID: item.AssigneeUserID, DueDate: item.DueDate, DependsOn: deps,
		})
	}
	return items
}

func projectManagerSuccessReply(input ProjectManagerInput) string {
	return fmt.Sprintf("我已经根据项目简报 v%d 起草了任务方案草案：4 个任务，两路调研并行，随后汇合写作与校对。\n\n这是模拟 Agent 的草案，尚未生效。请到【任务方案】查看、调整并点击【确认任务方案】；确认前不会生成正式任务。", input.BriefVersion)
}

func projectManagerPlanExistsReply() string {
	return "这次没有生成方案：项目里已经有任务方案（草案或已确认）。我不会覆盖人类的内容；如需调整，请先在【任务方案】里处理现有方案。"
}

func projectManagerGenericFailureReply() string {
	return "这次没能完成任务方案生成，请稍后再 @项目经理 Agent 试一次。"
}

// DraftTask 是按任务负责人角色返回的确定性模拟产出。它不检索网络，也不声称引用是真实来源。
func (MockProjectManager) DraftTask(_ context.Context, input TaskAgentInput) (TaskAgentOutput, error) {
	focus := cleanBriefExcerpt(input.FocusAreas)
	if focus == "" {
		focus = "项目目标涉及的重点范围"
	}
	deliverable := cleanBriefExcerpt(input.Deliverables)
	if deliverable == "" {
		deliverable = "约定的交付物"
	}
	focus = clipRunes(focus, 90)
	deliverable = clipRunes(deliverable, 90)
	goal := clipRunes(cleanBriefExcerpt(input.Goal), 180)
	taskTitle := clipRunes(cleanBriefExcerpt(input.TaskTitle), 80)
	taskDescription := clipRunes(cleanBriefExcerpt(input.TaskDescription), 200)

	if input.AgentKey == store.ResearchAgentKey {
		content := fmt.Sprintf("## 调研素材｜%s\n\n> 项目简报 v%d：%s\n\n### 关键发现\n- 围绕「%s」，先梳理事实现状、关键参与方与公开可核对的典型做法。\n- 关注统计口径和时间范围，区分长期趋势与短期波动；本素材只是待审核笔记。\n- 具体任务说明：%s\n\n### 可引用线索\n- 优先收集可追溯的公开报告、论文与官方资料，并记录发布机构与日期。\n- 待核实：本 Mock 输出不连接外部搜索，不包含真实链接或虚构统计数据；引用需由人工作业补充与查证。\n\n### 给写作同学的提醒\n- 与「%s」相关的结论需交叉核对；无法确认的数字不要写成定论。\n",
			taskTitle, input.BriefVersion, goal, focus, fallbackText(taskDescription, "按任务描述收集资料。"), deliverable)
		return TaskAgentOutput{Content: clipRunes(content, 7800), Simulated: true}, nil
	}

	var b strings.Builder
	title := "## 调研报告草稿"
	if strings.Contains(input.TaskTitle, "校对") || strings.Contains(input.TaskTitle, "终稿") {
		title = "## 调研报告终稿（校对版）"
	}
	fmt.Fprintf(&b, "%s\n\n> 项目简报 v%d：%s\n\n", title, input.BriefVersion, goal)
	if input.PreviousContent != "" {
		fmt.Fprintf(&b, "> 本次为 v%d 修订，已根据退回意见调整。\n\n", input.PreviousRevisionNo+1)
		if input.ReviewComment != "" {
			fmt.Fprintf(&b, "**上轮退回意见：** %s\n\n", input.ReviewComment)
		}
	}
	fmt.Fprintf(&b, "### 摘要\n本稿围绕「%s」整理已批准素材，目标交付物为「%s」。\n\n", focus, deliverable)
	b.WriteString("### 主要发现\n")
	if len(input.ApprovedKnowledge) == 0 {
		b.WriteString("- 当前还没有可引用的已批准素材；本稿仅按项目简报组织结构，结论需在获得批准素材后补充。\n")
	} else {
		limit := len(input.ApprovedKnowledge)
		if limit > 4 {
			limit = 4
		}
		for _, item := range input.ApprovedKnowledge[:limit] {
			fmt.Fprintf(&b, "- 参考已批准材料《%s》v%d 整理要点；详细引用以该材料正文为准。\n", clipRunes(item.Title, 50), item.RevisionNo)
		}
	}
	b.WriteString("\n### 风险与后续建议\n- 核对数据口径、来源与时间范围，未确认内容明确标注“待核实”。\n- 提交人类审核前，请对照项目简报与约束逐项检查；只有批准后的版本才进入知识库。\n\n")
	b.WriteString("> 这是 Mock 写作校对 Agent 的固定结构样例，用于演示修订与审核流转，不代表真实研究结论。\n")
	if input.ReviewComment != "" {
		fmt.Fprintf(&b, "\n### 对退回意见的回应\n- 已针对“%s”调整本稿结构与表述，请审核者复核。\n", clipRunes(input.ReviewComment, 160))
	}
	return TaskAgentOutput{Content: clipRunes(b.String(), 7800), Simulated: true}, nil
}

func fallbackText(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func projectManagerSuccessReplyFor(input ProjectManagerInput, simulated bool) string {
	if simulated {
		return projectManagerSuccessReply(input)
	}
	return fmt.Sprintf("我已经根据项目简报 v%d 起草了任务方案草案：4 个任务，两路调研并行，随后汇合写作与校对。\n\n这是 AI 生成的草案，尚未生效。请到【任务方案】查看、调整并点击【确认任务方案】；确认前不会生成正式任务。", input.BriefVersion)
}

func taskAgentSuccessReply(input TaskAgentInput, revisionNo int, simulated bool) string {
	generation := "AI 生成"
	if simulated {
		generation = "模拟 Agent 输出"
	}
	return fmt.Sprintf("我已经完成任务「%s」，提交了《%s》修订 v%d 供审核（%s）。请到【文档】查看正文；只有人类批准后才会成为正式知识。",
		input.TaskTitle, input.TaskTitle, revisionNo, generation)
}

func taskAgentTaskStateFailureReply(taskTitle string) string {
	return fmt.Sprintf("任务「%s」已经不在进行中（可能已取消或被改派），这次产出没有保存。", taskTitle)
}

func taskAgentGenericFailureReply(taskTitle string) string {
	return fmt.Sprintf("这次没能完成任务「%s」。人类成员可以重新派发、改派或稍后再试。", taskTitle)
}

func taskAgentCancelledReply(taskTitle string) string {
	return fmt.Sprintf("已按人类请求取消任务「%s」的这次 Agent 运行，没有提交新修订。人类成员可以重试、改派或取消任务。", taskTitle)
}
