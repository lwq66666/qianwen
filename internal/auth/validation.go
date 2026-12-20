package auth

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	usernameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{2,19}$`)
	emailRE    = regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9]([a-z0-9\-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9\-]*[a-z0-9])?)*\.[a-z]{2,}$`)
)

// RegisterInput 是注册接口的原始输入。
type RegisterInput struct {
	Username    string `json:"username"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

// NormalizeRegister 做大小写/空白归一化。密码不做 trim。
func NormalizeRegister(in RegisterInput) RegisterInput {
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	return in
}

// ValidateRegister 返回字段名到错误信息的映射，供 API 一次性返回所有表单错误。
func ValidateRegister(in RegisterInput) map[string]string {
	fields := make(map[string]string)
	if !usernameRE.MatchString(in.Username) {
		fields["username"] = "用户名需以字母开头，3–20 位，只能包含小写字母、数字和下划线"
	}
	if len(in.Email) > 254 || !emailRE.MatchString(in.Email) {
		fields["email"] = "请输入有效的邮箱地址"
	}
	displayLen := utf8.RuneCountInString(in.DisplayName)
	if displayLen < 1 || displayLen > 30 {
		fields["displayName"] = "昵称需为 1–30 个字符"
	}
	if msg := PasswordProblem(in.Password); msg != "" {
		fields["password"] = msg
	}
	return fields
}

// LoginInput 是登录接口的原始输入。account 可为用户名或邮箱。
type LoginInput struct {
	Account  string `json:"account"`
	Password string `json:"password"`
}

func NormalizeLogin(in LoginInput) LoginInput {
	in.Account = strings.ToLower(strings.TrimSpace(in.Account))
	return in
}

func ValidateLogin(in LoginInput) map[string]string {
	fields := make(map[string]string)
	if in.Account == "" {
		fields["account"] = "请输入用户名或邮箱"
	}
	if in.Password == "" {
		fields["password"] = "请输入密码"
	}
	return fields
}
