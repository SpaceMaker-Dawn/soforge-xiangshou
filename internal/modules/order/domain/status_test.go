package domain

import "testing"

func TestStatusMachineWhitelist(t *testing.T) {
	allowed := [][2]Status{
		{StatusDraft, StatusPendingPay},
		{StatusPendingPay, StatusPaid},
		{StatusPaid, StatusDispatching},
		{StatusDispatching, StatusAssigned},
		{StatusAssigned, StatusAccepted},
		{StatusAssigned, StatusDispatching},
		{StatusAccepted, StatusDispatching},
		{StatusAccepted, StatusEnRoute},
		{StatusEnRoute, StatusInService},
		{StatusInService, StatusPendingConfirm},
		{StatusInService, StatusCompleted}, // audited force-complete exception
		{StatusPendingConfirm, StatusCompleted},
		{StatusRefunding, StatusRefunded},
		{StatusAfterSales, StatusCompleted},
	}
	for _, p := range allowed {
		if !CanTransition(p[0], p[1]) {
			t.Fatalf("expected %s -> %s allowed", p[0], p[1])
		}
	}
	denied := [][2]Status{
		{StatusCompleted, StatusCancelled},
		{StatusCancelled, StatusPaid},
		{StatusPaid, StatusCompleted},
		{StatusDraft, StatusDispatching},
		{StatusDispatching, StatusAccepted},
		{Status("UNKNOWN"), StatusPaid},
	}
	for _, p := range denied {
		if CanTransition(p[0], p[1]) {
			t.Fatalf("expected %s -> %s denied", p[0], p[1])
		}
	}
	if _, ok := ParseStatus("DISPATCHING"); !ok {
		t.Fatal("ParseStatus(DISPATCHING) failed")
	}
	if _, ok := ParseStatus("dispatching"); ok {
		t.Fatal("ParseStatus must be case-sensitive")
	}
}
