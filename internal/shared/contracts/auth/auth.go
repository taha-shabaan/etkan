//  Package auth defines the AuthContext contract carried through the request lifecycle.
package auth

import (
	"context"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ctxKey struct{}

const ginAuthKey = "auth_context"

// UserType identifies the class of authenticated principal.
type UserType string

const (
	UserTypeTenantUser UserType = "tenant_user"
)

// AuthContext is the contract for accessing authenticated identity and permissions.
type AuthContext interface {
	GetUserID() uuid.UUID
	GetTenantID() uuid.UUID
	GetRoles() []string
	GetPermissions() []string
	GetUserType() UserType
	IsEmailVerified() bool
	HasPermission(code string) bool
	IsAdmin() bool
}

// Context carries the authenticated identity and permissions.
// Implements AuthContext.
type Context struct {
	UserID        uuid.UUID
	TenantID      uuid.UUID
	Roles         []string
	Permissions   []string
	UserType      UserType
	EmailVerified bool
}

// Compile-time check that Context implements AuthContext.
var _ AuthContext = (*Context)(nil)

// GetUserID returns the authenticated user's ID.
func (c *Context) GetUserID() uuid.UUID { return c.UserID }

// GetTenantID returns the authenticated user's tenant ID.
func (c *Context) GetTenantID() uuid.UUID { return c.TenantID }

// GetRoles returns the authenticated user's roles.
func (c *Context) GetRoles() []string { return c.Roles }

// GetPermissions returns the authenticated user's permissions.
func (c *Context) GetPermissions() []string { return c.Permissions }

// GetUserType returns the type of authenticated user.
func (c *Context) GetUserType() UserType { return c.UserType }

// IsEmailVerified returns whether the user's email is verified.
func (c *Context) IsEmailVerified() bool { return c.EmailVerified }

// HasPermission checks whether the auth context includes the given permission code.
func (c *Context) HasPermission(code string) bool {
	for _, p := range c.Permissions {
		if p == code {
			return true
		}
	}
	return false
}

// Set stores the auth context in the request context.
func Set(ctx context.Context, ac Context) context.Context {
	return context.WithValue(ctx, ctxKey{}, &ac)
}

// SetGin stores the auth context in a Gin request context.
func SetGin(c *gin.Context, ac Context) {
	c.Set(ginAuthKey, &ac)
}

// Get extracts the auth context from the request context.
func Get(ctx context.Context) (AuthContext, bool) {
	ac, ok := ctx.Value(ctxKey{}).(AuthContext)
	return ac, ok
}

// GetGin extracts the auth context from a Gin request context.
func GetGin(c *gin.Context) (AuthContext, bool) {
	value, ok := c.Get(ginAuthKey)
	if !ok {
		return nil, false
	}

	ac, ok := value.(AuthContext)
	return ac, ok
}

// MustGet extracts the auth context or panics.
func MustGet(ctx context.Context) AuthContext {
	ac, ok := Get(ctx)
	if !ok {
		panic("auth context not found in request context")
	}
	return ac
}

// is Admin returns true if the user is an admin.
// MustGetGin extracts the auth context from a Gin request context or panics.
func MustGetGin(c *gin.Context) AuthContext {
	ac, ok := GetGin(c)
	if !ok {
		panic("auth context not found in gin context")
	}
	return ac
}

// IsAdmin returns true if the user is an admin.
func (c *Context) IsAdmin() bool {
	for _, r := range c.GetRoles() {
		if r == "Admin" {
			return true
		}
	}
	return false
}