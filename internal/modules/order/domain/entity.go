package domain

type Order struct {
	ID               string
	OrderNo          string
	CustomerID       string
	CountyID         string
	SkuCode          string
	Category         string
	Status           string
	PaymentStatus    string
	TotalCents       int64
	PaidCents        int64
	RefundedCents    int64
	ScheduledStartAt int64
	ScheduledEndAt   int64
	ActualCheckinAt  int64
	ActualCheckoutAt int64
	Version          int
	ReviewStars      int
	CreatedAt        int64
	UpdatedAt        int64
	DeletedAt        int64
}
