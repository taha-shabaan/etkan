package application

import (
	"context"
	"fmt"

	"github.com/etkan/server/internal/modules/payment/contracts"
	"github.com/etkan/server/internal/modules/payment/domain"
)

type Service struct {
	providers domain.ProviderRegistry
}

func NewService(providers domain.ProviderRegistry) *Service {
	return &Service{providers: providers}
}

func (s *Service) StartCheckout(ctx context.Context, input contracts.CheckoutInput) (contracts.CheckoutSession, error) {
	provider, ok := s.providers.Get(input.Provider)
	if !ok {
		return contracts.CheckoutSession{}, fmt.Errorf("unsupported payment provider: %s", input.Provider)
	}
	result, err := provider.CreateCheckout(ctx, domain.ProviderCheckoutInput{OrgID: input.OrgID, PlanID: input.PlanID, SuccessURL: input.SuccessURL, CancelURL: input.CancelURL, IdemKey: input.IdemKey})
	if err != nil {
		return contracts.CheckoutSession{}, err
	}
	return contracts.CheckoutSession{URL: result.URL, ProviderRef: result.ProviderRef}, nil
}

func (s *Service) GetSubscriptionStatus(ctx context.Context, orgID string) (contracts.SubscriptionView, error) {
	_ = ctx
	_ = orgID
	return contracts.SubscriptionView{Status: "active"}, nil
}
