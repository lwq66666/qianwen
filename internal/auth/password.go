package auth

import (
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const MaxPasswordBytes = 72

// HashPassword 使用 bcrypt 生成加盐哈希。数据库只保存哈希，不保存明文。
func HashPassword(password string, cost int) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func VerifyPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// PasswordProblem 返回给用户可读的密码规则错误；空字符串表示通过。
func PasswordProblem(password string) string {
	if len(password) > MaxPasswordBytes {
		return "密码过长，最多 72 个字节（通常约 72 个英文字符）"
	}
	if utf8.RuneCountInString(password) < 8 {
		return "密码至少需要 8 位"
	}
	hasLetter, hasDigit := false, false
	for _, r := range password {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return "密码需要同时包含字母和数字"
	}
	return ""
}
