package requestctx

import (
	"context"

	"github.com/etkan/server/internal/shared/kernel/tenant"
)

func getTenantID(ctx context.Context) string {
	return tenant.GetTenantID(ctx)
}
