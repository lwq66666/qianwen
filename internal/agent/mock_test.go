package agent

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMockProjectManagerDraftIsDeterministicAndBounded(t *testing.T) {
	input := ProjectManagerInput{
		ProjectName: "边界测试", BriefRevisionID: 7, BriefVersion: 3,
		Goal: strings.Repeat("目标", 200), FocusAreas: strings.Repeat("重", 600),
		Deliverables: strings.Repeat("交", 600), DueDate: "2026-12-31",
	}
	runner := MockProjectManager{}
	first, err := runner.Draft(context.Background(), input)
	if err != nil {
		t.Fatalf("Draft returned error: %v", err)
	}
	second, err := runner.Draft(context.Background(), input)
	if err != nil {
		t.Fatalf("second Draft returned error: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("Mock project manager output must be deterministic")
	}
	if !first.Simulated || len(first.Items) != 4 || first.Summary == "" {
		t.Fatalf("unexpected mock output metadata: %+v", first)
	}
	wantTitles := []string{"搜集行业现状素材", "搜集技术趋势与风险素材", "撰写调研报告草稿", "校对并生成终稿"}
	wantDeps := [][]string{{}, {}, {"pm_1", "pm_2"}, {"pm_3"}}
	for i, item := range first.Items {
		if item.Title != wantTitles[i] {
			t.Errorf("item %d title = %q, want %q", i, item.Title, wantTitles[i])
		}
		if !reflect.DeepEqual(item.DependsOn, wantDeps[i]) {
			t.Errorf("item %d dependsOn = %v, want %v", i, item.DependsOn, wantDeps[i])
		}
		if item.AssigneeUserID != nil {
			t.Errorf("item %d should be unassigned in the mock draft", i)
		}
		if utf8.RuneCountInString(item.Title) > 80 || utf8.RuneCountInString(item.Description) > 500 {
			t.Errorf("item %d exceeds plan limits: title=%d desc=%d", i,
				utf8.RuneCountInString(item.Title), utf8.RuneCountInString(item.Description))
		}
	}
	if first.Items[3].DueDate == nil || *first.Items[3].DueDate != "2026-12-31" {
		t.Fatalf("final task should inherit brief due date: %+v", first.Items[3])
	}
	if first.Items[0].DueDate != nil {
		t.Fatalf("only the final mock task should have a due date: %+v", first.Items[0])
	}
	if !strings.Contains(first.Summary, "v3") || !strings.Contains(first.Summary, "模拟") {
		t.Fatalf("summary should identify simulated output and brief version: %q", first.Summary)
	}
}
