package domain

import (
	"strings"
	"unicode"
)

// PasswordPolicyError returns an empty string when the password satisfies policy:
// 8-64 chars, contains at least one letter and one digit, no whitespace.
func PasswordPolicyError(pwd string) string {
	if len(pwd) < 8 || len(pwd) > 64 {
		return "密码长度需为 8–64 位"
	}
	hasLetter, hasDigit := false, false
	for _, r := range pwd {
		switch {
		case unicode.IsSpace(r):
			return "密码不能包含空格"
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return "密码需同时包含字母与数字"
	}
	return ""
}

func NormalizeUsername(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
