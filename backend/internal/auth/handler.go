// Package auth owns the /auth endpoint set and its handler, service and repository layers.
package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"github.com/PoQuatre/ft_transcendence/backend/internal/helpers"
)

type handler struct {
	service        *Service
	validator      *helpers.CustomValidator
	sessionManager *scs.SessionManager
	onLogout       func(string)
}

const LogoutPath = "/logout"

func RegisterRoutes(group *echo.Group, service *Service, sessionManager *scs.SessionManager, val *helpers.CustomValidator, onLogout func(string)) {
	h := handler{
		service:        service,
		validator:      val,
		sessionManager: sessionManager,
		onLogout:       onLogout,
	}

	group.POST("/signup", h.signup)
	group.POST("/login", h.login, Middleware(sessionManager, service, AnonymousAllowed))
	group.POST(LogoutPath, h.logout, Middleware(sessionManager, service, AnonymousAllowed))
	group.POST("/verify-email/request", h.requestEmailVerification, Middleware(sessionManager, service, AuthenticatedUser))
	group.POST("/verify-email/confirm", h.confirmEmailVerification, Middleware(sessionManager, service, AuthenticatedUser))
	group.POST("/verify-email/confirm-new-email", h.confirmNewEmailVerification, Middleware(sessionManager, service, AuthenticatedUser))
	group.POST("/change-password", h.changePassword, Middleware(sessionManager, service, AuthenticatedUser))

	group.POST("/forgot-password", h.forgotPassword) // Sends the mail with the link
	group.POST("/reset-password", h.resetPassword)   // Sent by the link in the mail

	group.GET("/me", h.me, APIKeyMiddleware(sessionManager, service, AuthenticatedUser))
	group.DELETE("/me", h.deleteAccount, Middleware(sessionManager, service, AuthenticatedUser))
	group.PATCH("/me", h.changeEmailAndUsername, Middleware(sessionManager, service, AuthenticatedUser))
	group.GET("/me/export", h.exportData, Middleware(sessionManager, service, AuthenticatedUser))

	group.GET("/api-key", h.getAPIKey, Middleware(sessionManager, service, VerifiedUser))
	group.POST("/api-key", h.createAPIKey, Middleware(sessionManager, service, VerifiedUser))
	group.DELETE("/api-key", h.deleteAPIKey, Middleware(sessionManager, service, VerifiedUser))

	group.POST("/2fa/email/verify", h.verify2FAMailLogin)
	group.PATCH("/2fa/email", h.updateEmail2FA, Middleware(sessionManager, service, AuthenticatedUser)) // Sent by the link in the mail
	group.GET("/2fa", h.get2FAInfos, Middleware(sessionManager, service, VerifiedUser))

	group.POST("/2fa/totp/setup", h.setupTOTP, Middleware(sessionManager, service, AuthenticatedUser))
	group.POST("/2fa/totp/confirm", h.confirmTOTP, Middleware(sessionManager, service, AuthenticatedUser))
	group.POST("/2fa/totp/verify", h.verify2FATOTPLogin)
	group.DELETE("/2fa/totp", h.disableTOTP, Middleware(sessionManager, service, AuthenticatedUser))
}

func apiError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	case errors.Is(err, ErrInvalidCredentials),
		errors.Is(err, ErrEmailNotValidated):
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrAlreadyExists),
		errors.Is(err, ErrEmailAlreadyExists),
		errors.Is(err, ErrUsernameAlreadyExists):
		return echo.NewHTTPError(http.StatusConflict, err.Error())
	default:
		return err
	}
}

// setupTOTP godoc
// @Summary      Setup TOTP 2FA
// @Description  Generates a new TOTP secret and otpauth URL for the authenticated user. Does not enable TOTP until confirmed.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        code body auth.TOTPSetupRequest true "Password"
// @Success      200 {object} auth.TOTPSetupResponse "TOTP secret and QR code URL"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/2fa/totp/setup [post].
func (h *handler) setupTOTP(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, ok := UserID(ctx)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}
	var req TOTPSetupRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if err := h.validator.Validate(&req); err != nil {
		return apiError(err)
	}
	res, err := h.service.SetupTOTP(ctx, req.Password, userID)
	if err != nil {
		return apiError(err)
	}

	return c.JSON(http.StatusOK, res)
}

// confirmTOTP godoc
// @Summary      Confirm and enable TOTP 2FA
// @Description  Validates a 6-digit TOTP code against the pending secret and enables TOTP 2FA for the authenticated user.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        code body auth.TOTPCodeRequest true "6-digit TOTP code"
// @Success      200 {object} map[string]string "totp 2fa enabled"
// @Failure      400 {object} map[string]string "invalid request body or invalid code"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      404 {object} map[string]string "totp setup not found"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/2fa/totp/confirm [post].
func (h *handler) confirmTOTP(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, ok := UserID(ctx)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	var req TOTPCodeRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if len(req.Code) != 6 {
		return echo.NewHTTPError(http.StatusBadRequest, "code must be 6 digits")
	}

	if err := h.service.ConfirmTOTP(ctx, userID, req.Code); err != nil {
		return apiError(err)
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "totp 2fa enabled"})
}

// disableTOTP godoc
// @Summary      Disable TOTP 2FA
// @Description  Disables TOTP two-factor authentication and clears the stored TOTP secret for the authenticated user.
// @Tags         Auth
// @Produce      json
// @Success      200 {object} map[string]string "totp 2fa disabled"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/2fa/totp [delete].
func (h *handler) disableTOTP(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, ok := UserID(ctx)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	if err := h.service.DisableTOTP(ctx, userID); err != nil {
		return apiError(err)
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "totp 2fa disabled"})
}

// verify2FATOTPLogin godoc
// @Summary      Verify TOTP 2FA code during login
// @Description  Completes login by verifying the 6-digit TOTP code against the pending 2FA session.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        code body auth.TOTPCodeRequest true "6-digit TOTP code"
// @Success      200 {object} map[string]string "login successful"
// @Failure      400 {object} map[string]string "invalid request body or invalid code"
// @Failure      401 {object} map[string]string "no pending 2fa session"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/2fa/totp/verify [post].
func (h *handler) verify2FATOTPLogin(c *echo.Context) error {
	ctx := c.Request().Context()

	rawUserID := h.sessionManager.GetString(ctx, "pending_2fa_user_id")
	if rawUserID == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "no pending 2fa session")
	}

	userID, err := uuid.Parse(rawUserID)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid pending 2fa session")
	}

	staySignedIn := h.sessionManager.GetBool(ctx, "pending_2fa_stay_signed_in")

	var req TOTPCodeRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if len(req.Code) != 6 {
		return echo.NewHTTPError(http.StatusBadRequest, "code must be 6 digits")
	}
	if err := h.service.Validate2FALoginTOTP(ctx, userID, req.Code); err != nil {
		return apiError(err)
	}

	if err := h.sessionManager.RenewToken(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to renew session")
	}

	h.sessionManager.Remove(ctx, "pending_2fa_user_id")
	h.sessionManager.Remove(ctx, "pending_2fa_stay_signed_in")

	lifetime := 24 * time.Hour
	if staySignedIn {
		lifetime = 90 * 24 * time.Hour
	}
	h.sessionManager.RememberMe(ctx, staySignedIn)
	h.sessionManager.SetDeadline(ctx, time.Now().Add(lifetime))
	h.sessionManager.Put(ctx, "stay_signed_in", staySignedIn)
	h.sessionManager.Put(ctx, "last_activity", time.Now().UnixNano())
	h.sessionManager.Put(ctx, "user_id", userID.String())

	return c.JSON(http.StatusOK, map[string]string{"message": "successfully logged in."})
}

// get2FAInfos godoc
// @Summary      Get user 2FA settings
// @Description  Retrieves the enabled status of all two-factor authentication methods (email, TOTP, WebAuthn) for the authenticated user.
// @Tags         Auth
// @Produce      json
// @Success      200 {object} auth.TwoFAData "User 2FA status"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      404 {object} map[string]string "2FA configuration not found"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/2fa [get].
func (h *handler) get2FAInfos(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, ok := UserID(ctx)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}
	data, err := h.service.Get2FAInfos(ctx, userID)
	if err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusOK, data)
}

// updateEmail2FA godoc
// @Summary      Enable or disable email 2FA
// @Description  Updates the email two-factor authentication setting for the authenticated user. Requires a verified email address to enable.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        settings body auth.UpdateEmail2FARequest true "Email 2FA toggle"
// @Success      200 {object} map[string]string "email 2fa updated"
// @Failure      400 {object} map[string]string "invalid request body or email not verified"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/2fa/email [patch].
func (h *handler) updateEmail2FA(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, ok := UserID(ctx)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "unauthorized")
	}

	var req UpdateEmail2FARequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	if err := h.validator.Validate(&req); err != nil {
		return apiError(err)
	}

	if err := h.service.SetEmail2FA(ctx, userID, req.Enabled, req.Password); err != nil {
		return apiError(err)
	}

	msg := "email 2FA disabled"
	if req.Enabled {
		msg = "email 2FA enabled"
	}
	return c.JSON(http.StatusOK, map[string]string{"message": msg})
}

// verify2FAMailLogin godoc
// @Summary      Verify email 2FA login token
// @Description  Validates the one-time email magic-link token against the pending 2FA session and completes authentication by setting the user session cookie.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        token body auth.TwoFAMailValidateRequest true "Email 2FA verification token"
// @Success      200 {object} map[string]string "successfully logged in."
// @Failure      400 {object} map[string]string "invalid request body, invalid token, or expired token"
// @Failure      401 {object} map[string]string "no pending 2fa login or token does not match pending session"
// @Failure      500 {object} map[string]string "failed to renew session or internal server error"
// @Router       /api/auth/2fa/email/verify [post].
func (h *handler) verify2FAMailLogin(c *echo.Context) error {
	ctx := c.Request().Context()
	var req TwoFAMailValidateRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	pendingUserID, ok := h.sessionManager.Get(ctx, "pending_2fa_user_id").(string)
	if !ok {
		return echo.NewHTTPError(http.StatusUnauthorized, "no pending 2fa login")
	}
	staySignedIn := h.sessionManager.GetBool(ctx, "pending_2fa_stay_signed_in")
	userID, err := h.service.Validate2FALoginMail(ctx, req.Token)
	if err != nil {
		return apiError(err)
	}
	if userID.String() != pendingUserID {
		return echo.NewHTTPError(http.StatusUnauthorized, "token does not match pending session")
	}

	if err := h.sessionManager.RenewToken(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to renew session")
	}

	h.sessionManager.Remove(ctx, "pending_2fa_user_id")
	h.sessionManager.Remove(ctx, "pending_2fa_stay_signed_in")

	lifetime := 24 * time.Hour
	if staySignedIn {
		lifetime = 90 * 24 * time.Hour
	}
	h.sessionManager.RememberMe(ctx, staySignedIn)
	h.sessionManager.SetDeadline(ctx, time.Now().Add(lifetime))
	h.sessionManager.Put(ctx, "stay_signed_in", staySignedIn)
	h.sessionManager.Put(ctx, "last_activity", time.Now().UnixNano())
	h.sessionManager.Put(ctx, "user_id", userID.String())

	return c.JSON(http.StatusOK, map[string]string{"message": "successfully logged in."})
}

// resetPassword godoc
// @Summary      Reset password
// @Description  Resets user password using a valid reset token
// @Tags         Password Reset
// @Accept       json
// @Produce      json
// @Param        request body auth.ResetPasswordRequest true "Reset token and new password"
// @Success      200 {object} map[string]string "password successfully updated."
// @Failure      400 {object} map[string]string "invalid request body or validation error"
// @Router       /api/auth/reset-password [post].
func (h *handler) resetPassword(c *echo.Context) error {
	ctx := c.Request().Context()
	var req ResetPasswordRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if err := h.validator.Validate(&req); err != nil {
		return err
	}
	if err := h.service.ResetPasswordWithToken(ctx, req.Token, req.Password); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "password successfully updated."})
}

// forgotPassword godoc
// @Summary      Request password reset
// @Description  Sends a password reset email with a magic link if the account exists
// @Tags         Password Reset
// @Accept       json
// @Produce      json
// @Param        request body auth.ForgotPasswordRequest true "User email"
// @Success      200 {object} map[string]string "email successfully sent."
// @Failure      400 {object} map[string]string "invalid request body or email not verified"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/forgot-password [post].
func (h *handler) forgotPassword(c *echo.Context) error {
	ctx := c.Request().Context()
	var req ForgotPasswordRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if h.service.mail == nil {
		return mailDisabled()
	}
	user, err := h.service.GetUserByEmail(ctx, req.Email)
	if err != nil {
		return apiError(err)
	}

	if err := h.service.SendForgotPasswordMail(ctx, user); err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "email successfully sent."})
}

// changePassword godoc
// @Summary      Change user password
// @Description  Requires the session cookie from login. Changes the user's password after verifying the old password.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request body auth.ChangePasswordRequest true "Old and new passwords"
// @Success      200 {object} map[string]string "password successfully changed."
// @Failure      400 {object} map[string]string "invalid request body, validation error, or incorrect old password"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      404 {object} map[string]string "found no corresponding user"
// @Failure      500 {object} map[string]string "invalid session user id or internal server error"
// @Router       /api/auth/change-password [post].
func (h *handler) changePassword(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, _ := UserID(ctx)
	var err error
	var req ChangePasswordRequest
	if err = c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if err = h.validator.Validate(&req); err != nil {
		return apiError(err)
	}
	err = h.service.ChangeUserPassword(ctx, userID, req.OldPassword, req.NewPassword)
	if err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "password successfully changed."})
}

// confirmNewEmailVerification godoc
// @Summary      Confirm new email verification
// @Description  Requires the session cookie from login. Validates the user's email using the verification code sent by email.
// @Tags         Verification
// @Accept       json
// @Produce      json
// @Param        request body auth.MailVerificationRequest true "Verification code"
// @Success      200 {object} map[string]string "user email successfully validated"
// @Failure      400 {object} map[string]string "invalid request body or verification code"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      500 {object} map[string]string "invalid session user id or internal server error"
// @Router       /api/auth/verify-email/confirm-new-email [post].
func (h *handler) confirmNewEmailVerification(c *echo.Context) error {
	ctx := c.Request().Context()
	var req MailVerificationRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	userID, _ := UserID(ctx)
	if err := h.service.CheckNewMailVerification(ctx, userID, req.Code); err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "user email successfully validated"})
}

// confirmEmailVerification godoc
// @Summary      Confirm email verification
// @Description  Requires the session cookie from login. Validates the user's email using the verification code sent by email.
// @Tags         Verification
// @Accept       json
// @Produce      json
// @Param        request body auth.MailVerificationRequest true "Verification code"
// @Success      200 {object} map[string]string "user email successfully validated"
// @Failure      400 {object} map[string]string "invalid request body or verification code"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      500 {object} map[string]string "invalid session user id or internal server error"
// @Router       /api/auth/verify-email/confirm [post].
func (h *handler) confirmEmailVerification(c *echo.Context) error {
	ctx := c.Request().Context()
	var req MailVerificationRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	userID, _ := UserID(ctx)
	if err := h.service.CheckVerificationEmail(ctx, userID, req.Code); err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "user email successfully validated"})
}

// requestEmailVerification godoc
// @Summary      Request email verification
// @Description  Requires the session cookie from login. Sends a new verification email if the user's email is not verified yet.
// @Tags         Verification
// @Produce      json
// @Success      200 {object} map[string]string "email verification sent"
// @Failure      400 {object} map[string]string "email already verified"
// @Failure      401 {object} map[string]string "unauthorized or invalid session user id"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/verify-email/request [post].
func (h *handler) requestEmailVerification(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, _ := UserID(ctx)
	user, err := h.service.GetUserByID(ctx, userID)
	if err != nil {
		return apiError(err)
	}

	if user.Verified {
		return echo.NewHTTPError(http.StatusBadRequest, "email already verified")
	}

	if err := h.service.SendVerificationEmail(ctx, userID, user.Email); err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "email verification sent"})
}

// signup godoc
// @Summary      User registration
// @Description  Registers a new user account, triggers verification email, and returns user profile
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request body auth.SignupRequest true "Registration credentials"
// @Success      201 {object} auth.UserResponse
// @Failure      400 {object} map[string]string "invalid request body or validation error"
// @Failure      409 {object} map[string]string "username or email already taken"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/signup [post].
func (h *handler) signup(c *echo.Context) error {
	var req SignupRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	if err := h.validator.Validate(&req); err != nil {
		return err
	}

	userResp, err := h.service.SignUp(c.Request().Context(), req)
	if err != nil {
		return apiError(err)
	}

	return c.JSON(http.StatusCreated, userResp)
}

// login godoc
// @Summary      User login
// @Description  Authenticates user credentials. Sets a session cookie immediately if 2FA is disabled, or creates a temporary 10-minute pending 2FA session and sends a verification challenge when 2FA is enabled.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        credentials body auth.LoginRequest true "Login credentials"
// @Success      200 {object} auth.LoginResponse "Logged in successfully or 2FA challenge required"
// @Failure      400 {object} map[string]string "already logged in, invalid request body, or validation error"
// @Failure      401 {object} map[string]string "invalid email or password"
// @Failure      500 {object} map[string]string "failed to renew session or internal server error"
// @Router       /api/auth/login [post].
func (h *handler) login(c *echo.Context) error {
	if _, ok := UserID(c.Request().Context()); ok {
		return echo.NewHTTPError(http.StatusBadRequest, "already logged in")
	}

	var req LoginRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	if err := h.validator.Validate(&req); err != nil {
		return err
	}

	res, err := h.service.Login(c.Request().Context(), req)
	if err != nil {
		return apiError(err)
	}

	if err := h.sessionManager.RenewToken(c.Request().Context()); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to renew session")
	}

	if res.Requires2FA {
		h.sessionManager.SetDeadline(c.Request().Context(), time.Now().Add(10*time.Minute))
		h.sessionManager.Put(c.Request().Context(), "pending_2fa_user_id", res.User.ID)
		h.sessionManager.Put(c.Request().Context(), "pending_2fa_stay_signed_in", req.StaySignedIn)

		return c.JSON(http.StatusOK, LoginResponse{
			Message:     "2FA verification required",
			Requires2FA: true,
			Method:      res.TwoFAMethod,
		})
	}

	lifetime := 24 * time.Hour
	if req.StaySignedIn {
		lifetime = 90 * 24 * time.Hour
	}
	h.sessionManager.RememberMe(c.Request().Context(), req.StaySignedIn)
	h.sessionManager.SetDeadline(c.Request().Context(), time.Now().Add(lifetime))
	h.sessionManager.Put(c.Request().Context(), "stay_signed_in", req.StaySignedIn)
	h.sessionManager.Put(c.Request().Context(), "last_activity", time.Now().UnixNano())
	h.sessionManager.Put(c.Request().Context(), "user_id", res.User.ID)

	return c.JSON(http.StatusOK, LoginResponse{
		Message:     "logged in successfully",
		Requires2FA: false,
	})
}

// logout godoc
// @Summary      User logout
// @Description  Requires the session cookie from login. Destroys the current user session.
// @Tags         Auth
// @Produce      json
// @Success      200 {object} map[string]string "logged out successfully"
// @Failure      400 {object} map[string]string "not logged in"
// @Failure      500 {object} map[string]string "failed to destroy session"
// @Router       /api/auth/logout [post].
func (h *handler) logout(c *echo.Context) error {
	ctx := c.Request().Context()
	_, ok := UserID(ctx)
	if !ok {
		return echo.NewHTTPError(http.StatusBadRequest, "not logged in")
	}

	sessionID := h.sessionManager.Token(ctx)
	if err := h.sessionManager.Destroy(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to destroy session")
	}
	if h.onLogout != nil {
		h.onLogout(sessionID)
	}

	return c.JSON(http.StatusOK, map[string]any{"message": "logged out successfully"})
}

// me godoc
// @Summary      Get current user profile
// @Description  Accepts the login session cookie or X-API-Key. A supplied key takes precedence; invalid keys never fall back to the session.
// @Description  Rolling limits: 60 API-key attempts per IP and 60 authenticated attempts per key per minute. The IP limit applies before authentication, including valid keys. Limits are in memory and reset on backend restart.
// @Tags         User
// @Produce      json
// @Security     SessionCookie
// @Security     APIKeyAuth
// @Success      200 {object} auth.UserResponse
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      429 {object} map[string]string "API key rate limit exceeded"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/me [get].
func (h *handler) me(c *echo.Context) error {
	userID, _ := UserID(c.Request().Context())
	userResp, err := h.service.GetUserByID(c.Request().Context(), userID)
	if err != nil {
		return apiError(err)
	}

	return c.JSON(http.StatusOK, userResp)
}

// deleteAccount godoc
// @Summary      Delete your account data
// @Description  Requires the session cookie from login. Delete User's data.
// @Tags         User
// @Accept       json
// @Produce      json
// @Param        credentials body auth.DeleteAccountRequest true "password"
// @Success      200 {object} map[string]string "successfully deleted account."
// @Failure      400 {object} map[string]string "invalid password"
// @Failure      400 {object} map[string]string "invalid request body"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/me [delete].
func (h *handler) deleteAccount(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, _ := UserID(ctx)
	var err error
	var req DeleteAccountRequest
	if err = c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if err = h.validator.Validate(&req); err != nil {
		return apiError(err)
	}
	err = h.service.DeleteAccount(ctx, userID, req.Password)
	if err != nil {
		return apiError(err)
	}

	h.sessionManager.Remove(c.Request().Context(), "user_id")
	return c.JSON(http.StatusNoContent, map[string]any{"message": "successfully deleted account."})
}

// changeEmailAndUsername godoc
// @Summary      Change profile
// @Description  Requires the session cookie from login. Change User's mail and/or password.
// @Tags         User
// @Accept       json
// @Produce      json
// @Param        credentials body auth.PatchProfileRequest true "email and username"
// @Success      200 {object} map[string]string "successfully updated profile."
// @Failure      400 {object} map[string]string "invalid request body"
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      409 {object} map[string]string "email or username already used"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/me [patch].
func (h *handler) changeEmailAndUsername(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, _ := UserID(ctx)
	var req PatchProfileRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if err := h.validator.Validate(&req); err != nil {
		return apiError(err)
	}
	if err := h.service.UpdateProfile(ctx, userID, req.Email, req.Username); err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusNoContent, map[string]any{"message": "successfully updated profile."})
}

// exportData    godoc
// @Summary      Export your account data
// @Description  Requires the session cookie from login. Export User's data.
// @Tags         User
// @Produce      json
// @Success      200 {object} auth.DataExport
// @Failure      401 {object} map[string]string "unauthorized"
// @Failure      500 {object} map[string]string "internal server error"
// @Router       /api/auth/me/export [get].
func (h *handler) exportData(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, _ := UserID(ctx)
	dataResponse, err := h.service.GetDataFromUser(ctx, userID)
	if err != nil {
		return apiError(err)
	}
	return c.JSON(http.StatusOK, dataResponse)
}
