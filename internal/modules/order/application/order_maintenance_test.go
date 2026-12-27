package application

import (
	"context"
	"testing"
)

type fakeMaintStore struct {
	expired      []OfferExpiry
	expireCalled int
	candidates   []AutoConfirmCandidate
	confirmed    []string
	win          map[string]bool
}

func (f *fakeMaintStore) ExpireOffers(context.Context, int64, int) ([]OfferExpiry, error) {
	f.expireCalled++
	return f.expired, nil
}
func (f *fakeMaintStore) PendingAutoConfirm(context.Context, int64, int) ([]AutoConfirmCandidate, error) {
	return f.candidates, nil
}
func (f *fakeMaintStore) AutoConfirm(_ context.Context, orderID string, _ int, _ int64) (bool, error) {
	if f.win != nil && !f.win[orderID] {
		return false, nil
	}
	f.confirmed = append(f.confirmed, orderID)
	return true, nil
}

func TestOrderMaintenanceSweeps(t *testing.T) {
	store := &fakeMaintStore{
		expired:    []OfferExpiry{{AssignmentID: "a1", OrderID: "o1"}, {AssignmentID: "a2", OrderID: "o2"}},
		candidates: []AutoConfirmCandidate{{OrderID: "o3", Version: 2}, {OrderID: "o4", Version: 1}},
		win:        map[string]bool{"o3": true, "o4": false},
	}
	hooks := 0
	svc := NewOrderMaintenanceService(store, func(context.Context, string) { hooks++ })
	n, err := svc.ExpireOffers(context.Background())
	if err != nil || n != 2 || store.expireCalled != 1 {
		t.Fatalf("ExpireOffers = %d,%v calls=%d", n, err, store.expireCalled)
	}
	done, err := svc.AutoConfirm(context.Background())
	if err != nil || done != 1 {
		t.Fatalf("AutoConfirm = %d,%v", done, err)
	}
	if len(store.confirmed) != 1 || store.confirmed[0] != "o3" || hooks != 1 {
		t.Fatalf("confirmed=%v hooks=%d", store.confirmed, hooks)
	}
}
