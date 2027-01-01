package middleware

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/etkan/server/internal/platform/http/cookies"
	"github.com/etkan/server/internal/platform/http/responses"
	"github.com/etkan/server/internal/shared/contracts/auth"
	"github.com/etkan/server/internal/shared/contracts/iamreader"
	"github.com/etkan/server/internal/shared/contracts/security"
	"github.com/etkan/server/internal/shared/i18n"
	kTenant "github.com/etkan/server/internal/shared/kernel/tenant"
)

const (
	AccessTokenCookieName  = "etkan_access_token"
	RefreshTokenCookieName = "etkan_refresh_token"
)

func RequireAuth(
	tokenMgr security.TokenManager,
	iamReader iamreader.Reader,
	t i18n.Translator,
	logger *slog.Logger,
) gin.HandlerFunc {

	return func(c *gin.Context) {
		tokenStr := extractBearerToken(c)
		if tokenStr == "" {
			responses.ErrorKey(c.Writer, c.Request,
				http.StatusUnauthorized,
				responses.CodeUnauthorized,
				t,
				i18n.MsgErrMissingAuthorizationToken,
				nil,
			)
			c.Abort()
			return
		}

		claims, err := tokenMgr.VerifyAccessToken(tokenStr)
		if err != nil {
			responses.ErrorKey(c.Writer, c.Request,
				http.StatusUnauthorized,
				responses.CodeUnauthorized,
				t,
				i18n.MsgErrInvalidOrExpiredToken,
				nil,
			)
			c.Abort()
			return
		}

		ctx := c.Request.Context()
		userID := claims.UserID
		tenantID := claims.TenantID

		// Prevent cross-Academy JWT spoofing when subdomain tenancy has already resolved a different Academy.
		if resolvedTenant := kTenant.GetTenantID(ctx); resolvedTenant != "" && resolvedTenant != tenantID.String() {
			responses.ErrorKey(c.Writer, c.Request,
				http.StatusForbidden,
				responses.CodeForbidden,
				t,
				i18n.MsgErrCannotAccessAnotherTenant,
				nil,
			)
			c.Abort()
			return
		}

		authData, err := iamReader.LoadUserAuth(ctx, tenantID, userID)
		if err != nil {
			logger.ErrorContext(ctx, "failed to load user auth snapshot",
				"error", err,
				"user_id", userID,
			)

			responses.ErrorKey(c.Writer, c.Request,
				http.StatusInternalServerError,
				responses.CodeInternal,
				t,
				i18n.MsgCommonInternalError,
				nil,
			)
			c.Abort()
			return
		}
		if len(authData.Roles) == 0 {
			responses.ErrorKey(c.Writer, c.Request,
				http.StatusForbidden,
				responses.CodeForbidden,
				t,
				i18n.MsgErrCannotAccessAnotherTenant,
				nil,
			)
			c.Abort()
			return
		}

		ac := auth.Context{
			UserID:        userID,
			TenantID:      tenantID,
			Roles:         authData.Roles,
			Permissions:   authData.Permissions,
			UserType:      auth.UserType(claims.UserType),
			EmailVerified: claims.EmailVerified,
		}

		ctx = auth.Set(ctx, ac)
		ctx = kTenant.WithTenantID(ctx, tenantID.String())

		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}

func extractBearerToken(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if h != "" {
		parts := strings.SplitN(h, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			if tok := strings.TrimSpace(parts[1]); tok != "" {
				return tok
			}
		}
	}
	if tok, err := cookies.ReadRefreshToken(c.Request, AccessTokenCookieName); err == nil {
		return tok
	}
	return ""
}
