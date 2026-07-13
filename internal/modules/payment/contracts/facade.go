package contracts

import "context"

type Facade interface {
	StartCheckout(ctx context.Context, input CheckoutInput) (CheckoutSession, error)
	GetSubscriptionStatus(ctx context.Context, orgID string) (SubscriptionView, error)
}

type CheckoutInput struct {
	OrgID      string
	PlanID     string
	Provider   string
	SuccessURL string
	CancelURL  string
	IdemKey    string
}

type CheckoutSession struct {
	URL         string
	ProviderRef string
}

type SubscriptionView struct {
	Status string
}
