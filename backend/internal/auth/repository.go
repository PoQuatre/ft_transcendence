package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/driver/pgdriver"
)

var (
	ErrNotFound              = errors.New("user not found")
	ErrSessionNotFound       = errors.New("session not found")
	ErrAlreadyExists         = errors.New("email or username already used")
	ErrUsernameAlreadyExists = errors.New("username already used")
	ErrEmailAlreadyExists    = errors.New("email already used")
	ErrEmailNotValidated     = errors.New("email not validated")
)

type Repository interface {
	GetAPIKey(ctx context.Context, userID uuid.UUID) (*APIKey, error)
	SaveAPIKey(ctx context.Context, key *APIKey) error
	DeleteAPIKey(ctx context.Context, userID uuid.UUID) error
	UseAPIKey(ctx context.Context, hash string) (uuid.UUID, error)
	CreateUser(ctx context.Context, user *User) (*User, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetUserByUsername(ctx context.Context, username string) (*User, error)

	SetNewPasswordToUser(ctx context.Context, user *User, passwordhash string) (*User, error)

	GetUserVerificationByID(ctx context.Context, id uuid.UUID) (*UserVerify, error)
	CreateUserVerification(ctx context.Context, user *UserVerify) (*UserVerify, error)
	GetNewMailVerificationByID(ctx context.Context, id uuid.UUID) (*NewMailVerify, error)
	CreateNewMailVerification(ctx context.Context, user *NewMailVerify) (*NewMailVerify, error)
	DeleteNewMailVerification(ctx context.Context, id uuid.UUID) error

	MarkEmailAsVerified(ctx context.Context, UserID uuid.UUID) error

	CreatePasswordResetToken(ctx context.Context, reset *PasswordResetToken) (*PasswordResetToken, error)
	GetPasswordResetToken(ctx context.Context, tokenHash string) (*PasswordResetToken, error)
	DeletePasswordResetToken(ctx context.Context, tokenID uuid.UUID) error

	GetUserPasswordHash(ctx context.Context, userID uuid.UUID) (string, error)
	DeleteUser(ctx context.Context, userID uuid.UUID) error
	DeleteEmailVerifToken(ctx context.Context, userID uuid.UUID) error
	DeletePasswordTokenFromUserID(ctx context.Context, userID uuid.UUID) error
	DeleteFriendRequestsWithUserID(ctx context.Context, userID uuid.UUID) error
	DeleteFriendRelationsWithUserID(ctx context.Context, userID uuid.UUID) error
	DeleteFriendMessagesFromUserID(ctx context.Context, userID uuid.UUID) error

	UpdateEmail(ctx context.Context, userID uuid.UUID, email string) error
	UpdateUsername(ctx context.Context, userID uuid.UUID, username string) error

	GetFriendListFromUserID(ctx context.Context, userID uuid.UUID) ([]string, error)
	GetFriendRequestsFromUserID(ctx context.Context, userID uuid.UUID) ([]string, error)
	GetFriendRequestsToUserID(ctx context.Context, userID uuid.UUID) ([]string, error)
	GetMessagesFromUserID(ctx context.Context, userID uuid.UUID) ([]MessageExport, error)
	GetMatchesFromUserID(ctx context.Context, userID uuid.UUID) ([]MatchExport, error)

	CreateEmail2FAToken(ctx context.Context, token *Email2FAToken) (*Email2FAToken, error)
	GetEmail2FATokenByUserID(ctx context.Context, userID uuid.UUID) (*Email2FAToken, error)
	GetEmail2FAToken(ctx context.Context, tokenHash string) (*Email2FAToken, error)
	DeleteEmail2FAToken(ctx context.Context, tokenID uuid.UUID) error
	DeleteEmail2FATokenByUserID(ctx context.Context, userID uuid.UUID) error

	SetEmail2FA(ctx context.Context, userID uuid.UUID, enabled bool) error
	GetUser2FA(ctx context.Context, userID uuid.UUID) (*User2FA, error)
	CreateUser2FA(ctx context.Context, userID uuid.UUID) (*User2FA, error)
	DeleteUser2FA(ctx context.Context, userID uuid.UUID) error

	SetTOTPSecret(ctx context.Context, userID uuid.UUID, secret string) error
	SetTOTPEnabled(ctx context.Context, userID uuid.UUID, enabled bool) error
}

type bunRepository struct {
	db *bun.DB
}

func NewRepository(db *bun.DB) Repository {
	return &bunRepository{db: db}
}

func (r *bunRepository) GetAPIKey(ctx context.Context, userID uuid.UUID) (*APIKey, error) {
	key := new(APIKey)
	err := r.db.NewSelect().Model(key).Where("user_id = ?", userID).Scan(ctx)
	return key, err
}

func (r *bunRepository) SaveAPIKey(ctx context.Context, key *APIKey) error {
	_, err := r.db.NewInsert().Model(key).
		On("CONFLICT (user_id) DO UPDATE").
		Set("key_hash = EXCLUDED.key_hash").
		Set("prefix = EXCLUDED.prefix").
		Set("created_at = EXCLUDED.created_at").
		Set("last_used_at = NULL").
		Exec(ctx)
	return err
}

func (r *bunRepository) DeleteAPIKey(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().Model((*APIKey)(nil)).Where("user_id = ?", userID).Exec(ctx)
	return err
}

func (r *bunRepository) UseAPIKey(ctx context.Context, hash string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.NewUpdate().Model((*APIKey)(nil)).
		Set("last_used_at = current_timestamp").
		Where("key_hash = ?", hash).
		Returning("user_id").
		Scan(ctx, &id)
	return id, err
}

func (r *bunRepository) GetPasswordResetToken(ctx context.Context, tokenHash string) (*PasswordResetToken, error) {
	token := new(PasswordResetToken)

	err := r.db.NewSelect().
		Model(token).
		Where("token_hash = ?", tokenHash).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("password reset token not found: %w", err)
		}
		return nil, fmt.Errorf("failed to fetch password reset token: %w", err)
	}

	return token, nil
}

func (r *bunRepository) DeletePasswordResetToken(ctx context.Context, tokenID uuid.UUID) error {
	token := &PasswordResetToken{ID: tokenID}

	_, err := r.db.NewDelete().
		Model(token).
		WherePK().
		Returning("*").
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to delete password reset token: %w", err)
	}

	return nil
}

func (r *bunRepository) CreatePasswordResetToken(ctx context.Context, reset *PasswordResetToken) (*PasswordResetToken, error) {
	_, err := r.db.NewDelete().
		Model((*PasswordResetToken)(nil)).
		Where("user_id = ?", reset.UserID).
		Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to clean up old reset tokens: %w", err)
	}

	_, err = r.db.NewInsert().
		Model(reset).
		Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to insert password reset token: %w", err)
	}
	return reset, nil
}

func (r *bunRepository) MarkEmailAsVerified(ctx context.Context, userID uuid.UUID) error {
	res, err := r.db.NewUpdate().
		Model((*User)(nil)).
		Set("verified = ?", true).
		Where("id = ?", userID).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("mark email as verified: %w", err)
	}

	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *bunRepository) CreateUser(ctx context.Context, user *User) (*User, error) {
	if _, err := r.db.NewInsert().Model(user).Exec(ctx); err != nil {
		var pgErr pgdriver.Error
		if errors.As(err, &pgErr) && pgErr.Field('C') == "23505" {
			detail := pgErr.Field('D')
			switch {
			case strings.Contains(detail, "username"):
				return nil, ErrUsernameAlreadyExists
			case strings.Contains(detail, "email"):
				return nil, ErrEmailAlreadyExists
			default:
				return nil, ErrAlreadyExists
			}
		}
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) SetNewPasswordToUser(ctx context.Context, user *User, passwordhash string) (*User, error) {
	user.PasswordHash = passwordhash
	_, err := r.db.NewUpdate().
		Model(user).
		Column("password_hash").
		WherePK().
		Exec(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to update user password in database: %w", err)
	}
	return user, nil
}

func (r *bunRepository) GetNewMailVerificationByID(ctx context.Context, id uuid.UUID) (*NewMailVerify, error) {
	verif := new(NewMailVerify)
	err := r.db.NewSelect().Model(verif).Where("user_id = ?", id).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return verif, nil
}

func (r *bunRepository) DeleteNewMailVerification(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().Table("new_mail_verifications").Where("user_id = ?", userID).Exec(ctx)
	return err
}

func (r *bunRepository) CreateNewMailVerification(ctx context.Context, user *NewMailVerify) (*NewMailVerify, error) {
	_, err := r.db.NewInsert().
		Model(user).
		On("CONFLICT (user_id) DO UPDATE").
		Set("code = EXCLUDED.code").
		Set("email = EXCLUDED.email").
		Set("ends_at = EXCLUDED.ends_at").
		Returning("*").
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) CreateUserVerification(ctx context.Context, user *UserVerify) (*UserVerify, error) {
	_, err := r.db.NewInsert().
		Model(user).
		On("CONFLICT (user_id) DO UPDATE").
		Set("code = EXCLUDED.code").
		Set("ends_at = EXCLUDED.ends_at").
		Returning("*").
		Exec(ctx)
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) GetUserVerificationByID(ctx context.Context, id uuid.UUID) (*UserVerify, error) {
	user := new(UserVerify)
	err := r.db.NewSelect().Model(user).Where("user_id = ?", id).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	user := new(User)
	err := r.db.NewSelect().Model(user).Where("email = ?", email).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) GetUserByID(ctx context.Context, id uuid.UUID) (*User, error) {
	user := new(User)
	err := r.db.NewSelect().Model(user).Where("id = ?", id).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	user := new(User)
	err := r.db.NewSelect().Model(user).Where("LOWER(username) = LOWER(?)", username).Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) DeleteUser(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Table("users").
		Where("id = ?0", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) DeleteEmailVerifToken(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Table("user_verifications").
		Where("user_id = ?0", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) DeletePasswordTokenFromUserID(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Table("password_reset_tokens").
		Where("user_id = ?0", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) DeleteFriendRequestsWithUserID(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Table("friend_requests").
		Where("sender_id = ?0 OR receiver_id = ?0", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) DeleteFriendRelationsWithUserID(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Table("friend_relations").
		Where("user_id = ?0 OR friend_id = ?0", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) DeleteFriendMessagesFromUserID(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Table("friend_message").
		Where("sender_id = ?0", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) GetUserPasswordHash(ctx context.Context, userID uuid.UUID) (string, error) {
	var passwordHash string
	err := r.db.NewSelect().
		Table("users").
		Where("id = ?0", userID).
		Column("password_hash").
		Scan(ctx, &passwordHash)
	if err != nil {
		return "", err
	}
	return passwordHash, nil
}

func (r *bunRepository) UpdateEmail(ctx context.Context, userID uuid.UUID, email string) error {
	_, err := r.db.NewUpdate().
		Model((*User)(nil)).
		Set("email = ?0", email).
		Set("verified = false").
		Where("id = ?0", userID).
		Exec(ctx)
	if err != nil {
		return err
	}
	return nil
}

func (r *bunRepository) UpdateUsername(ctx context.Context, userID uuid.UUID, username string) error {
	_, err := r.db.NewUpdate().
		Model((*User)(nil)).
		Set("username = ?0", username).
		Where("id = ?0", userID).
		Exec(ctx)
	if err != nil {
		return err
	}
	return nil
}

func (r *bunRepository) GetFriendListFromUserID(ctx context.Context, userID uuid.UUID) ([]string, error) {
	var friends []string

	subQ := r.db.NewSelect().
		Table("friend_relations").
		ColumnExpr("CASE WHEN user_id = ?0 THEN friend_id ELSE user_id END AS target_friend_id", userID).
		Where("user_id = ?0 OR friend_id = ?0", userID)

	err := r.db.NewSelect().
		TableExpr("(?) AS friends_list", subQ).
		ColumnExpr("users.username AS username").
		Join("JOIN users ON users.id = friends_list.target_friend_id").
		Scan(ctx, &friends)
	if err != nil {
		return []string{}, err
	}
	if friends == nil {
		friends = []string{}
	}
	return friends, nil
}

func (r *bunRepository) GetFriendRequestsFromUserID(ctx context.Context, userID uuid.UUID) ([]string, error) {
	var friendsReq []string

	subQ := r.db.NewSelect().
		Table("friend_requests").
		Where("sender_id = ?0", userID).
		ColumnExpr("receiver_id AS target_friend_id")

	err := r.db.NewSelect().
		TableExpr("(?) AS friends_req", subQ).
		ColumnExpr("users.username AS username").
		Join("JOIN users ON users.id = friends_req.target_friend_id").
		Scan(ctx, &friendsReq)
	if err != nil {
		return []string{}, err
	}
	if friendsReq == nil {
		friendsReq = []string{}
	}
	return friendsReq, nil
}

func (r *bunRepository) GetFriendRequestsToUserID(ctx context.Context, userID uuid.UUID) ([]string, error) {
	var friendsReq []string

	subQ := r.db.NewSelect().
		Table("friend_requests").
		Where("receiver_id = ?0", userID).
		ColumnExpr("sender_id AS target_friend_id")

	err := r.db.NewSelect().
		TableExpr("(?) AS friends_req", subQ).
		ColumnExpr("users.username AS username").
		Join("JOIN users ON users.id = friends_req.target_friend_id").
		Scan(ctx, &friendsReq)
	if err != nil {
		return []string{}, err
	}
	if friendsReq == nil {
		friendsReq = []string{}
	}
	return friendsReq, nil
}

func (r *bunRepository) GetMessagesFromUserID(ctx context.Context, userID uuid.UUID) ([]MessageExport, error) {
	var msg []MessageExport

	subQ := r.db.NewSelect().
		Table("friend_message").
		Where("sender_id = ?0", userID).
		Column("body", "created_at").
		ColumnExpr("receiver_id AS target_friend_id")

	err := r.db.NewSelect().
		TableExpr("(?) AS friend_msg", subQ).
		ColumnExpr("users.username AS receiver_name").
		Column("friend_msg.body").
		ColumnExpr("friend_msg.created_at AS sent_at").
		Join("JOIN users ON users.id = friend_msg.target_friend_id").
		Scan(ctx, &msg)
	if err != nil {
		return nil, err
	}
	if msg == nil {
		msg = []MessageExport{}
	}
	return msg, nil
}

func (r *bunRepository) GetMatchesFromUserID(ctx context.Context, userID uuid.UUID) ([]MatchExport, error) {
	matches := make([]MatchExport, 0)
	err := r.db.NewSelect().
		TableExpr("match_players AS p").
		ColumnExpr("m.id AS match_id, m.ended_at, p.kills, p.destroyed_resources, p.deaths, p.total_xp, p.max_xp").
		Join("JOIN matches AS m ON m.id = p.match_id").
		Where("p.user_id = ?", userID).
		OrderExpr("m.ended_at DESC, m.id DESC").
		Scan(ctx, &matches)
	return matches, err
}

func (r *bunRepository) CreateEmail2FAToken(ctx context.Context, token *Email2FAToken) (*Email2FAToken, error) {
	if _, err := r.db.NewDelete().
		Model((*Email2FAToken)(nil)).
		Where("user_id = ?", token.UserID).
		Exec(ctx); err != nil {
		return nil, err
	}

	if _, err := r.db.NewInsert().
		Model(token).
		Exec(ctx); err != nil {
		return nil, err
	}
	return token, nil
}

func (r *bunRepository) GetEmail2FATokenByUserID(ctx context.Context, userID uuid.UUID) (*Email2FAToken, error) {
	token := new(Email2FAToken)
	err := r.db.NewSelect().
		Model(token).
		Where("user_id = ?", userID).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return token, nil
}

func (r *bunRepository) GetEmail2FAToken(ctx context.Context, tokenHash string) (*Email2FAToken, error) {
	token := new(Email2FAToken)
	err := r.db.NewSelect().
		Model(token).
		Where("token_hash = ?", tokenHash).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return token, nil
}

func (r *bunRepository) DeleteEmail2FATokenByUserID(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Model((*Email2FAToken)(nil)).
		Where("user_id = ?", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) DeleteEmail2FAToken(ctx context.Context, tokenID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Model((*Email2FAToken)(nil)).
		Where("id = ?", tokenID).
		Exec(ctx)
	return err
}

func (r *bunRepository) GetUser2FA(ctx context.Context, userID uuid.UUID) (*User2FA, error) {
	cfg := new(User2FA)
	err := r.db.NewSelect().
		Model(cfg).
		Where("user_id = ?", userID).
		Scan(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return cfg, nil
}

func (r *bunRepository) CreateUser2FA(ctx context.Context, userID uuid.UUID) (*User2FA, error) {
	user := &User2FA{UserID: userID}
	if _, err := r.db.NewInsert().
		Model(user).
		On("CONFLICT (user_id) DO NOTHING").
		Exec(ctx); err != nil {
		return nil, err
	}
	return user, nil
}

func (r *bunRepository) DeleteUser2FA(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.NewDelete().
		Model((*User2FA)(nil)).
		Where("user_id = ?", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) SetEmail2FA(ctx context.Context, userID uuid.UUID, enabled bool) error {
	res, err := r.db.NewUpdate().
		Model((*User2FA)(nil)).
		Set("email_enabled = ?", enabled).
		Where("user_id = ?", userID).
		Exec(ctx)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *bunRepository) SetTOTPSecret(ctx context.Context, userID uuid.UUID, secret string) error {
	_, err := r.db.NewUpdate().
		Model((*User2FA)(nil)).
		Set("totp_secret = ?", secret).
		Where("user_id = ?", userID).
		Exec(ctx)
	return err
}

func (r *bunRepository) SetTOTPEnabled(ctx context.Context, userID uuid.UUID, enabled bool) error {
	q := r.db.NewUpdate().
		Model((*User2FA)(nil)).
		Set("totp_enabled = ?", enabled).
		Where("user_id = ?", userID)
	if !enabled {
		q = q.Set("totp_secret = NULL")
	}
	_, err := q.Exec(ctx)
	return err
}
