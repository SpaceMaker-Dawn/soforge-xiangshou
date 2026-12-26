package application

import "testing"

func TestIncidentFrozenCents(t *testing.T) {
	cases := []struct {
		total int64
		want  int64
	}{
		{0, 0}, {-100, 0}, {12800, 9600}, {10001, 7500},
	}
	for _, c := range cases {
		if got := incidentFrozenCents(c.total); got != c.want {
			t.Fatalf("incidentFrozenCents(%d) = %d, want %d", c.total, got, c.want)
		}
	}
}

func TestValidateIncidentInput(t *testing.T) {
	typ, level, desc, err := validateIncidentInput(IncidentInput{
		Type: " 身体不适 ", Level: " 较大 · 值班负责人牵头 ", Description: "  患者头晕并呕吐不止  ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if typ != "身体不适" || level != "较大 · 值班负责人牵头" || desc != "患者头晕并呕吐不止" {
		t.Fatalf("unexpected normalized values: %q %q %q", typ, level, desc)
	}
	bad := []IncidentInput{
		{Type: "", Level: "较大", Description: "患者头晕并呕吐"},
		{Type: "身体不适", Level: "", Description: "患者头晕并呕吐"},
		{Type: "身体不适", Level: "较大", Description: "太短"},
	}
	for i, in := range bad {
		if _, _, _, err := validateIncidentInput(in); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}
