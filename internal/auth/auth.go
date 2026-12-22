package auth

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"

	"github.com/denzord/go-fiber-api/internal/httpapi"
	"github.com/gofiber/fiber/v2"
)

const roleLocalKey = "auth_role"

// Role defines the permissions granted to an API key.
type Role string

// Supported roles, ordered from least to most privileged.
const (
	RoleReader Role = "reader"
	RoleWriter Role = "writer"
	RoleAdmin  Role = "admin"
)

// Permission represents an action on an API resource.
type Permission string

// Supported permissions.
const (
	PermissionRead   Permission = "read"
	PermissionWrite  Permission = "write"
	PermissionDelete Permission = "delete"
)

// Allows reports whether the role grants the permission.
func (r Role) Allows(p Permission) bool {
	switch r {
	case RoleAdmin:
		return true
	case RoleWriter:
		return p == PermissionRead || p == PermissionWrite
	case RoleReader:
		return p == PermissionRead
	default:
		return false
	}
}

func (r Role) valid() bool {
	return r == RoleReader || r == RoleWriter || r == RoleAdmin
}

// Key associates an API key token with a role.
type Key struct {
	Token string
	Role  Role
}

// Authenticator validates API keys and enforces role permissions.
type Authenticator struct {
	keys []Key
}

// New parses API keys formatted as comma-separated "token:role" entries.
func New(rawKeys string) (*Authenticator, error) {
	keys := make([]Key, 0)
	seen := make(map[string]struct{})

	for _, entry := range strings.Split(rawKeys, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		separator := strings.LastIndex(entry, ":")
		if separator <= 0 || separator == len(entry)-1 {
			return nil, errors.New("invalid API_KEYS entry: expected token:role")
		}
		token := strings.TrimSpace(entry[:separator])
		role := Role(strings.TrimSpace(entry[separator+1:]))
		if token == "" {
			return nil, errors.New("invalid API_KEYS entry: empty token")
		}
		if !role.valid() {
			return nil, fmt.Errorf("invalid API_KEYS role %q", role)
		}
		if _, duplicate := seen[token]; duplicate {
			return nil, errors.New("duplicate API key token in API_KEYS")
		}
		seen[token] = struct{}{}
		keys = append(keys, Key{Token: token, Role: role})
	}

	if len(keys) == 0 {
		return nil, errors.New("API_KEYS must contain at least one key")
	}
	return &Authenticator{keys: keys}, nil
}

// Middleware authenticates requests using a Bearer token.
func (a *Authenticator) Middleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if c.Method() == fiber.MethodOptions {
			return c.Next()
		}

		token := bearerToken(c.Get(fiber.HeaderAuthorization))
		role, ok := a.authenticate(token)
		if !ok {
			c.Set(fiber.HeaderWWWAuthenticate, "Bearer")
			return httpapi.WriteError(c, fiber.StatusUnauthorized, httpapi.CodeUnauthorized, "missing or invalid API key")
		}

		c.Locals(roleLocalKey, role)
		return c.Next()
	}
}

// Require returns a middleware that enforces the given permission.
func Require(permission Permission) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role, ok := RoleFromContext(c)
		if !ok {
			return httpapi.WriteError(c, fiber.StatusUnauthorized, httpapi.CodeUnauthorized, "authentication required")
		}
		if !role.Allows(permission) {
			return httpapi.WriteError(c, fiber.StatusForbidden, httpapi.CodeForbidden, "insufficient permissions")
		}
		return c.Next()
	}
}

// RoleFromContext returns the authenticated role stored in the request context.
func RoleFromContext(c *fiber.Ctx) (Role, bool) {
	role, ok := c.Locals(roleLocalKey).(Role)
	return role, ok
}

func (a *Authenticator) authenticate(token string) (Role, bool) {
	if token == "" {
		return "", false
	}

	var matched Role
	found := false
	for _, key := range a.keys {
		if subtle.ConstantTimeCompare([]byte(key.Token), []byte(token)) == 1 {
			matched = key.Role
			found = true
		}
	}
	return matched, found
}

func bearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}
