package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

//nolint:govet // Field order follows the database column order.
type APIKey struct {
	bun.BaseModel `bun:"table:api_keys,alias:ak" json:"-"`

	UserID     uuid.UUID  `bun:",type:uuid,pk" json:"-"`
	KeyHash    string     `bun:",notnull,unique" json:"-"`
	Prefix     string     `bun:",notnull" json:"prefix"`
	CreatedAt  time.Time  `bun:",notnull,default:current_timestamp" json:"created_at"`
	LastUsedAt *time.Time `bun:",nullzero" json:"last_used_at"`
}

//nolint:govet // Field order follows the database column order.
type PasswordResetToken struct {
	bun.BaseModel `bun:"table:password_reset_tokens,alias:prt"`

	ID        uuid.UUID `bun:",type:uuid,pk,default:uuidv7()"`
	UserID    uuid.UUID `bun:",type:uuid,notnull"`
	TokenHash string    `bun:",notnull,unique"`
	ExpiresAt time.Time `bun:",notnull"`
	CreatedAt time.Time `bun:",notnull,default:current_timestamp"`
}

var _ bun.BeforeAppendModelHook = (*PasswordResetToken)(nil)

func (u *PasswordResetToken) BeforeAppendModel(_ context.Context, query bun.Query) error {
	if _, ok := query.(*bun.InsertQuery); ok && u.ExpiresAt.IsZero() {
		u.ExpiresAt = time.Now().Add(10 * time.Minute)
	}
	return nil
}

//nolint:govet // Field order follows the database column order.
type NewMailVerify struct {
	bun.BaseModel `bun:"table:new_mail_verifications,alias:nmv"`

	UserID uuid.UUID `bun:",type:uuid,pk"`
	Code   string    `bun:",notnull"`
	Email  string    `bun:",notnull"`
	EndsAt time.Time `bun:",nullzero,notnull"`
}

var _ bun.BeforeAppendModelHook = (*NewMailVerify)(nil)

func (u *NewMailVerify) BeforeAppendModel(_ context.Context, query bun.Query) error {
	if _, ok := query.(*bun.InsertQuery); ok && u.EndsAt.IsZero() {
		u.EndsAt = time.Now().Add(10 * time.Minute)
	}
	return nil
}

//nolint:govet // Field order follows the database column order.
type UserVerify struct {
	bun.BaseModel `bun:"table:user_verifications,alias:uv"`

	UserID uuid.UUID `bun:",type:uuid,pk"`
	Code   string    `bun:",notnull"`
	EndsAt time.Time `bun:",nullzero,notnull"`
}

var _ bun.BeforeAppendModelHook = (*UserVerify)(nil)

func (u *UserVerify) BeforeAppendModel(_ context.Context, query bun.Query) error {
	if _, ok := query.(*bun.InsertQuery); ok && u.EndsAt.IsZero() {
		u.EndsAt = time.Now().Add(10 * time.Minute)
	}
	return nil
}

//nolint:govet // Field order follows the database column order.
type User struct {
	bun.BaseModel `bun:"table:users,alias:u"`

	ID           uuid.UUID `bun:",type:uuid,pk,default:uuidv7()"`
	Username     string    `bun:",unique,nullzero,notnull"`
	Email        string    `bun:",unique,nullzero,notnull"`
	PasswordHash string    `bun:",nullzero,notnull"`
	CreatedAt    time.Time `bun:",nullzero,notnull,default:current_timestamp"`
	UpdatedAt    time.Time `bun:",nullzero,notnull,default:current_timestamp"`
	Verified     bool      `bun:",notnull,default:false"`
}

var _ bun.BeforeUpdateHook = (*User)(nil)

func (t *User) BeforeUpdate(_ context.Context, query *bun.UpdateQuery) error {
	query.Set("updated_at = current_timestamp")
	return nil
}

//nolint:govet // Field order follows the database column order.
type User2FA struct {
	bun.BaseModel `bun:"table:user_2fa,alias:u2fa"`

	UserID          uuid.UUID `bun:",type:uuid,pk"`
	EmailEnabled    bool      `bun:",notnull,default:false"`
	TOTPEnabled     bool      `bun:",notnull,default:false"`
	TOTPSecret      string    `bun:",nullzero"`
	WebAuthnEnabled bool      `bun:",notnull,default:false"`
}

//nolint:govet // Field order follows the database column order.
type Email2FAToken struct {
	bun.BaseModel `bun:"table:email_2fa_tokens,alias:e2fat"`

	ID        uuid.UUID `bun:",type:uuid,pk,default:gen_random_uuid()"`
	UserID    uuid.UUID `bun:",type:uuid,notnull"`
	TokenHash string    `bun:",notnull,unique"`
	ExpiresAt time.Time `bun:",nullzero,notnull"`
	CreatedAt time.Time `bun:",nullzero,notnull,default:current_timestamp"`
}

var _ bun.BeforeAppendModelHook = (*Email2FAToken)(nil)

func (u *Email2FAToken) BeforeAppendModel(_ context.Context, query bun.Query) error {
	if _, ok := query.(*bun.InsertQuery); ok && u.ExpiresAt.IsZero() {
		u.ExpiresAt = time.Now().Add(10 * time.Minute)
	}
	return nil
}
