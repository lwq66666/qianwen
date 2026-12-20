package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type capturedDeepSeekRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	ResponseFormat map[string]string `json:"response_format"`
	MaxTokens      int               `json:"max_tokens"`
}

func newDeepSeekTestServer(t *testing.T, handler func(call int, req capturedDeepSeekRequest) (int, string)) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Method != http.MethodPost {
			t.Errorf("unexpected DeepSeek request: %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-deepseek-key" {
			t.Errorf("unexpected Authorization header %q", got)
		}
		var req capturedDeepSeekRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		call := int(calls.Add(1))
		status, content := handler(call, req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status < 200 || status >= 300 {
			_, _ = w.Write([]byte(content))
			return
		}
		payload, _ := json.Marshal(map[string]any{
			"model":   "deepseek-chat-test",
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": content}}},
		})
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)
	return server, &calls
}

func TestDeepSeekDraftPlanAndRetryInvalidJSON(t *testing.T) {
	valid := `{"summary":"真实模型草案","items":[{"clientKey":"pm_1","title":"现状调研","description":"收集资料","dependsOn":[]},{"clientKey":"pm_2","title":"趋势调研","description":"补充趋势","dependsOn":[]},{"clientKey":"pm_3","title":"撰写草稿","description":"汇总","dependsOn":["pm_1","pm_2"]},{"clientKey":"pm_4","title":"校对终稿","description":"定稿","dependsOn":["pm_3"]}]}`
	var sawValidRequest bool
	server, calls := newDeepSeekTestServer(t, func(call int, req capturedDeepSeekRequest) (int, string) {
		if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
			t.Errorf("unexpected messages structure: %+v", req.Messages)
		}
		if !strings.Contains(req.Messages[0].Content, "项目经理 Agent") || !strings.Contains(req.Messages[1].Content, "项目简报") {
			t.Errorf("prompts missing expected role/brief text")
		}
		if req.ResponseFormat["type"] != "json_object" || req.Model != "deepseek-chat" || req.MaxTokens != 3000 {
			t.Errorf("unexpected request parameters: %+v", req)
		}
		if call == 1 {
			return http.StatusOK, "这不是 JSON"
		}
		sawValidRequest = true
		return http.StatusOK, valid
	})
	runner := NewDeepSeekTeamRunner(DeepSeekConfig{APIKey: "test-deepseek-key", BaseURL: server.URL, Model: "deepseek-chat", Timeout: 5 * time.Second})
	if runner.Simulated() {
		t.Fatal("DeepSeek runner must not be simulated")
	}
	out, err := runner.Draft(context.Background(), ProjectManagerInput{
		ProjectName: "示例项目", BriefVersion: 2, Goal: "完成调研报告", FocusAreas: "行业现状", Deliverables: "报告终稿",
	})
	if err != nil {
		t.Fatalf("Draft returned error: %v", err)
	}
	if calls.Load() != 2 || !sawValidRequest {
		t.Fatalf("expected first invalid JSON to be retried once; calls=%d", calls.Load())
	}
	if out.Simulated || out.Model != "deepseek-chat-test" || len(out.Items) != 4 || out.Items[2].DependsOn[1] != "pm_2" {
		t.Fatalf("unexpected DeepSeek plan output: %+v", out)
	}
}

func TestDeepSeekDraftTaskAndErrorDoesNotLeakKey(t *testing.T) {
	server, calls := newDeepSeekTestServer(t, func(call int, req capturedDeepSeekRequest) (int, string) {
		if !strings.Contains(req.Messages[0].Content, "调研 Agent") || !strings.Contains(req.Messages[1].Content, "已批准的团队知识") ||
			!strings.Contains(req.Messages[0].Content, "待核实") {
			t.Errorf("research prompt missing role/approved-knowledge/caution: %s", req.Messages[1].Content)
		}
		return http.StatusOK, `{"content":"# 调研素材\n\n- 已核实的公开信息需人工查证；待核实。"}`
	})
	runner := NewDeepSeekTeamRunner(DeepSeekConfig{APIKey: "test-deepseek-key", BaseURL: server.URL, Model: "deepseek-chat", Timeout: 5 * time.Second})
	out, err := runner.DraftTask(context.Background(), TaskAgentInput{
		ProjectName: "示例项目", BriefVersion: 1, Goal: "调研报告", TaskTitle: "搜集行业现状", AgentKey: "research_agent",
		ApprovedKnowledge: []KnowledgeExcerpt{{DocumentID: 1, Title: "已批准材料", RevisionNo: 1, Content: "批准内容"}},
	})
	if err != nil {
		t.Fatalf("DraftTask returned error: %v", err)
	}
	if out.Simulated || out.Model != "deepseek-chat-test" || !strings.Contains(out.Content, "调研素材") || calls.Load() != 1 {
		t.Fatalf("unexpected DeepSeek task output: %+v calls=%d", out, calls.Load())
	}

	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid key"}}`))
	}))
	defer failServer.Close()
	failing := NewDeepSeekTeamRunner(DeepSeekConfig{APIKey: "test-deepseek-key", BaseURL: failServer.URL, Model: "deepseek-chat", Timeout: time.Second})
	if _, err := failing.Draft(context.Background(), ProjectManagerInput{ProjectName: "x", BriefVersion: 1, Goal: "y"}); err == nil {
		t.Fatal("expected HTTP 401 to return an error")
	} else if strings.Contains(err.Error(), "test-deepseek-key") {
		t.Fatalf("error leaked API key: %v", err)
	}
}
