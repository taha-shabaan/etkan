package constants

// Permission codes follow the pattern "module:action".
// This file is the single source of truth for all MVP permission codes.
// Both the seed migration and application code reference these constants.

// Tenancy permissions.
const (
	PermTenancyView   = "tenancy:view"
	PermTenancyUpdate = "tenancy:update"
)

// IAM permissions.
const (
	PermIAMUserView       = "iam:user_view"
	PermIAMUserCreate     = "iam:user_create"
	PermIAMUserUpdate     = "iam:user_update"
	PermIAMUserDeactivate = "iam:user_deactivate"
	PermIAMUserInvite     = "iam:user_invite"
	PermIAMRoleView       = "iam:role_view"
	PermIAMRoleCreate     = "iam:role_create"
	PermIAMRoleUpdate     = "iam:role_update"
	PermIAMRoleAssign     = "iam:role_assign"
	PermIAMRoleRevoke     = "iam:role_revoke"
	PermIAMPermissionView = "iam:permission_view"
)

// Catalog — view permissions.
const (
	PermCatalogView   = "catalog:view"
	PermCatalogCreate = "catalog:create"
	PermCatalogUpdate = "catalog:update"
	PermCatalogDelete = "catalog:delete"
)

// Catalog — product permissions.
const (
	PermCatalogProductView   = "catalog:product:view"
	PermCatalogProductCreate = "catalog:product:create"
	PermCatalogProductUpdate = "catalog:product:update"
	PermCatalogProductDelete = "catalog:product:delete"
)

// Catalog — category permissions.
const (
	PermCatalogCategoryView   = "catalog:category:view"
	PermCatalogCategoryCreate = "catalog:category:create"
	PermCatalogCategoryUpdate = "catalog:category:update"
	PermCatalogCategoryDelete = "catalog:category:delete"
)

// Catalog — attribute permissions.
const (
	PermCatalogAttributeView   = "catalog:attribute:view"
	PermCatalogAttributeCreate = "catalog:attribute:create"
	PermCatalogAttributeUpdate = "catalog:attribute:update"
	PermCatalogAttributeDelete = "catalog:attribute:delete"
)

// Catalog — asset permissions.
const (
	PermCatalogAssetCreate = "catalog:asset:create"
	PermCatalogAssetDelete = "catalog:asset:delete"
)

// Inventory permissions.
// The phase-3 roadmap doc lists finer-grained suggested codes (e.g. inventory:warehouse:view).
// Runtime handlers and IAM seeds use the strings below — keep them aligned with
// migrations/seeds/00001_seed_permissions.sql when changing either side.
const (
	PermInventoryView     = "inventory:view"
	PermInventoryCreate   = "inventory:create"
	PermInventoryUpdate   = "inventory:update"
	PermInventoryTransfer = "inventory:transfer"
	PermInventoryCount    = "inventory:count"
)

// CRM permissions.
const (
	PermCRMView   = "crm:view"
	PermCRMCreate = "crm:create"
	PermCRMUpdate = "crm:update"
	PermCRMDelete = "crm:delete"
)

// Sales permissions.
const (
	PermSalesView   = "sales:view"
	PermSalesCreate = "sales:create"
	PermSalesUpdate = "sales:update"
	PermSalesDelete = "sales:delete"
)

// Purchasing permissions.
const (
	PermPurchasingView   = "purchasing:view"
	PermPurchasingCreate = "purchasing:create"
	PermPurchasingUpdate = "purchasing:update"
	PermPurchasingDelete = "purchasing:delete"
)

// Accounting permissions.
const (
	PermAccountingView   = "accounting:view"
	PermAccountingCreate = "accounting:create"
	PermAccountingUpdate = "accounting:update"
)

// Payments permissions.
const (
	PermPaymentsView   = "payments:view"
	PermPaymentsCreate = "payments:create"
	PermPaymentsUpdate = "payments:update"
)

// Taxation permissions.
const (
	PermTaxationView   = "taxation:view"
	PermTaxationCreate = "taxation:create"
	PermTaxationUpdate = "taxation:update"
)

// Promotions permissions.
const (
	PermPromotionsView   = "promotions:view"
	PermPromotionsCreate = "promotions:create"
	PermPromotionsUpdate = "promotions:update"
	PermPromotionsDelete = "promotions:delete"
)

// Returns permissions.
const (
	PermReturnsView   = "returns:view"
	PermReturnsCreate = "returns:create"
	PermReturnsUpdate = "returns:update"
)

// Shipping permissions.
const (
	PermShippingView   = "shipping:view"
	PermShippingCreate = "shipping:create"
	PermShippingUpdate = "shipping:update"
)

// Expenses permissions.
const (
	PermExpensesView   = "expenses:view"
	PermExpensesCreate = "expenses:create"
	PermExpensesUpdate = "expenses:update"
	PermExpensesDelete = "expenses:delete"
)

// Reporting permissions.
const (
	PermReportingView   = "reporting:view"
	PermReportingCreate = "reporting:create"
)

// NOTE: Permission catalog and role bundles (AllPermissions, AdminPermissions, etc.)
// have been moved to modules/iam/domain/permissions/ as they are IAM domain knowledge.
