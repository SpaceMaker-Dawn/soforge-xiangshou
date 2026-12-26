package domain

import "testing"

func TestNormalizeAndValidateCustomerEmail(t *testing.T) {
	if got := NormalizeEmail("  Chen.XiaoYan@Example.COM "); got != "chen.xiaoyan@example.com" {
		t.Fatalf("NormalizeEmail = %q", got)
	}
	valid := []string{"a@b.com", "chen.xiaoyan@example.com", "user+tag@sub.example.cn"}
	for _, e := range valid {
		if !ValidCustomerEmail(e) {
			t.Fatalf("expected valid: %q", e)
		}
	}
	invalid := []string{"", "a@b", "bad-email", "a b@c.com", "@example.com", "a@.com", "a@" + string(make([]byte, 130))}
	for _, e := range invalid {
		if ValidCustomerEmail(e) {
			t.Fatalf("expected invalid: %q", e)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	cases := map[string]string{
		"chen.xiaoyan@example.com": "ch***@example.com",
		"a@b.com":                  "a***@b.com",
		"invalid":                  "invalid",
		"":                         "",
	}
	for in, want := range cases {
		if got := MaskEmail(in); got != want {
			t.Fatalf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}
