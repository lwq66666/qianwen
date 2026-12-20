package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Config 是服务运行所需的全部配置。所有敏感值只从环境变量读取，
// 仓库中不保存真实密钥。
type Config struct {
	Addr         string
	DatabaseDSN  string
	SessionTTL   time.Duration
	CookieSecure bool
	BcryptCost   int
	// AgentProvider 是内置 Agent 的模型运行时：mock 或 deepseek。
	// DeepSeek 的密钥只从环境变量/.env 读取，绝不写入仓库或响应。
	AgentProvider       string
	DeepSeekAPIKey      string
	DeepSeekBaseURL     string
	DeepSeekModel       string
	AgentRequestTimeout time.Duration
}

// LoadDotEnv 读取简单的 KEY=VALUE 文件，并且不覆盖已经存在的环境变量。
// 文件不存在不是错误；格式不正确的行会被忽略，方便本地开发。
func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
	return scanner.Err()
}

// Load 从环境变量构造配置，并校验/补全数据库连接串。
func Load() (Config, error) {
	cfg := Config{
		Addr:                envOr("APP_ADDR", "127.0.0.1:8080"),
		DatabaseDSN:         envOr("DATABASE_DSN", defaultDSN),
		SessionTTL:          7 * 24 * time.Hour,
		CookieSecure:        false,
		BcryptCost:          12,
		AgentProvider:       strings.ToLower(strings.TrimSpace(envOr("AGENT_PROVIDER", "mock"))),
		DeepSeekAPIKey:      strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")),
		DeepSeekBaseURL:     strings.TrimRight(envOr("DEEPSEEK_BASE_URL", "https://api.deepseek.com"), "/"),
		DeepSeekModel:       envOr("DEEPSEEK_MODEL", "deepseek-chat"),
		AgentRequestTimeout: 90 * time.Second,
	}

	if cfg.Addr == "" {
		return Config{}, errors.New("APP_ADDR 不能为空")
	}

	if raw := os.Getenv("SESSION_TTL"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("SESSION_TTL 格式不正确: %w", err)
		}
		if d < time.Hour || d > 30*24*time.Hour {
			return Config{}, errors.New("SESSION_TTL 必须在 1h 到 720h 之间")
		}
		cfg.SessionTTL = d
	}

	if raw := os.Getenv("COOKIE_SECURE"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("COOKIE_SECURE 必须是 true 或 false: %w", err)
		}
		cfg.CookieSecure = v
	}

	if raw := os.Getenv("BCRYPT_COST"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 4 || v > 14 {
			return Config{}, errors.New("BCRYPT_COST 必须是 4 到 14 之间的整数")
		}
		cfg.BcryptCost = v
	}

	if cfg.AgentProvider != "mock" && cfg.AgentProvider != "deepseek" {
		return Config{}, errors.New("AGENT_PROVIDER 只能是 mock 或 deepseek")
	}
	if cfg.AgentProvider == "deepseek" && cfg.DeepSeekAPIKey == "" {
		return Config{}, errors.New("AGENT_PROVIDER=deepseek 时必须设置 DEEPSEEK_API_KEY")
	}
	if raw := os.Getenv("AGENT_REQUEST_TIMEOUT"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("AGENT_REQUEST_TIMEOUT 格式不正确: %w", err)
		}
		if d < 10*time.Second || d > 300*time.Second {
			return Config{}, errors.New("AGENT_REQUEST_TIMEOUT 必须在 10s 到 300s 之间")
		}
		cfg.AgentRequestTimeout = d
	}

	dsn, err := normalizeDSN(cfg.DatabaseDSN)
	if err != nil {
		return Config{}, err
	}
	cfg.DatabaseDSN = dsn
	return cfg, nil
}

const defaultDSN = "tongzhou:tongzhou_dev@tcp(127.0.0.1:3307)/tongzhou?parseTime=true&loc=UTC&charset=utf8mb4"

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// normalizeDSN 固定与代码一致的会话时区/时间解析选项，避免出现
// “写入 UTC、读出却当成本地时间”的隐蔽错误。
func normalizeDSN(raw string) (string, error) {
	dsn, err := mysql.ParseDSN(raw)
	if err != nil {
		return "", fmt.Errorf("DATABASE_DSN 格式不正确: %w", err)
	}
	if dsn.DBName == "" {
		return "", errors.New("DATABASE_DSN 必须包含数据库名")
	}
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	dsn.MultiStatements = false
	dsn.InterpolateParams = false
	if dsn.Timeout == 0 {
		dsn.Timeout = 5 * time.Second
	}
	if dsn.ReadTimeout == 0 {
		dsn.ReadTimeout = 10 * time.Second
	}
	if dsn.WriteTimeout == 0 {
		dsn.WriteTimeout = 10 * time.Second
	}
	if dsn.Params == nil {
		dsn.Params = map[string]string{}
	}
	if _, ok := dsn.Params["charset"]; !ok {
		dsn.Params["charset"] = "utf8mb4"
	}
	dsn.Params["time_zone"] = "'+00:00'"
	return dsn.FormatDSN(), nil
}
