package i18n

// MessageKey identifies a localized string in Etkan's embedded bilingual (ar/en) catalogs.
type MessageKey string

const (
	// Common HTTP & platform messages
	MsgCommonDbConnected            MessageKey = "common.db_connected"
	MsgCommonDbDisconnected         MessageKey = "common.db_disconnected"
	MsgCommonFailedToEncodeResponse MessageKey = "common.failed_to_encode_response"
	MsgCommonHealthDegraded         MessageKey = "common.health_degraded"
	MsgCommonHealthOk               MessageKey = "common.health_ok"
	MsgCommonInternalError          MessageKey = "common.internal_error"
	MsgCommonInvalidRequestBody     MessageKey = "common.invalid_request_body"
	MsgCommonNotFound               MessageKey = "common.not_found"

	// Auth, rate-limit & tenant isolation messages
	MsgAuthRateLimited              MessageKey = "auth.rate_limited"
	MsgErrTooManyRequests           MessageKey = "err.too_many_requests"
	MsgErrAuthenticationRequired    MessageKey = "err.authentication_required"
	MsgErrMissingAuthorizationToken MessageKey = "err.missing_authorization_token"
	MsgErrInvalidOrExpiredToken     MessageKey = "err.invalid_or_expired_token"
	MsgErrCannotAccessAnotherTenant MessageKey = "err.cannot_access_another_tenant"
	MsgErrCannotModifySystemRole    MessageKey = "err.cannot_modify_system_role"

	// Academy & core domain messages
	MsgAcademySlugTaken        MessageKey = "academy.slug_taken"
	MsgAcademySlugInvalid      MessageKey = "academy.slug_invalid"
	MsgAcademySlugReserved     MessageKey = "academy.slug_reserved"
	MsgAcademyReadOnlySoftLock MessageKey = "academy.read_only_soft_lock"
)
