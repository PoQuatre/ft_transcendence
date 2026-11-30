package auth

import (
	"time"

	"github.com/google/uuid"
)

type ResetPasswordRequest struct {
	Password string `json:"password" validate:"required,min=10,max=72,password_complexity" example:"S3curePass!"`
	Token    string `json:"token" validate:"required" example:"a1b2c3d4-e5f6-7890-abcd-1234567890ab"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email"    validate:"required,min=3,max=998,email" example:"user@example.com"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"oldpassword" example:"OldPassword!"`
	NewPassword string `json:"newpassword" validate:"required,min=10,max=72,password_complexity" example:"NewS4fePass!"`
}

type MailVerificationRequest struct {
	Code string `json:"code" example:"123456"`
}

type SignupRequest struct {
	Username string `json:"username" validate:"required,min=3,max=30,username_chars" example:"Great_player"`
	Email    string `json:"email"    validate:"required,min=3,max=998,email" example:"great@example.com"`
	Password string `json:"password" validate:"required,min=10,max=72,password_complexity" example:"Gr34tPassw0rd!"`
}

type LoginRequest struct {
	Email        string `json:"email"    validate:"required,email" example:"your@email.com"`
	Password     string `json:"password"   validate:"required" example:"Y0urP4ssword?"`
	StaySignedIn bool   `json:"staySignedIn"`
}

type UserResponse struct {
	ID       string `json:"id" example:"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"`
	Username string `json:"username" example:"johndoe"`
	Email    string `json:"email" example:"john.doe@example.com"`
	Verified bool   `json:"verified" example:"true"`
}

type DeleteAccountRequest struct {
	Password string `json:"password"   validate:"required" example:"Y0urP4ssword?"`
}

type PatchProfileRequest struct {
	Username string `json:"username" validate:"omitempty,min=3,max=30,username_chars" example:"Great_player"`
	Email    string `json:"email"    validate:"omitempty,min=3,max=998,email" example:"great@example.com"`
}

type MessageExport struct {
	SentAt       time.Time `json:"sent_at"`
	ReceiverName string    `json:"receiver_name"`
	Body         string    `json:"body"`
}

//nolint:govet // Field order follows the API response.
type MatchExport struct {
	MatchID            uuid.UUID `json:"match_id"`
	EndedAt            time.Time `json:"ended_at"`
	Kills              int64     `json:"kills"`
	DestroyedResources int64     `json:"destroyed_resources"`
	Deaths             int64     `json:"deaths"`
	TotalXP            int64     `json:"total_xp"`
	MaxXP              int64     `json:"max_xp"`
}

type TwoFAData struct {
	EmailEnabled    bool `json:"email_enabled"`
	TOTPEnabled     bool `json:"totp_enabled"`
	WebAuthnEnabled bool `json:"webauth_enabled"`
}

type DataExport struct {
	ID                     string          `json:"id" example:"a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"`
	Username               string          `json:"username" example:"Great_player"`
	Email                  string          `json:"email"    example:"great@example.com"`
	Friends                []string        `json:"friends"`
	FriendRequestsReceived []string        `json:"received_friend_requests"`
	FriendRequestsSent     []string        `json:"sent_friend_requests"`
	Messages               []MessageExport `json:"messages"`
	Matches                []MatchExport   `json:"matches"`
	Verified               bool            `json:"verified" example:"true"`
	TwoFA                  TwoFAData       `json:"2fa"`
}

type LoginResponse struct {
	Message     string `json:"message" example:"logged in successfully"`
	Method      string `json:"method,omitempty" example:"email"`
	Requires2FA bool   `json:"2fa_required" example:"false"`
}

type TwoFAMailValidateRequest struct {
	Token string `json:"token" validate:"required" example:"a1b2c3d4-e5f6-7890-abcd-1234567890ab"`
}

type UpdateEmail2FARequest struct {
	Password string `json:"password" validate:"required" example:"Y0urP4ssword?"`
	Enabled  bool   `json:"enabled"  example:"true"`
}

type TOTPSetupResponse struct {
	Secret string `json:"secret"`
	URL    string `json:"url"` // otpauth://totp/... a transformer en QR code au front
}

type TOTPSetupRequest struct {
	Password string `json:"password" validate:"required" example:"Y0urP4ssword?"`
}

type TOTPCodeRequest struct {
	Code string `json:"code" validate:"required,len=6"`
}
