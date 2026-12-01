// Package matches stores completed matches and serves their statistics.
package matches

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"

	"github.com/PoQuatre/ft_transcendence/backend/internal/auth"
)

// PlayerInput identifies a registered user by ID, or a guest with a nil UserID.
type PlayerInput struct {
	UserID             *uuid.UUID
	Kills              int64
	DestroyedResources int64
	Deaths             int64
	MaxXP              int64
}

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

type Repository struct{ db *bun.DB }

func NewRepository(db *bun.DB) *Repository { return &Repository{db: db} }

// Save writes a completed match and all its players atomically. A nil UserID
// denotes a guest; deleted registered users are retained without an ID.
func (r *Repository) Save(ctx context.Context, endedAt time.Time, players []PlayerInput) (uuid.UUID, error) {
	if endedAt.IsZero() || len(players) == 0 {
		return uuid.Nil, errors.New("end time and players are required")
	}
	seen := make(map[uuid.UUID]bool)
	for _, p := range players {
		if p.UserID != nil {
			if *p.UserID == uuid.Nil || seen[*p.UserID] {
				return uuid.Nil, errors.New("invalid or duplicate user id")
			}
			seen[*p.UserID] = true
		}
		if p.Kills < 0 || p.DestroyedResources < 0 || p.Deaths < 0 || p.MaxXP < 0 ||
			p.Kills > (math.MaxInt64-p.DestroyedResources)/5 || p.MaxXP > p.Kills*5+p.DestroyedResources {
			return uuid.Nil, errors.New("invalid player statistics")
		}
	}

	var id uuid.UUID

	err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		err := tx.NewInsert().
			Table("matches").
			Model(&map[string]any{"ended_at": endedAt}).
			Returning("id").
			Scan(ctx, &id)
		if err != nil {
			return fmt.Errorf("insert match: %w", err)
		}

		for _, p := range players {
			if _, err := insertPlayerQuery(tx, id, p).Exec(ctx); err != nil {
				return fmt.Errorf("insert player: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return uuid.Nil, err
	}

	return id, nil
}

func insertPlayerQuery(db bun.IDB, id uuid.UUID, p PlayerInput) *bun.InsertQuery {
	user := db.NewSelect().Table("users").Column("id").Where("id = ?", p.UserID).For("KEY SHARE")
	values := map[string]any{
		"match_id":            id,
		"user_id":             bun.SafeQuery("(?)", user),
		"was_registered":      p.UserID != nil,
		"kills":               p.Kills,
		"destroyed_resources": p.DestroyedResources,
		"deaths":              p.Deaths,
		"total_xp":            p.Kills*5 + p.DestroyedResources,
		"max_xp":              p.MaxXP,
	}
	return db.NewInsert().Table("match_players").Model(&values)
}

func players(ctx context.Context, db bun.IDB, id uuid.UUID) ([]Player, error) {
	players := make([]Player, 0)
	err := playerQuery(db).Where("p.match_id = ?", id).OrderExpr("p.id").Scan(ctx, &players)
	return players, err
}

func playerQuery(db bun.IDB) *bun.SelectQuery {
	return db.NewSelect().
		TableExpr("match_players AS p").
		Column("p.user_id", "u.username", "p.kills", "p.destroyed_resources", "p.deaths", "p.total_xp", "p.max_xp").
		ColumnExpr("CASE WHEN p.user_id IS NOT NULL THEN 'registered' WHEN p.was_registered THEN 'deleted' ELSE 'guest' END AS user_status").
		Join("LEFT JOIN users AS u ON u.id = p.user_id")
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Match, error) {
	var match Match
	// Match metadata and player identities must reflect the same database snapshot.
	err := r.db.RunInTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, tx bun.Tx) error {
		err := tx.NewSelect().
			Table("matches").
			ColumnExpr("id AS match_id, ended_at").
			Where("id = ?", id).
			Scan(ctx, &match)
		if err != nil {
			return err
		}
		match.Players, err = players(ctx, tx, id)
		return err
	})
	return match, err
}

func (r *Repository) History(ctx context.Context, id uuid.UUID, limit, offset int) (History, error) {
	var history History
	// Keep user existence, match membership, and player identities consistent.
	err := r.db.RunInTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, tx bun.Tx) error {
		var err error
		history, err = historyForUser(ctx, tx, id, limit, offset)
		return err
	})
	return history, err
}

func historyForUser(ctx context.Context, db bun.IDB, id uuid.UUID, limit, offset int) (History, error) {
	history := History{Matches: make([]Match, 0), Limit: limit, Offset: offset}
	exists, err := db.NewSelect().Table("users").Where("id = ?", id).Exists(ctx)
	if err != nil {
		return history, err
	}
	if !exists {
		return history, sql.ErrNoRows
	}
	err = db.NewSelect().
		TableExpr("matches AS m").
		ColumnExpr("m.id AS match_id, m.ended_at").
		Join("JOIN match_players AS p ON p.match_id = m.id").
		Where("p.user_id = ?", id).
		OrderExpr("m.ended_at DESC, m.id DESC").
		Limit(int64(limit)).
		Offset(int64(offset)).
		Scan(ctx, &history.Matches)
	if err != nil {
		return history, err
	}
	if len(history.Matches) == 0 {
		return history, nil
	}
	ids := make([]uuid.UUID, len(history.Matches))
	index := make(map[uuid.UUID]int, len(ids))
	for i := range history.Matches {
		ids[i] = history.Matches[i].MatchID
		index[ids[i]] = i
		history.Matches[i].Players = make([]Player, 0)
	}
	var players []struct {
		Player  `bun:",embed"`
		MatchID uuid.UUID `bun:"match_id"`
	}
	err = playerQuery(db).
		Column("p.match_id").
		Where("p.match_id IN (?)", bun.List(ids)).
		OrderExpr("p.id").
		Scan(ctx, &players)
	if err != nil {
		return history, err
	}
	for _, player := range players {
		i := index[player.MatchID]
		history.Matches[i].Players = append(history.Matches[i].Players, player.Player)
	}
	return history, nil
}

func RegisterRoutes(group *echo.Group, repo *Repository, sessions *scs.SessionManager, authService *auth.Service) {
	group = group.Group("", auth.APIKeyMiddleware(sessions, authService, auth.AuthenticatedUser))
	h := handler{repo: repo}
	group.GET("/matches/:id", h.getMatch)
	group.GET("/users/:id/matches", h.getHistory)
	group.GET("/users/:id/stats", h.getStats)
	group.GET("/leaderboard", h.getLeaderboard)
}

type handler struct{ repo *Repository }

// getMatch godoc
// @Summary      Get match statistics
// @Description  Returns all players in a completed match. Registered players have their current username; guest and deleted players have null user_id and username. total_xp is kills * 5 + destroyed_resources; max_xp cannot exceed total_xp.
// @Description  Accepts a login session cookie or X-API-Key, including unverified accounts. A supplied key takes precedence and invalid keys do not fall back to the session.
// @Description  API keys have rolling limits of 60 attempts per IP and 60 authenticated attempts per key per minute; limits are in memory.
// @Tags         Matches
// @Produce      json
// @Security     SessionCookie
// @Security     APIKeyAuth
// @Param        id path string true "Match UUID" format(uuid)
// @Success      200 {object} matches.Match
// @Failure      400 {object} map[string]string "Invalid match ID"
// @Failure      401 {object} map[string]string "Invalid or missing credentials"
// @Failure      404 {object} map[string]string "Match not found"
// @Failure      429 {object} map[string]string "API key rate limit exceeded"
// @Failure      500 {object} map[string]string "Internal server error"
// @Router       /api/matches/{id} [get].
func (h handler) getMatch(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid match id")
	}
	match, err := h.repo.Get(c.Request().Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "match not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, match)
}

// getHistory godoc
// @Summary      Get a registered user's match history
// @Description  Returns matches with all players, newest ended_at first, with match UUID descending as a tie-breaker. An existing user with no matches returns an empty array.
// @Description  Registered players have their current username; guest and deleted players have null user_id and username. total_xp is kills * 5 + destroyed_resources; max_xp cannot exceed total_xp.
// @Description  Accepts a login session cookie or X-API-Key, including unverified accounts. A supplied key takes precedence and invalid keys do not fall back to the session.
// @Description  API keys have rolling limits of 60 attempts per IP and 60 authenticated attempts per key per minute; limits are in memory.
// @Tags         Matches
// @Produce      json
// @Security     SessionCookie
// @Security     APIKeyAuth
// @Param        id path string true "Registered user UUID" format(uuid)
// @Param        limit query int false "Maximum matches to return (1–100)" minimum(1) maximum(100) default(20)
// @Param        offset query int false "Number of matches to skip" minimum(0) default(0)
// @Success      200 {object} matches.History
// @Failure      400 {object} map[string]string "Invalid user ID or pagination"
// @Failure      401 {object} map[string]string "Invalid or missing credentials"
// @Failure      404 {object} map[string]string "User not found"
// @Failure      429 {object} map[string]string "API key rate limit exceeded"
// @Failure      500 {object} map[string]string "Internal server error"
// @Router       /api/users/{id}/matches [get].
func (h handler) getHistory(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid user id")
	}
	limit, offset, err := pagination(c, 20)
	if err != nil {
		return err
	}
	history, err := h.repo.History(c.Request().Context(), id, limit, offset)
	if errors.Is(err, sql.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "user not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, history)
}
