package domain

// Status is the order state machine vocabulary (see docs/守伴-项目架构文档.md §5.2).
type Status string

const (
	StatusDraft          Status = "DRAFT"
	StatusPendingPay     Status = "PENDING_PAY"
	StatusPaid           Status = "PAID"
	StatusDispatching    Status = "DISPATCHING"
	StatusAssigned       Status = "ASSIGNED"
	StatusAccepted       Status = "ACCEPTED"
	StatusEnRoute        Status = "EN_ROUTE"
	StatusInService      Status = "IN_SERVICE"
	StatusPendingConfirm Status = "PENDING_CONFIRM"
	StatusCompleted      Status = "COMPLETED"
	StatusCancelled      Status = "CANCELLED"
	StatusRefunding      Status = "REFUNDING"
	StatusRefunded       Status = "REFUNDED"
	StatusAfterSales     Status = "AFTER_SALES"
)

var allStatuses = []Status{
	StatusDraft, StatusPendingPay, StatusPaid, StatusDispatching, StatusAssigned, StatusAccepted, StatusEnRoute,
	StatusInService, StatusPendingConfirm, StatusCompleted, StatusCancelled, StatusRefunding, StatusRefunded, StatusAfterSales,
}

// AllStatuses returns a copy of every valid order status.
func AllStatuses() []Status { return append([]Status(nil), allStatuses...) }

func ParseStatus(s string) (Status, bool) {
	for _, st := range allStatuses {
		if string(st) == s {
			return st, true
		}
	}
	return "", false
}

// transitions is the authoritative whitelist of allowed status moves.
var transitions = map[Status][]Status{
	StatusDraft:       {StatusPendingPay, StatusCancelled},
	StatusPendingPay:  {StatusPaid, StatusCancelled},
	StatusPaid:        {StatusDispatching, StatusRefunding},
	StatusDispatching: {StatusAssigned, StatusRefunding},
	StatusAssigned:    {StatusAccepted, StatusDispatching, StatusRefunding},
	StatusAccepted:    {StatusEnRoute, StatusDispatching, StatusRefunding},
	StatusEnRoute:     {StatusInService, StatusDispatching},
	// IN_SERVICE -> COMPLETED exists only for the audited force-complete exception (no family confirmation).
	StatusInService:      {StatusPendingConfirm, StatusAfterSales, StatusCompleted},
	StatusPendingConfirm: {StatusCompleted, StatusAfterSales},
	StatusCompleted:      {StatusAfterSales},
	StatusCancelled:      {},
	StatusRefunding:      {StatusRefunded},
	StatusRefunded:       {},
	StatusAfterSales:     {StatusCompleted, StatusRefunded},
}

// CanTransition reports whether from -> to is in the state-machine whitelist.
func CanTransition(from, to Status) bool {
	for _, next := range transitions[from] {
		if next == to {
			return true
		}
	}
	return false
}
