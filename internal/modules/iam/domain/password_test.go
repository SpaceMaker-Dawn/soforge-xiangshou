package domain

import "testing"

func TestPasswordPolicyError(t *testing.T) {
	cases := []struct {
		pwd string
		ok  bool
	}{
		{"Admin@12345", false},
		{"abc12345", false},
		{"abcdefgh", true},
		{"12345678", true},
		{"Ab1", true},
		{"has space1", true},
		{"", true},
	}
	for _, c := range cases {
		got := PasswordPolicyError(c.pwd) != ""
		if got != c.ok {
			t.Fatalf("pwd %q: error=%v want error=%v", c.pwd, got, c.ok)
		}
	}
}
