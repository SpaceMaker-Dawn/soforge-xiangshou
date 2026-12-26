package application

import "context"

// CountyInfo is the public county option exposed by GET /api/v1/meta/config.
type CountyInfo struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// MetaConfig is the public client bootstrap configuration.
type MetaConfig struct {
	AppName         string       `json:"appName"`
	ContactPhone    string       `json:"contactPhone"`
	ConsentVersion  string       `json:"consentVersion"`
	ContractVersion string       `json:"contractVersion"`
	Counties        []CountyInfo `json:"counties"`
	CacheTTLSeconds int          `json:"cacheTtlSeconds"`
}

// CountyStore lists active counties for client configuration.
type CountyStore interface {
	ListActiveCounties(ctx context.Context) ([]CountyInfo, error)
}

// MetaService builds the public client configuration from static config and the counties table.
type MetaService struct {
	store           CountyStore
	appName         string
	contactPhone    string
	consentVersion  string
	contractVersion string
	cacheTTLSeconds int
}

func NewMetaService(store CountyStore, appName, contactPhone, consentVersion, contractVersion string, cacheTTLSeconds int) *MetaService {
	if cacheTTLSeconds <= 0 {
		cacheTTLSeconds = 300
	}
	return &MetaService{
		store: store, appName: appName, contactPhone: contactPhone,
		consentVersion: consentVersion, contractVersion: contractVersion,
		cacheTTLSeconds: cacheTTLSeconds,
	}
}

func (s *MetaService) Config(ctx context.Context) (*MetaConfig, error) {
	counties, err := s.store.ListActiveCounties(ctx)
	if err != nil {
		return nil, err
	}
	if counties == nil {
		counties = []CountyInfo{}
	}
	return &MetaConfig{
		AppName: s.appName, ContactPhone: s.contactPhone,
		ConsentVersion: s.consentVersion, ContractVersion: s.contractVersion,
		Counties: counties, CacheTTLSeconds: s.cacheTTLSeconds,
	}, nil
}
