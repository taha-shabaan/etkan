package i18n

var messageToKey = map[string]MessageKey{
	"An internal error occurred":        MsgCommonInternalError,
	"Failed to encode response":         MsgCommonFailedToEncodeResponse,
	"Invalid request body":              MsgCommonInvalidRequestBody,
	"RATE_LIMITED":                      MsgAuthRateLimited,
	"too many requests":                 MsgErrTooManyRequests,
	"authentication required":           MsgErrAuthenticationRequired,
	"missing authorization token":       MsgErrMissingAuthorizationToken,
	"invalid or expired token":          MsgErrInvalidOrExpiredToken,
	"cannot access another tenant":      MsgErrCannotAccessAnotherTenant,
	"cannot modify system role":         MsgErrCannotModifySystemRole,
	"academy slug is already taken":     MsgAcademySlugTaken,
	"invalid academy slug":              MsgAcademySlugInvalid,
	"academy slug is reserved":          MsgAcademySlugReserved,
	"academy is in read-only soft-lock": MsgAcademyReadOnlySoftLock,
	"{{.Entity}} not found: {{.ID}}":    MsgCommonNotFound,
}

// KeyFor returns the message key for a known English message, or empty if unknown.
func KeyFor(message string) MessageKey {
	if k, ok := messageToKey[message]; ok {
		return k
	}
	return ""
}
