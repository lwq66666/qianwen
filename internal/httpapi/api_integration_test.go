package httpapi_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tongzhou.local/app/internal/config"
	"tongzhou.local/app/internal/database"
	"tongzhou.local/app/internal/httpapi"
)

var (
	testCfg   config.Config
	testDB    *sql.DB
	testReady bool
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn != "" {
		_ = os.Setenv("DATABASE_DSN", dsn)
		_ = os.Setenv("BCRYPT_COST", "4") // keep bcrypt fast in tests
		_ = os.Setenv("SESSION_TTL", "1h")
		_ = os.Setenv("COOKIE_SECURE", "false")

		cfg, err := config.Load()
		if err != nil {
			fmt.Fprintln(os.Stderr, "load test config:", err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		db, err := database.Open(ctx, cfg.DatabaseDSN)
		if err == nil {
			err = database.Migrate(ctx, db)
		}
		cancel()
		if err != nil {
			fmt.Fprintln(os.Stderr, "prepare test database:", err)
			os.Exit(1)
		}
		testCfg, testDB, testReady = cfg, db, true
	}

	code := m.Run()
	if testDB != nil {
		_ = testDB.Close()
	}
	os.Exit(code)
}

type testEnv struct {
	t    *testing.T
	base string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	if !testReady {
		t.Skip("TEST_DATABASE_DSN is not set; run scripts/test.ps1 to execute MySQL integration tests")
	}
	for _, table := range []string{"project_members", "projects", "sessions", "users"} {
		if _, err := testDB.Exec("DELETE FROM " + table); err != nil {
			t.Fatalf("clean %s: %v", table, err)
		}
	}
	static := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><title>同舟 test shell</title>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("// test asset")},
	}
	server, err := httpapi.New(testCfg, testDB, static)
	if err != nil {
		t.Fatalf("create API server: %v", err)
	}
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return &testEnv{t: t, base: httpServer.URL}
}

type apiClient struct {
	t    *testing.T
	base string
	http *http.Client
	jar  http.CookieJar
	csrf string
	user map[string]any
}

type apiResponse struct {
	Status  int
	Body    map[string]any
	Raw     []byte
	Header  http.Header
	Cookies []*http.Cookie
}

func (e *testEnv) newClient(t *testing.T) *apiClient {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &apiClient{t: t, base: e.base, jar: jar, http: &http.Client{Jar: jar}}
}

func (c *apiClient) request(method, path string, body any, csrf string) apiResponse {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	result := apiResponse{Status: resp.StatusCode, Raw: raw, Header: resp.Header.Clone(), Cookies: resp.Cookies()}
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &result.Body)
	}
	return result
}

func (c *apiClient) register(username, email, displayName, password string) apiResponse {
	c.t.Helper()
	resp := c.request(http.MethodPost, "/api/auth/register", map[string]any{
		"username": username, "email": email, "displayName": displayName, "password": password,
	}, "")
	requireStatus(c.t, resp, http.StatusCreated)
	data := responseData(c.t, resp)
	c.csrf = stringField(c.t, data, "csrfToken")
	c.user = mapField(c.t, data, "user")
	return resp
}

func requireStatus(t *testing.T, resp apiResponse, want int) {
	t.Helper()
	if resp.Status != want {
		t.Fatalf("status = %d, want %d; body = %s", resp.Status, want, resp.Raw)
	}
}

func responseData(t *testing.T, resp apiResponse) map[string]any {
	t.Helper()
	data, ok := resp.Body["data"].(map[string]any)
	if !ok {
		t.Fatalf("response does not contain object data: %s", resp.Raw)
	}
	return data
}

func errorPayload(t *testing.T, resp apiResponse) map[string]any {
	t.Helper()
	payload, ok := resp.Body["error"].(map[string]any)
	if !ok {
		t.Fatalf("response does not contain error object: %s", resp.Raw)
	}
	return payload
}

func requireError(t *testing.T, resp apiResponse, status int, code string) map[string]any {
	t.Helper()
	requireStatus(t, resp, status)
	payload := errorPayload(t, resp)
	if payload["code"] != code {
		t.Fatalf("error code = %v, want %s; body = %s", payload["code"], code, resp.Raw)
	}
	return payload
}

func stringField(t *testing.T, object map[string]any, key string) string {
	t.Helper()
	value, ok := object[key].(string)
	if !ok {
		t.Fatalf("field %q is not a string in %v", key, object)
	}
	return value
}

func mapField(t *testing.T, object map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := object[key].(map[string]any)
	if !ok {
		t.Fatalf("field %q is not an object in %v", key, object)
	}
	return value
}

func listField(t *testing.T, object map[string]any, key string) []any {
	t.Helper()
	value, ok := object[key].([]any)
	if !ok {
		t.Fatalf("field %q is not an array in %v", key, object)
	}
	return value
}

func TestRegisterMeLogoutLoginFlow(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient(t)

	resp := c.request(http.MethodGet, "/api/auth/me", nil, "")
	requireStatus(t, resp, http.StatusOK)
	if responseData(t, resp)["authenticated"] != false {
		t.Fatalf("fresh client should not be authenticated: %s", resp.Raw)
	}

	resp = c.register("LinXia", "LinXia@Example.COM", " 林夏 ", "study2026")
	data := responseData(t, resp)
	if data["csrfToken"] == "" || len(stringField(t, data, "csrfToken")) != 64 {
		t.Fatal("register did not return a CSRF token")
	}
	user := mapField(t, data, "user")
	if user["username"] != "linxia" || user["email"] != "linxia@example.com" || user["displayName"] != "林夏" {
		t.Fatalf("unexpected normalized user: %v", user)
	}
	if strings.Contains(string(resp.Raw), "study2026") || strings.Contains(string(resp.Raw), "password") {
		t.Fatalf("response leaked password material: %s", resp.Raw)
	}
	var setCookie string
	for _, value := range resp.Header.Values("Set-Cookie") {
		if strings.HasPrefix(value, "tz_session=") {
			setCookie = value
		}
	}
	for _, want := range []string{"HttpOnly", "SameSite=Lax", "Path=/", "Max-Age=3600"} {
		if !strings.Contains(setCookie, want) {
			t.Errorf("session cookie missing %q: %s", want, setCookie)
		}
	}
	if strings.Contains(setCookie, "study2026") {
		t.Fatal("password appeared in cookie")
	}

	var storedHash string
	if err := testDB.QueryRow(`SELECT password_hash FROM users WHERE username = 'linxia'`).Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash == "study2026" || !strings.HasPrefix(storedHash, "$2") {
		t.Fatalf("password was not stored as bcrypt hash: %q", storedHash)
	}

	resp = c.request(http.MethodGet, "/api/auth/me", nil, "")
	requireStatus(t, resp, http.StatusOK)
	me := responseData(t, resp)
	if me["authenticated"] != true || stringField(t, me, "csrfToken") != c.csrf {
		t.Fatalf("unexpected /me payload: %s", resp.Raw)
	}

	// 已登录并不代表写请求可以跳过 CSRF。
	requireError(t, c.request(http.MethodPost, "/api/auth/logout", nil, ""), http.StatusForbidden, "CSRF_INVALID")
	requireError(t, c.request(http.MethodPost, "/api/auth/logout", nil, strings.Repeat("0", 64)), http.StatusForbidden, "CSRF_INVALID")
	resp = c.request(http.MethodPost, "/api/auth/logout", nil, c.csrf)
	requireStatus(t, resp, http.StatusNoContent)
	if len(resp.Raw) != 0 {
		t.Fatalf("logout 204 should have empty body, got %q", resp.Raw)
	}
	resp = c.request(http.MethodGet, "/api/auth/me", nil, "")
	if responseData(t, resp)["authenticated"] != false {
		t.Fatal("logout did not invalidate the session")
	}

	// 即使把旧 Cookie 塞回来，服务端会话也已删除。
	baseURL, _ := url.Parse(env.base)
	oldCookies := []*http.Cookie{{Name: "tz_session", Value: "stale"}}
	for _, cookie := range c.jar.Cookies(baseURL) {
		if cookie.Name == "tz_session" {
			oldCookies[0] = cookie
		}
	}
	if oldCookies[0].Value == "stale" {
		// 浏览器 jar 已删 Cookie，这里直接对数据库确认旧会话不在了。
		var count int
		if err := testDB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil || count != 0 {
			t.Fatalf("sessions remain after logout: count=%d err=%v", count, err)
		}
	} else {
		c.jar.SetCookies(baseURL, oldCookies)
		resp = c.request(http.MethodGet, "/api/auth/me", nil, "")
		if responseData(t, resp)["authenticated"] != false {
			t.Fatal("logical session still valid after logout")
		}
	}

	requireError(t, c.request(http.MethodPost, "/api/auth/login", map[string]any{
		"account": "linxia", "password": "wrong-password-1",
	}, ""), http.StatusUnauthorized, "INVALID_CREDENTIALS")
	missing := c.request(http.MethodPost, "/api/auth/login", map[string]any{
		"account": "nobody@example.com", "password": "wrong-password-1",
	}, "")
	missingErr := requireError(t, missing, http.StatusUnauthorized, "INVALID_CREDENTIALS")
	if missingErr["message"] == "" {
		t.Fatal("login errors should have a generic user-facing message")
	}

	// 大小写/首尾空格归一化后仍可登录。
	resp = c.request(http.MethodPost, "/api/auth/login", map[string]any{
		"account": "  LINXIA ", "password": "study2026",
	}, "")
	requireStatus(t, resp, http.StatusOK)
	loginData := responseData(t, resp)
	newCSRF := stringField(t, loginData, "csrfToken")
	if newCSRF == c.csrf || newCSRF == "" {
		t.Fatal("a new login must create a new session with a new CSRF token")
	}
	c.csrf = newCSRF

	resp = c.request(http.MethodPost, "/api/auth/login", map[string]any{
		"account": "LINXIA@EXAMPLE.COM", "password": "study2026",
	}, "")
	requireStatus(t, resp, http.StatusOK)
}

func TestRegisterValidationAndDuplicates(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient(t)

	resp := c.request(http.MethodPost, "/api/auth/register", map[string]any{
		"username": "1bad", "email": "not-an-email", "displayName": "", "password": "short",
	}, "")
	payload := requireError(t, resp, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	fields := mapField(t, payload, "fields")
	for _, key := range []string{"username", "email", "displayName", "password"} {
		if fields[key] == nil || fields[key] == "" {
			t.Errorf("missing validation message for %s: %s", key, resp.Raw)
		}
	}

	requireError(t, c.request(http.MethodPost, "/api/auth/register", map[string]any{
		"username": "linxia", "email": "linxia@example.com", "displayName": "林夏", "password": "abcdefgh",
	}, ""), http.StatusUnprocessableEntity, "VALIDATION_ERROR")

	c.register("linxia", "linxia@example.com", "林夏", "study2026")
	other := env.newClient(t)
	resp = other.request(http.MethodPost, "/api/auth/register", map[string]any{
		"username": "LINXIA", "email": "other@example.com", "displayName": "另一人", "password": "study2026",
	}, "")
	fields = mapField(t, requireError(t, resp, http.StatusConflict, "ACCOUNT_TAKEN"), "fields")
	if fields["username"] == nil || fields["email"] != nil {
		t.Fatalf("unexpected duplicate username fields: %s", resp.Raw)
	}
	resp = other.request(http.MethodPost, "/api/auth/register", map[string]any{
		"username": "other_user", "email": "LINXIA@example.com", "displayName": "另一人", "password": "study2026",
	}, "")
	fields = mapField(t, requireError(t, resp, http.StatusConflict, "ACCOUNT_TAKEN"), "fields")
	if fields["email"] == nil || fields["username"] != nil {
		t.Fatalf("unexpected duplicate email fields: %s", resp.Raw)
	}

	// 未知字段、错误 Content-Type 和坏 JSON 都必须在业务处理前被拒绝。
	resp = other.request(http.MethodPost, "/api/auth/register", map[string]any{
		"username": "third_user", "email": "third@example.com", "displayName": "第三人", "password": "study2026",
		"isAdmin": true,
	}, "")
	requireError(t, resp, http.StatusBadRequest, "INVALID_JSON")

	req, _ := http.NewRequest(http.MethodPost, env.base+"/api/auth/login", strings.NewReader(`{"account":"a","password":"b"}`))
	req.Header.Set("Content-Type", "text/plain")
	rawResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain should be rejected with 415, got %d", rawResp.StatusCode)
	}
}

func TestProjectsMembersAndAuthorization(t *testing.T) {
	env := newTestEnv(t)
	owner := env.newClient(t)
	member := env.newClient(t)
	outsider := env.newClient(t)
	owner.register("owner_01", "owner@example.com", "组长林夏", "study2026")
	member.register("member_01", "member@example.com", "组员周舟", "study2026")
	outsider.register("outsider_01", "outside@example.com", "路人甲", "study2026")

	// 未登录和缺少 CSRF 的写请求均不能访问项目数据。
	anon := env.newClient(t)
	requireError(t, anon.request(http.MethodGet, "/api/projects", nil, ""), http.StatusUnauthorized, "AUTH_REQUIRED")
	requireError(t, owner.request(http.MethodPost, "/api/projects", map[string]any{"name": "X"}, ""), http.StatusForbidden, "CSRF_INVALID")
	requireError(t, owner.request(http.MethodPost, "/api/projects", map[string]any{"name": "X"}, "wrong"), http.StatusForbidden, "CSRF_INVALID")

	resp := owner.request(http.MethodPost, "/api/projects", map[string]any{"name": "  ", "description": ""}, owner.csrf)
	fields := mapField(t, requireError(t, resp, http.StatusUnprocessableEntity, "VALIDATION_ERROR"), "fields")
	if fields["name"] == nil {
		t.Fatalf("missing name validation: %s", resp.Raw)
	}

	resp = owner.request(http.MethodPost, "/api/projects", map[string]any{
		"name": "  人工智能行业   调研报告  ", "description": "  两周内完成 3000 字报告。 ",
	}, owner.csrf)
	requireStatus(t, resp, http.StatusCreated)
	project := responseData(t, resp)
	projectID := int64(project["id"].(float64))
	if project["name"] != "人工智能行业 调研报告" || project["description"] != "两周内完成 3000 字报告。" {
		t.Fatalf("project input was not normalized: %s", resp.Raw)
	}
	if project["role"] != "owner" || project["memberCount"] != float64(1) || project["ownerName"] != "组长林夏" {
		t.Fatalf("unexpected created project: %s", resp.Raw)
	}

	resp = owner.request(http.MethodGet, "/api/projects", nil, "")
	requireStatus(t, resp, http.StatusOK)
	projects := listField(t, responseData(t, resp), "projects")
	if len(projects) != 1 {
		t.Fatalf("owner should see 1 project, got %d", len(projects))
	}
	requireError(t, outsider.request(http.MethodGet, fmt.Sprintf("/api/projects/%d", projectID), nil, ""), http.StatusNotFound, "PROJECT_NOT_FOUND")

	resp = owner.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/members", projectID), map[string]any{
		"account": "  MEMBER_01 ",
	}, owner.csrf)
	requireStatus(t, resp, http.StatusCreated)
	memberData := responseData(t, resp)
	if memberData["role"] != "member" || memberData["displayName"] != "组员周舟" {
		t.Fatalf("unexpected added member: %s", resp.Raw)
	}
	memberID := int64(memberData["userId"].(float64))

	// 成员收到的是项目成员视图，不含邮箱、密码哈希等账号敏感字段。
	resp = member.request(http.MethodGet, fmt.Sprintf("/api/projects/%d", projectID), nil, "")
	requireStatus(t, resp, http.StatusOK)
	detail := responseData(t, resp)
	if mapField(t, detail, "project")["role"] != "member" || mapField(t, detail, "project")["memberCount"] != float64(2) {
		t.Fatalf("unexpected member project view: %s", resp.Raw)
	}
	members := listField(t, detail, "members")
	if len(members) != 2 || strings.Contains(string(resp.Raw), "@example.com") || strings.Contains(string(resp.Raw), "password") {
		t.Fatalf("member list leaked sensitive data or has wrong length: %s", resp.Raw)
	}
	if members[0].(map[string]any)["role"] != "owner" || members[1].(map[string]any)["role"] != "member" {
		t.Fatalf("members are not ordered owner-first: %s", resp.Raw)
	}

	// 重复添加、未注册账号、普通成员越权、外部成员访问。
	resp = owner.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/members", projectID), map[string]any{"account": "member_01"}, owner.csrf)
	fields = mapField(t, requireError(t, resp, http.StatusConflict, "ALREADY_MEMBER"), "fields")
	if fields["account"] == nil {
		t.Fatalf("ALREADY_MEMBER should identify the account field: %s", resp.Raw)
	}
	requireError(t, owner.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/members", projectID), map[string]any{"account": "ghost_404"}, owner.csrf), http.StatusNotFound, "USER_NOT_FOUND")
	requireError(t, member.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/members", projectID), map[string]any{"account": "outsider_01"}, member.csrf), http.StatusForbidden, "FORBIDDEN")
	requireError(t, owner.request(http.MethodPost, fmt.Sprintf("/api/projects/%d/members", projectID), map[string]any{"account": "outsider_01"}, ""), http.StatusForbidden, "CSRF_INVALID")

	// 负责人不可被移除；普通成员无权移除别人；负责人可以移除普通成员。
	ownerID := int64(owner.user["id"].(float64))
	requireError(t, owner.request(http.MethodDelete, fmt.Sprintf("/api/projects/%d/members/%d", projectID, ownerID), nil, owner.csrf), http.StatusUnprocessableEntity, "CANNOT_REMOVE_OWNER")
	requireError(t, member.request(http.MethodDelete, fmt.Sprintf("/api/projects/%d/members/%d", projectID, memberID), nil, member.csrf), http.StatusForbidden, "FORBIDDEN")
	requireStatus(t, owner.request(http.MethodDelete, fmt.Sprintf("/api/projects/%d/members/%d", projectID, memberID), nil, owner.csrf), http.StatusNoContent)
	requireError(t, owner.request(http.MethodDelete, fmt.Sprintf("/api/projects/%d/members/%d", projectID, memberID), nil, owner.csrf), http.StatusNotFound, "MEMBER_NOT_FOUND")
	requireError(t, member.request(http.MethodGet, fmt.Sprintf("/api/projects/%d", projectID), nil, ""), http.StatusNotFound, "PROJECT_NOT_FOUND")

	resp = owner.request(http.MethodGet, fmt.Sprintf("/api/projects/%d", projectID), nil, "")
	requireStatus(t, resp, http.StatusOK)
	detail = responseData(t, resp)
	if len(listField(t, detail, "members")) != 1 || mapField(t, detail, "project")["memberCount"] != float64(1) {
		t.Fatalf("removed member still visible: %s", resp.Raw)
	}
}

func TestOriginStaticFilesAndEnvelope(t *testing.T) {
	env := newTestEnv(t)

	resp := env.newClient(t).request(http.MethodGet, "/api/health", nil, "")
	requireStatus(t, resp, http.StatusOK)
	if responseData(t, resp)["database"] != "ok" || resp.Header.Get("Content-Security-Policy") == "" ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("health/security headers unexpected: headers=%v body=%s", resp.Header, resp.Raw)
	}
	requireError(t, env.newClient(t).request(http.MethodGet, "/api/not-a-real-endpoint", nil, ""), http.StatusNotFound, "NOT_FOUND")

	// 跨站 Origin 的写请求即使 Content-Type 正确也直接拒绝。
	req, _ := http.NewRequest(http.MethodPost, env.base+"/api/auth/login", strings.NewReader(`{"account":"a","password":"b"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	rawResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rawResp.Body.Close()
	body, _ := io.ReadAll(rawResp.Body)
	if rawResp.StatusCode != http.StatusForbidden || !strings.Contains(string(body), "CSRF_INVALID") {
		t.Fatalf("cross-origin write was not rejected: status=%d body=%s", rawResp.StatusCode, body)
	}

	req, _ = http.NewRequest(http.MethodGet, env.base+"/projects/123", nil)
	rawResp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(rawResp.Body)
	rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusOK || !strings.Contains(string(body), "同舟 test shell") {
		t.Fatalf("SPA fallback did not serve index: status=%d body=%s", rawResp.StatusCode, body)
	}

	req, _ = http.NewRequest(http.MethodGet, env.base+"/assets/missing.js", nil)
	rawResp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	rawResp.Body.Close()
	if rawResp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing asset should be 404, got %d", rawResp.StatusCode)
	}
}
