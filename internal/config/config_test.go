package config

import (
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestLoadNormalizesDatabaseDSN(t *testing.T) {
	t.Setenv("DATABASE_DSN", "user:pass@tcp(db.example:3306)/app?parseTime=false&loc=Local")
	t.Setenv("SESSION_TTL", "2h")
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("BCRYPT_COST", "4")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SessionTTL != 2*time.Hour || !cfg.CookieSecure || cfg.BcryptCost != 4 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	dsn, err := mysql.ParseDSN(cfg.DatabaseDSN)
	if err != nil {
		t.Fatal(err)
	}
	if !dsn.ParseTime || dsn.Loc != time.UTC || dsn.MultiStatements || dsn.InterpolateParams {
		t.Fatalf("unsafe DSN options survived normalization: %+v", dsn)
	}
	if dsn.Params["time_zone"] != "'+00:00'" {
		t.Fatalf("DSN connection params not normalized: %v", dsn.Params)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	t.Setenv("SESSION_TTL", "1s")
	if _, err := Load(); err == nil {
		t.Fatal("expected short session TTL to be rejected")
	}
	t.Setenv("SESSION_TTL", "1h")
	t.Setenv("BCRYPT_COST", "3")
	if _, err := Load(); err == nil {
		t.Fatal("expected low bcrypt cost to be rejected")
	}
	t.Setenv("BCRYPT_COST", "12")
	t.Setenv("DATABASE_DSN", "not a dsn")
	if _, err := Load(); err == nil {
		t.Fatal("expected malformed DSN to be rejected")
	}
}

func TestLoadAgentProviderSettings(t *testing.T) {
	t.Setenv("AGENT_PROVIDER", "")
	t.Setenv("DEEPSEEK_API_KEY", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentProvider != "mock" || cfg.DeepSeekAPIKey != "" || cfg.AgentRequestTimeout != 90*time.Second {
		t.Fatalf("unexpected default agent config: %+v", cfg)
	}

	t.Setenv("AGENT_PROVIDER", "deepseek")
	if _, err := Load(); err == nil {
		t.Fatal("expected deepseek without API key to be rejected")
	}
	t.Setenv("DEEPSEEK_API_KEY", "test-placeholder-not-a-real-key")
	t.Setenv("DEEPSEEK_BASE_URL", "https://api.example.test/")
	t.Setenv("DEEPSEEK_MODEL", "deepseek-chat")
	t.Setenv("AGENT_REQUEST_TIMEOUT", "45s")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentProvider != "deepseek" || cfg.DeepSeekAPIKey != "test-placeholder-not-a-real-key" ||
		cfg.DeepSeekBaseURL != "https://api.example.test" || cfg.DeepSeekModel != "deepseek-chat" ||
		cfg.AgentRequestTimeout != 45*time.Second {
		t.Fatalf("unexpected deepseek config: %+v", cfg)
	}

	t.Setenv("AGENT_PROVIDER", "other")
	if _, err := Load(); err == nil {
		t.Fatal("expected unknown agent provider to be rejected")
	}
	t.Setenv("AGENT_PROVIDER", "deepseek")
	t.Setenv("AGENT_REQUEST_TIMEOUT", "1s")
	if _, err := Load(); err == nil {
		t.Fatal("expected too-short agent timeout to be rejected")
	}
}
