package constants

// EntityType identifies a domain entity for polymorphic references (attachments, audit logs, etc.).
type EntityType string

// Entity type constants for domain entities.
const (
	EntityTypeProduct         EntityType = "product"
	EntityTypeProductVariant  EntityType = "product_variant"
	EntityTypeCategory        EntityType = "category"
	EntityTypeCustomer        EntityType = "customer"
	EntityTypeVendor          EntityType = "vendor"
	EntityTypeSalesOrder      EntityType = "sales_order"
	EntityTypeQuotation       EntityType = "quotation"
	EntityTypeInvoice         EntityType = "invoice"
	EntityTypeShipment        EntityType = "shipment"
	EntityTypePurchaseOrder   EntityType = "purchase_order"
	EntityTypePurchaseReceipt EntityType = "purchase_receipt"
	EntityTypeVendorBill      EntityType = "vendor_bill"
	EntityTypeDebitNote       EntityType = "debit_note"
	EntityTypeSalesReturn     EntityType = "sales_return"
	EntityTypeCreditNote      EntityType = "credit_note"
	EntityTypePayment         EntityType = "payment"
	EntityTypeExpense         EntityType = "expense"
	EntityTypeWarehouse       EntityType = "warehouse"
	EntityTypeUser            EntityType = "user"
	EntityTypePlatformStaff   EntityType = "platform_staff"
)
