package fee

import "testing"

// TestCents 的用例自 settlement/application/service_test.go 的 TestFeeCents 原样迁入，
// 断言的是同一算式（基数 × bps / 10000 四舍五入到分）；新增 0/越界费率两例。
func TestCents(t *testing.T) {
	cases := []struct {
		base int64
		bps  int
		want int64
	}{
		{0, 2000, 0}, {10000, 2000, 2000}, {12800, 2000, 2560}, {12800, 3000, 3840}, {999, 2000, 200},
		{12800, 0, 0}, {12800, 9999, 12799}, {-100, 2000, 0},
	}
	for _, c := range cases {
		if got := Cents(c.base, c.bps); got != c.want {
			t.Fatalf("Cents(%d,%d)=%d want %d", c.base, c.bps, got, c.want)
		}
	}
}

// TestCentsRoundsHalfUp 锁「四舍五入」而非截断：250 分 × 2000bps = 50 分整，
// 249 分 → 49.8 分须进位到 50；248 分 → 49.6 分同样进位。截断实现会在这里变红。
func TestCentsRoundsHalfUp(t *testing.T) {
	if got := Cents(249, 2000); got != 50 {
		t.Fatalf("Cents(249,2000)=%d want 50 (half-up)", got)
	}
	if got := Cents(247, 2000); got != 49 {
		t.Fatalf("Cents(247,2000)=%d want 49", got)
	}
}

func TestValidBps(t *testing.T) {
	for _, c := range []struct {
		bps  int
		want bool
	}{{0, true}, {2000, true}, {9999, true}, {10000, false}, {-1, false}} {
		if got := ValidBps(c.bps); got != c.want {
			t.Fatalf("ValidBps(%d)=%v want %v", c.bps, got, c.want)
		}
	}
}

// TestAccrualBaseCents 覆盖 docs/数据库设计.md §3.8.5 的三条折算：未足额实收按比例、
// 有退款再扣退款、以及 totalCents 缺失时不报错。
func TestAccrualBaseCents(t *testing.T) {
	cases := []struct {
		name                           string
		service, total, paid, refunded int64
		want                           int64
	}{
		{"足额支付无退款", 12800, 12800, 12800, 0, 12800},
		{"只付一半按比例", 12800, 12800, 6400, 0, 6400},
		{"付全退三成", 10000, 10000, 10000, 3000, 7000},
		{"先按比例再扣退款", 10000, 10000, 5000, 1000, 4500},
		{"无应付依据直接用服务行", 12800, 0, 0, 0, 12800},
		{"退款超过应付归零", 10000, 10000, 10000, 12000, 0},
		{"服务行为零", 0, 12800, 12800, 0, 0},
	}
	for _, c := range cases {
		if got := AccrualBaseCents(c.service, c.total, c.paid, c.refunded); got != c.want {
			t.Errorf("AccrualBaseCents(%s)=%d want %d", c.name, got, c.want)
		}
	}
}

func TestPercentLabel(t *testing.T) {
	cases := []struct {
		bps  int
		want string
	}{{0, "0"}, {1, "0.01"}, {100, "1"}, {1050, "10.5"}, {2000, "20"}, {9999, "99.99"}, {-5, "0"}}
	for _, c := range cases {
		if got := PercentLabel(c.bps); got != c.want {
			t.Errorf("PercentLabel(%d)=%q want %q", c.bps, got, c.want)
		}
	}
}
