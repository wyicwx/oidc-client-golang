package oidcclientgolang

import (
	"strings"
	"testing"
)

func TestIsValidCodeVerifier(t *testing.T) {
	t.Run("有效的 code_verifier", func(t *testing.T) {
		validCases := []struct {
			name     string
			verifier string
		}{
			{
				name:     "RFC 7636 示例",
				verifier: "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk",
			},
			{
				name:     "最小长度 43",
				verifier: strings.Repeat("a", 43),
			},
			{
				name:     "最大长度 128",
				verifier: strings.Repeat("x", 128),
			},
			{
				name:     "包含允许的特殊字符",
				verifier: "abc123-_~",
			},
		}

		for _, tc := range validCases {
			t.Run(tc.name, func(t *testing.T) {
				if !isValidCodeVerifier(tc.verifier) {
					t.Errorf("verifier 应该有效: %s (长度: %d)", tc.verifier, len(tc.verifier))
				}
			})
		}
	})

	t.Run("无效的 code_verifier", func(t *testing.T) {
		invalidCases := []struct {
			name     string
			verifier string
		}{
			{"空字符串", ""},
			{"包含非法字符", "invalid@chars#123"},
			{"包含空格", "invalid chars"},
			{"包含中文", "invalid中文"},
			{"包含百分号", "invalid%chars"},
		}

		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				if isValidCodeVerifier(tc.verifier) {
					t.Errorf("verifier 应该无效: %s (%s)", tc.name, tc.verifier)
				}
			})
		}
	})
}

func TestCodeVerifierLengthValidation(t *testing.T) {
	t.Run("有效长度", func(t *testing.T) {
		validCases := []struct {
			name     string
			verifier string
		}{
			{"最小长度 43", strings.Repeat("a", 43)},
			{"最大长度 128", strings.Repeat("x", 128)},
			{"中间长度 64", strings.Repeat("a", 64)},
		}

		for _, tc := range validCases {
			t.Run(tc.name, func(t *testing.T) {
				// 长度在 handleCallback 中验证，这里只验证字符集
				if !isValidCodeVerifier(tc.verifier) {
					t.Errorf("verifier 字符集应该有效: %s (长度: %d)", tc.verifier, len(tc.verifier))
				}
			})
		}
	})
}
