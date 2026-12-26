package application

import "testing"

func TestFeeCents(t *testing.T) {
	cases := []struct {
		gross int64
		bps   int
		want  int64
	}{
		{0, 2000, 0}, {10000, 2000, 2000}, {12800, 2000, 2560}, {12800, 3000, 3840}, {999, 2000, 200},
	}
	for _, c := range cases {
		if got := FeeCents(c.gross, c.bps); got != c.want {
			t.Fatalf("FeeCents(%d,%d)=%d want %d", c.gross, c.bps, got, c.want)
		}
	}
}
