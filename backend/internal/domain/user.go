package domain

import "strings"

// Role identifies what a user is allowed to do.
type Role string

const (
	RoleAdmin  Role = "admin"
	RoleViewer Role = "viewer"
)

// User is the authenticated principal. It is embedded in the access token.
type User struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Initials    string `json:"initials"`
	Role        Role   `json:"role"`
	RoleLabel   string `json:"role_label"`
	CanViewPII  bool   `json:"can_view_pii"`
}

// CanExport reports whether the user may download report files. Permissions
// are derived from the role on the server, never read from the client.
func (u User) CanExport() bool { return u.Role == RoleAdmin }

// Profile is the user as returned to clients, with derived permissions.
type Profile struct {
	User
	CanExport bool `json:"can_export"`
}

// NewProfile builds the client view of user.
func NewProfile(user User) Profile {
	return Profile{User: user, CanExport: user.CanExport()}
}

// Account is a stored login. PasswordHash is never serialised.
type Account struct {
	User         User
	PasswordHash string
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Upper bounds for login fields, far above any real credential.
const (
	maxUsernameBytes = 128
	maxPasswordBytes = 256
)

// Validate rejects requests that cannot be a real login, before any password
// hashing is spent on them.
func (r LoginRequest) Validate() error {
	switch {
	case strings.TrimSpace(r.Username) == "" || r.Password == "":
		return &InputError{Field: "credentials", Message: "กรุณากรอกชื่อผู้ใช้และรหัสผ่าน"}
	case len(r.Username) > maxUsernameBytes || len(r.Password) > maxPasswordBytes:
		return &InputError{Field: "credentials", Message: "ชื่อผู้ใช้หรือรหัสผ่านยาวเกินกำหนด"}
	}
	return nil
}

// LoginResponse is the result of a login. The token is never serialised: it
// travels in an HttpOnly cookie, out of reach of page scripts.
type LoginResponse struct {
	Token string  `json:"-"`
	User  Profile `json:"user"`
}
