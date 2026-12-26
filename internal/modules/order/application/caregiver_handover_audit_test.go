package application

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"unicode/utf8"

	"guard-care/internal/modules/order/domain"
	"guard-care/internal/shared/kernel/actor"
	"guard-care/internal/shared/kernel/errs"
)

// handoverAudits filters the fake's audit list down to the ORDER_HANDOVER slice under test.
func handoverAudits(f *fulfilFake) []AuditEntry {
	out := make([]AuditEntry, 0, 1)
	for _, e := range f.audits {
		if e.Action == handoverAuditAction {
			out = append(out, e)
		}
	}
	return out
}

// TestCaregiverHandoverAuditStampedOnce locks the C 段 adjudication ③: submitting the handover sheet
// produces exactly one ORDER_HANDOVER audit row for the winning write, and neither a replay under the
// same Idempotency-Key nor a fresh retry after success may stamp a second one.
func TestCaregiverHandoverAuditStampedOnce(t *testing.T) {
	ctx := context.Background()
	svc, f, p := newFulfilFixture(t)
	checkedIn(t, svc, f, p)

	note := "患者已交班给家属，用药清单见附件"
	raw := []byte(`{"orderId":"ord-1","note":"` + note + `","notifyWay":"已电话汇报"}`)
	hash := hashOf(raw)
	body, err := svc.SubmitHandover(ctx, p, "ord-1", "key-1", hash,
		HandoverInput{Note: note, NotifyWay: "已电话汇报"}, RequestMeta{RequestID: "req-a"})
	if err != nil {
		t.Fatalf("handover failed: %v", err)
	}
	var dto CaregiverTaskDTO
	if err := json.Unmarshal(body, &dto); err != nil {
		t.Fatalf("stored body: %v", err)
	}

	stamped := handoverAudits(f)
	if len(stamped) != 1 {
		t.Fatalf("one submission must stamp exactly one audit, got %d: %+v", len(stamped), stamped)
	}
	e := stamped[0]
	if e.Actor.Type != actor.TypeCaregiver {
		t.Fatalf("audit actor_type must be CAREGIVER, got %s", e.Actor.Type)
	}
	// actor_id / actor_name are write-time snapshots of the account, per AGENTS.md §6.
	if e.Actor.ID != p.UserID || e.Actor.Name != p.Name {
		t.Fatalf("audit actor snapshot must come from the principal: %+v vs %+v", e.Actor, p)
	}
	if e.Resource != "order" || e.ResourceID != "ord-1" || e.CountyID == "" {
		t.Fatalf("unexpected audit resource/county: %+v", e)
	}
	if e.RequestID != "req-a" {
		t.Fatalf("audit must carry the request id, got %q", e.RequestID)
	}
	if e.Detail["recordId"] == "" || e.Detail["recordId"] != f.recordRaw["ord-1"].ID {
		t.Fatalf("audit recordId must point at the service record, got %+v", e.Detail)
	}
	if e.Detail["notifyWay"] != "已电话汇报" {
		t.Fatalf("unexpected notifyWay in audit detail: %+v", e.Detail)
	}
	if got := e.Detail["noteRunes"]; got != utf8.RuneCountInString(note) {
		t.Fatalf("noteRunes must be the rune count of the note, got %v want %d", got, utf8.RuneCountInString(note))
	}
	// The note text itself must stay out of the audit trail (it carries care details).
	for k, v := range e.Detail {
		if s, ok := v.(string); ok && k != "recordId" && k != "notifyWay" && len(s) > 40 {
			t.Fatalf("audit detail must not carry long free text: %s=%q", k, s)
		}
	}
	if _, ok := e.Detail["note"]; ok {
		t.Fatal("the handover note must not be copied into the audit row")
	}
	total, _ := e.Detail["taskTotal"].(int)
	done, _ := e.Detail["taskDone"].(int)
	if total <= 0 || done < 0 || done > total {
		t.Fatalf("task counters must be coherent, got done=%v total=%v", e.Detail["taskDone"], e.Detail["taskTotal"])
	}

	// Replay: byte-identical answer, no second stamp.
	if _, err := svc.SubmitHandover(ctx, p, "ord-1", "key-1", hash,
		HandoverInput{Note: note, NotifyWay: "已电话汇报"}, RequestMeta{RequestID: "req-b"}); err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	if again := handoverAudits(f); len(again) != 1 {
		t.Fatalf("an idempotent replay must not stamp a second audit, got %d", len(again))
	}

	// A new key after success is a state refusal, and still must not stamp.
	note2 := "再次提交交接单的尝试"
	_, err = svc.SubmitHandover(ctx, p, "ord-1", "key-2", hashOf([]byte(note2)),
		HandoverInput{Note: note2, NotifyWay: "已电话汇报"}, RequestMeta{RequestID: "req-c"})
	wantAppCode(t, err, errs.CodeOrderStateInvalid, http.StatusUnprocessableEntity)
	if again := handoverAudits(f); len(again) != 1 {
		t.Fatalf("a refused handover must not stamp an audit, got %d", len(again))
	}
	if f.orders["ord-1"].Status != string(domain.StatusPendingConfirm) {
		t.Fatalf("the refusal must leave the order where the winner put it, got %s", f.orders["ord-1"].Status)
	}
}
