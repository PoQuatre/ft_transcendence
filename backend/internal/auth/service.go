package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid email or password")

type Service struct {
	repo           Repository
	mail           *MailConfig
	sendExportMail func(context.Context, *User) error
	keyLimits      rateLimiter
	ipLimits       rateLimiter
}

func NewService(repo Repository) *Service {
	s := &Service{repo: repo, mail: &MailConfig{Host: "mailpit", Port: 1025, Sender: "transcendence@transcendence.com", Security: "none"}, keyLimits: rateLimiter{now: time.Now}, ipLimits: rateLimiter{now: time.Now}}
	s.sendExportMail = s.SendExportMail
	return s
}

func (s *Service) SetMailConfig(cfg *MailConfig) {
	s.mail = cfg
}

func mailDisabled() error {
	return echo.NewHTTPError(http.StatusServiceUnavailable, "Email service is not configured")
}

func generateSecret() (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(random[:]), nil
}

func hashSecret(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}

func (s *Service) CreateAPIKey(ctx context.Context, id uuid.UUID) (*APIKey, string, error) {
	secret, err := generateSecret()
	if err != nil {
		return nil, "", err
	}
	key := &APIKey{UserID: id, KeyHash: hashSecret(secret), Prefix: secret[:8], CreatedAt: time.Now().UTC()}
	if err := s.repo.SaveAPIKey(ctx, key); err != nil {
		return nil, "", err
	}
	return key, secret, nil
}

func toUserResponse(user *User) *UserResponse {
	if user == nil {
		return nil
	}
	return &UserResponse{
		ID:       user.ID.String(),
		Username: user.Username,
		Email:    user.Email,
		Verified: user.Verified,
	}
}

//go:embed passwordMail.html
var passwordMailTemplate string

//go:embed verifMail.html
var verifMailTemplate string

//go:embed deleteMail.html
var deleteMailTemplate string

//go:embed exportMail.html
var exportMailTemplate string

//go:embed mail2FALogin.html
var login2FAMailTemplate string

func createForgotPasswordMail(resetURL string) string {
	strRep := fmt.Sprintf(passwordMailTemplate, resetURL, resetURL, resetURL)
	return strRep
}

func createMailVerificationMail(code string) string {
	strRep := fmt.Sprintf(verifMailTemplate, code, code)
	return strRep
}

func createDeleteMail(username string) string {
	utcTime := time.Now().UTC().Format("02-01-2006 15:04:05")
	strRep := fmt.Sprintf(deleteMailTemplate, username, utcTime)
	return strRep
}

func createExportMail(username string) string {
	utcTime := time.Now().UTC().Format("02-01-2006 15:04:05")
	strRep := fmt.Sprintf(exportMailTemplate, username, utcTime)
	return strRep
}

func create2FALoginMail(username, twoFAURL string) string {
	strRep := fmt.Sprintf(login2FAMailTemplate, username, twoFAURL, twoFAURL, twoFAURL)
	return strRep
}

func (s *Service) Send2FAEmailLogin(ctx context.Context, user *User, rawToken string) error {
	url := "https://localhost:8443/2fa/verify?token=" + rawToken
	mailContent := create2FALoginMail(user.Username, url)

	if err := s.sendMail(ctx, user.Email, "Forgot Password - ft_transcendence", mailContent); err != nil {
		return err
	}
	return nil
}

func (s *Service) SendExportMail(ctx context.Context, user *User) error {
	if s.mail == nil {
		return nil
	}
	mailContent := createExportMail(user.Username)
	if err := s.sendMail(ctx, user.Email, "Data Export - ft_transcendence", mailContent); err != nil {
		return err
	}
	return nil
}

func (s *Service) SendDeleteMail(ctx context.Context, user *User) error {
	if s.mail == nil {
		return nil
	}
	mailContent := createDeleteMail(user.Username)
	if err := s.sendMail(ctx, user.Email, "Delete Account - ft_transcendence", mailContent); err != nil {
		return err
	}
	return nil
}

func (s *Service) SendForgotPasswordMail(ctx context.Context, user *User) error {
	if s.mail == nil {
		return mailDisabled()
	}
	rawToken, err := generateSecret()
	if err != nil {
		return err
	}

	reset := &PasswordResetToken{
		UserID:    user.ID,
		TokenHash: hashSecret(rawToken),
		ExpiresAt: time.Now().Add(15 * time.Minute),
	}
	if _, err := s.repo.CreatePasswordResetToken(ctx, reset); err != nil {
		return err
	}

	resetURL := "https://localhost:8443/reset-password?token=" + rawToken
	mailContent := createForgotPasswordMail(resetURL)

	if err := s.sendMail(ctx, user.Email, "Forgot Password - ft_transcendence", mailContent); err != nil {
		return err
	}
	return nil
}

func (s *Service) ResetPasswordWithToken(ctx context.Context, rawToken, newPassword string) error {
	if s.mail == nil {
		return mailDisabled()
	}
	resetToken, err := s.repo.GetPasswordResetToken(ctx, hashSecret(rawToken))
	if err != nil {
		return errors.New("invalid or expired token")
	}
	if time.Now().After(resetToken.ExpiresAt) {
		err = s.repo.DeletePasswordResetToken(ctx, resetToken.ID)
		if err != nil {
			return errors.New("token expired, failed to delete it")
		}
		return errors.New("token expired")
	}

	user, err := s.repo.GetUserByID(ctx, resetToken.UserID)
	if err != nil {
		return err
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	if _, err := s.repo.SetNewPasswordToUser(ctx, user, string(hashedPassword)); err != nil {
		return err
	}
	return s.repo.DeletePasswordResetToken(ctx, resetToken.ID)
}

func (s *Service) ChangeUserPassword(ctx context.Context, userID uuid.UUID, oldPassword, password string) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "found no corresponding user")
	}
	if err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid password")
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err = s.repo.SetNewPasswordToUser(ctx, user, string(hashedPassword)); err != nil {
		return err
	}
	return nil
}

func (s *Service) CheckVerificationEmail(ctx context.Context, userID uuid.UUID, code string) error {
	if s.mail == nil {
		return mailDisabled()
	}
	user, err := s.repo.GetUserVerificationByID(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "user does not exist")
	}
	if user.EndsAt.Before(time.Now()) {
		return echo.NewHTTPError(http.StatusBadRequest, "timeout")
	}
	if user.Code != code {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid code")
	}
	if err := s.repo.MarkEmailAsVerified(ctx, userID); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return nil
}

func generateCodeForMailVerif() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", fmt.Errorf("failed to generate random code: %w", err)
	}

	code := int(n.Int64()) + 100000
	codeStr := strconv.Itoa(code)

	return codeStr, nil
}

func (s *Service) SendVerificationEmail(ctx context.Context, userID uuid.UUID, email string) error {
	if s.mail == nil {
		return s.repo.MarkEmailAsVerified(ctx, userID)
	}

	code, err := generateCodeForMailVerif()
	if err != nil {
		return err
	}
	userVerif := &UserVerify{
		UserID: userID,
		Code:   code,
	}

	mailContent := createMailVerificationMail(code)
	if _, err = s.repo.CreateUserVerification(ctx, userVerif); err != nil {
		return err
	}
	if err := s.sendMail(ctx, email, "Your verification code - ft_transcendence", mailContent); err != nil {
		return err
	}

	return nil
}

func (s *Service) SignUp(ctx context.Context, req SignupRequest) (*UserResponse, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Username = strings.TrimSpace(req.Username)
	if req.Email == "" || req.Password == "" || req.Username == "" {
		return nil, ErrInvalidCredentials
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := &User{
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: string(hashedPassword),
	}
	createdUser, err := s.repo.CreateUser(ctx, user)
	if err != nil {
		return nil, err
	}
	_, err = s.repo.CreateUser2FA(ctx, createdUser.ID)
	if err != nil {
		// Avoids incomplete user profiles by deleting user upon failure when adding to 2fa table.
		s.repo.DeleteUser(ctx, createdUser.ID) //nolint:errcheck,gosec
		return nil, err
	}
	if s.mail == nil {
		if err := s.repo.MarkEmailAsVerified(ctx, createdUser.ID); err != nil {
			s.repo.DeleteUser(ctx, createdUser.ID) //nolint:errcheck,gosec
			return nil, err
		}
		createdUser.Verified = true
	}
	return toUserResponse(createdUser), nil
}

var dummyHash, dummyHashErr = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing-safety"), bcrypt.DefaultCost)

func dummyCompare(password string) {
	if dummyHashErr != nil || len(dummyHash) == 0 {
		return
	}
	if err := bcrypt.CompareHashAndPassword(dummyHash, []byte(password)); err != nil {
		return
	}
}

func (s *Service) Validate2FALoginMail(ctx context.Context, token string) (uuid.UUID, error) {
	if s.mail == nil {
		return uuid.Nil, mailDisabled()
	}
	tok, err := s.repo.GetEmail2FAToken(ctx, hashSecret(token))
	if err != nil {
		return uuid.Nil, errors.New("invalid or expired token")
	}
	if time.Now().After(tok.ExpiresAt) {
		err = s.repo.DeleteEmail2FAToken(ctx, tok.ID)
		if err != nil {
			return uuid.Nil, errors.New("token expired, failed to delete it")
		}
		return uuid.Nil, errors.New("token expired")
	}
	return tok.UserID, nil
}

type LoginResult struct {
	User        *UserResponse
	TwoFAMethod string // "email", "totp", "webauthn"
	Requires2FA bool
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (*LoginResult, error) {
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	if req.Email == "" || req.Password == "" {
		return nil, ErrInvalidCredentials
	}
	user, err := s.repo.GetUserByEmail(ctx, req.Email)
	if err != nil {
		dummyCompare(req.Password)
		return nil, ErrInvalidCredentials
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	user2fa, err := s.repo.GetUser2FA(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	if user2fa != nil && user2fa.TOTPEnabled {
		return &LoginResult{
			TwoFAMethod: "totp",
			User:        toUserResponse(user),
			Requires2FA: true,
		}, nil
	}
	if user2fa != nil && user2fa.EmailEnabled {
		if s.mail == nil {
			return nil, mailDisabled()
		}
		rawToken, err := generateSecret()
		if err != nil {
			return nil, err
		}
		token := &Email2FAToken{
			UserID:    user.ID,
			TokenHash: hashSecret(rawToken),
		}
		if _, err := s.repo.CreateEmail2FAToken(ctx, token); err != nil {
			return nil, err
		}

		if err := s.Send2FAEmailLogin(ctx, user, rawToken); err != nil {
			return nil, err
		}

		return &LoginResult{
			TwoFAMethod: "email",
			User:        toUserResponse(user),
			Requires2FA: true,
		}, nil
	}

	return &LoginResult{
		User:        toUserResponse(user),
		Requires2FA: false,
	}, nil
}

func (s *Service) GetUserByID(ctx context.Context, id uuid.UUID) (*UserResponse, error) {
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return toUserResponse(user), nil
}

func (s *Service) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	username = strings.TrimSpace(username)
	return s.repo.GetUserByUsername(ctx, username)
}

func (s *Service) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	return s.repo.GetUserByEmail(ctx, email)
}

func (s *Service) DeleteAccount(ctx context.Context, userID uuid.UUID, password string) error {
	passwordHash, err := s.repo.GetUserPasswordHash(ctx, userID)
	if err != nil {
		return err
	}
	if err = bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid password")
	}
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteNewMailVerification(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteEmailVerifToken(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteEmail2FATokenByUserID(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeletePasswordTokenFromUserID(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteFriendRequestsWithUserID(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteFriendRelationsWithUserID(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteFriendMessagesFromUserID(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteAPIKey(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteUser2FA(ctx, userID)
	if err != nil {
		return err
	}
	err = s.repo.DeleteUser(ctx, userID)
	if err != nil {
		return err
	}
	return s.SendDeleteMail(ctx, user)
}

func (s *Service) RequestMailChange(ctx context.Context, userID uuid.UUID, email string) error {
	if s.mail == nil {
		if err := s.repo.UpdateEmail(ctx, userID, email); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		return s.repo.MarkEmailAsVerified(ctx, userID)
	}

	code, err := generateCodeForMailVerif()
	if err != nil {
		return err
	}
	userVerif := &NewMailVerify{
		UserID: userID,
		Code:   code,
		Email:  email,
	}

	mailContent := createMailVerificationMail(code)
	if _, err = s.repo.CreateNewMailVerification(ctx, userVerif); err != nil {
		return err
	}
	if err := s.sendMail(ctx, email, "Your verification code - ft_transcendence", mailContent); err != nil {
		return err
	}

	return nil
}

func (s *Service) CheckNewMailVerification(ctx context.Context, userID uuid.UUID, code string) error {
	if s.mail == nil {
		return mailDisabled()
	}
	verif, err := s.repo.GetNewMailVerificationByID(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "user does not exist")
	}
	if verif.EndsAt.Before(time.Now()) {
		return echo.NewHTTPError(http.StatusBadRequest, "timeout")
	}
	if verif.Code != code {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid code")
	}
	// Check a nouveau les conflits de mail au cas ou entre temps l'email ne soit plus utilisable somehow
	_, err = s.repo.GetUserByEmail(ctx, verif.Email)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	} else if err == nil {
		return ErrEmailAlreadyExists
	}
	if err := s.repo.UpdateEmail(ctx, userID, verif.Email); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if err := s.repo.MarkEmailAsVerified(ctx, userID); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return nil
}

func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, email, username string) error {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	email = strings.TrimSpace(strings.ToLower(email))
	username = strings.TrimSpace(username)
	if email != "" && user.Email != email {
		// Checks that the email is not already used.
		_, err = s.repo.GetUserByEmail(ctx, email)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		} else if err == nil {
			return ErrEmailAlreadyExists
		}

		err = s.RequestMailChange(ctx, userID, email)
		if err != nil {
			return err
		}
	}
	if username != "" && user.Username != username {
		// Checks that the username is not already used.
		_, err = s.repo.GetUserByUsername(ctx, username)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		} else if err == nil {
			return ErrUsernameAlreadyExists
		}

		err = s.repo.UpdateUsername(ctx, userID, username)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) GetDataFromUser(ctx context.Context, userID uuid.UUID) (*DataExport, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	friendList, err := s.repo.GetFriendListFromUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	friendRequestsSent, err := s.repo.GetFriendRequestsFromUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	friendRequestsReceived, err := s.repo.GetFriendRequestsToUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	friendMessages, err := s.repo.GetMessagesFromUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	matches, err := s.repo.GetMatchesFromUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	activated2FAMethods, err := s.repo.GetUser2FA(ctx, userID)
	if err != nil {
		return nil, err
	}
	err = s.sendExportMail(ctx, user)
	if err != nil {
		return nil, err
	}
	userData := new(DataExport)
	userData.Email = user.Email
	userData.Username = user.Username
	userData.ID = user.ID.String()
	userData.Verified = user.Verified
	userData.Friends = friendList
	userData.FriendRequestsSent = friendRequestsSent
	userData.FriendRequestsReceived = friendRequestsReceived
	userData.Messages = friendMessages
	userData.Matches = matches
	userData.TwoFA = TwoFAData{
		EmailEnabled:    activated2FAMethods.EmailEnabled,
		TOTPEnabled:     activated2FAMethods.TOTPEnabled,
		WebAuthnEnabled: activated2FAMethods.WebAuthnEnabled,
	}
	return userData, nil
}

func (s *Service) SetEmail2FA(ctx context.Context, userID uuid.UUID, enabled bool, password string) error {
	if enabled {
		if s.mail == nil {
			return mailDisabled()
		}
		user, err := s.repo.GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		if !user.Verified {
			return ErrEmailNotValidated
		}
		if err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
			return ErrInvalidCredentials
		}
	}

	if err := s.repo.SetEmail2FA(ctx, userID, enabled); err != nil {
		return err
	}
	return nil
}

func (s *Service) Get2FAInfos(ctx context.Context, userID uuid.UUID) (*TwoFAData, error) {
	activated2FAMethods, err := s.repo.GetUser2FA(ctx, userID)
	if err != nil {
		return nil, err
	}
	twoFA := &TwoFAData{
		EmailEnabled:    activated2FAMethods.EmailEnabled,
		TOTPEnabled:     activated2FAMethods.TOTPEnabled,
		WebAuthnEnabled: activated2FAMethods.WebAuthnEnabled,
	}
	return twoFA, nil
}

func (s *Service) SetupTOTP(ctx context.Context, password string, userID uuid.UUID) (*TOTPSetupResponse, error) {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if err = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "invalid password")
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "Transcendence",
		AccountName: user.Email,
	})
	if err != nil {
		return nil, err
	}

	if err := s.repo.SetTOTPSecret(ctx, userID, key.Secret()); err != nil {
		return nil, err
	}

	return &TOTPSetupResponse{
		Secret: key.Secret(),
		URL:    key.URL(),
	}, nil
}

func (s *Service) ConfirmTOTP(ctx context.Context, userID uuid.UUID, code string) error {
	cfg, err := s.repo.GetUser2FA(ctx, userID)
	if err != nil {
		return err
	}
	if cfg.TOTPSecret == "" {
		return ErrNotFound
	}
	if !totp.Validate(code, cfg.TOTPSecret) {
		return ErrInvalidCredentials
	}
	return s.repo.SetTOTPEnabled(ctx, userID, true)
}

func (s *Service) Validate2FALoginTOTP(ctx context.Context, userID uuid.UUID, code string) error {
	cfg, err := s.repo.GetUser2FA(ctx, userID)
	if err != nil {
		return err
	}
	if !cfg.TOTPEnabled || cfg.TOTPSecret == "" {
		return ErrInvalidCredentials
	}
	if !totp.Validate(code, cfg.TOTPSecret) {
		return ErrInvalidCredentials
	}
	return nil
}

func (s *Service) DisableTOTP(ctx context.Context, userID uuid.UUID) error {
	return s.repo.SetTOTPEnabled(ctx, userID, false)
}
