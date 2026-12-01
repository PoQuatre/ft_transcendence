package database

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/PoQuatre/ft_transcendence/backend/internal/auth"
	"github.com/PoQuatre/ft_transcendence/backend/internal/friends"
)

type session struct {
	bun.BaseModel `bun:"table:sessions"`
	Expiry        time.Time `bun:"expiry,notnull"`
	Token         string    `bun:"token,pk,type:text"`
	Data          []byte    `bun:"data,notnull"`
}

//nolint:govet // Field order follows the database column order.
type match struct {
	bun.BaseModel `bun:"table:matches"`
	ID            uuid.UUID `bun:",type:uuid,pk,default:uuidv7()"`
	EndedAt       time.Time `bun:",notnull"`
}

//nolint:govet // Field order follows the database column order.
type matchPlayer struct {
	bun.BaseModel      `bun:"table:match_players"`
	ID                 int64      `bun:",pk,identity"`
	MatchID            uuid.UUID  `bun:",type:uuid,notnull,unique:match_players_match_id_user_id_key"`
	UserID             *uuid.UUID `bun:",type:uuid,unique:match_players_match_id_user_id_key"`
	WasRegistered      bool       `bun:",notnull"`
	Kills              int64      `bun:",notnull"`
	DestroyedResources int64      `bun:",notnull"`
	Deaths             int64      `bun:",notnull"`
	TotalXP            int64      `bun:",notnull"`
	MaxXP              int64      `bun:",notnull"`
	Match              *match     `bun:"rel:belongs-to,join:match_id=id"`
	User               *auth.User `bun:"rel:belongs-to,join:user_id=id"`
}

func Models() []any {
	return []any{
		(*auth.User2FA)(nil),
		(*auth.Email2FAToken)(nil),
		(*auth.NewMailVerify)(nil),
		(*auth.APIKey)(nil),
		(*auth.User)(nil),
		(*auth.UserVerify)(nil),
		(*auth.PasswordResetToken)(nil),
		(*friends.FriendRelations)(nil),
		(*friends.FriendRequests)(nil),
		(*friends.FriendMessage)(nil),
		(*session)(nil),
		(*match)(nil),
		(*matchPlayer)(nil),
	}
}
