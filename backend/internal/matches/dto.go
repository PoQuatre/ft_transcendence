// Package matches stores completed matches and serves their statistics.
package matches

import (
	"time"

	"github.com/google/uuid"
)

//nolint:govet // Field order follows the API response.
type Player struct {
	UserID             *uuid.UUID `json:"user_id" bun:"user_id" extensions:"x-nullable" format:"uuid"`
	UserStatus         string     `json:"user_status" bun:"user_status" enums:"registered,guest,deleted"`
	Username           *string    `json:"username" bun:"username" extensions:"x-nullable"`
	Kills              int64      `json:"kills" bun:"kills" minimum:"0"`
	DestroyedResources int64      `json:"destroyed_resources" bun:"destroyed_resources" minimum:"0"`
	Deaths             int64      `json:"deaths" bun:"deaths" minimum:"0"`
	TotalXP            int64      `json:"total_xp" bun:"total_xp" minimum:"0"`
	MaxXP              int64      `json:"max_xp" bun:"max_xp" minimum:"0"`
}

//nolint:govet // Field order follows the API response.
type Match struct {
	MatchID uuid.UUID `json:"match_id" bun:"match_id" format:"uuid"`
	EndedAt time.Time `json:"ended_at" bun:"ended_at" format:"date-time"`
	Players []Player  `json:"players" bun:"-"`
}

type History struct {
	Matches []Match `json:"matches"`
	Limit   int     `json:"limit"`
	Offset  int     `json:"offset"`
}

// Stats sums every completed match of a registered user. A match is won when
// nobody has more XP, or the same XP and more kills; ties are shared and a
// match where the player scored nothing is never won.
//
//nolint:govet // Field order follows the API response.
type Stats struct {
	UserID             uuid.UUID `json:"user_id" bun:"user_id" format:"uuid"`
	Username           string    `json:"username" bun:"username"`
	Rank               int64     `json:"rank" bun:"rank" minimum:"1"`
	Matches            int64     `json:"matches" bun:"matches" minimum:"0"`
	Wins               int64     `json:"wins" bun:"wins" minimum:"0"`
	Kills              int64     `json:"kills" bun:"kills" minimum:"0"`
	DestroyedResources int64     `json:"destroyed_resources" bun:"destroyed_resources" minimum:"0"`
	Deaths             int64     `json:"deaths" bun:"deaths" minimum:"0"`
	TotalXP            int64     `json:"total_xp" bun:"total_xp" minimum:"0"`
	BestXP             int64     `json:"best_xp" bun:"best_xp" minimum:"0"`
}

type Leaderboard struct {
	Players []Stats `json:"players"`
	Total   int64   `json:"total"`
	Limit   int     `json:"limit"`
	Offset  int     `json:"offset"`
}
