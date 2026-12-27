package domain

type Order struct {
	ID               string
	OrderNo          string
	CustomerID       string
	// CountyID is the order's ownership county = patients.county_id (患者所在县区), not the hospital's.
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
	// Hospital chosen by the ordering customer (hospital county snapshot; §3.9.8).
	HospitalID       string
	HospitalCountyID string
	HospitalName     string
	Version          int
	ReviewStars      int
	CreatedAt        int64
	UpdatedAt        int64
	DeletedAt        int64
}
