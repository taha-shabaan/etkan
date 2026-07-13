package domain

import "context"

type Provider interface {
	Name() string
	CreateCheckout(ctx context.Context, input ProviderCheckoutInput) (ProviderCheckoutSession, error)
	HandleWebhook(ctx context.Context, headers map[string]string, body []byte) (ProviderEvent, error)
}

type ProviderCheckoutInput struct {
	OrgID      string
	PlanID     string
	SuccessURL string
	CancelURL  string
	IdemKey    string
}

type ProviderCheckoutSession struct {
	URL         string
	ProviderRef string
}

type ProviderEvent struct {
	Type string
}

type ProviderRegistry struct {
	providers map[string]Provider
}

func NewProviderRegistry(providers map[string]Provider) ProviderRegistry {
	return ProviderRegistry{providers: providers}
}

func (r ProviderRegistry) Get(name string) (Provider, bool) {
	p, ok := r.providers[name]
	return p, ok
}
