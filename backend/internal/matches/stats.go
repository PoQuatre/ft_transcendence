package matches

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/uptrace/bun"
)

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

// statsQuery ranks every registered user by total XP, then kills. Users who
// never played have zero stats and share the last rank.
func statsQuery(db bun.IDB) *bun.SelectQuery {
	opponents := db.NewSelect().TableExpr("match_players AS o").
		ColumnExpr("1").
		Where("o.match_id = p.match_id").
		Where("(o.total_xp > p.total_xp OR (o.total_xp = p.total_xp AND o.kills > p.kills))")
	played := db.NewSelect().TableExpr("match_players AS p").
		ColumnExpr("p.user_id, p.kills, p.destroyed_resources, p.deaths, p.total_xp").
		ColumnExpr("p.total_xp > 0 AND NOT EXISTS (?) AS won", opponents).
		Where("p.user_id IS NOT NULL")
	totals := db.NewSelect().TableExpr("users AS u").
		ColumnExpr("u.id AS user_id, u.username").
		ColumnExpr("COUNT(p.user_id) AS matches").
		ColumnExpr("COUNT(*) FILTER (WHERE p.won) AS wins").
		ColumnExpr("COALESCE(SUM(p.kills), 0) AS kills").
		ColumnExpr("COALESCE(SUM(p.destroyed_resources), 0) AS destroyed_resources").
		ColumnExpr("COALESCE(SUM(p.deaths), 0) AS deaths").
		ColumnExpr("COALESCE(SUM(p.total_xp), 0) AS total_xp").
		ColumnExpr("COALESCE(MAX(p.total_xp), 0) AS best_xp").
		Join("LEFT JOIN played AS p ON p.user_id = u.id").
		GroupExpr("u.id, u.username")
	ranked := db.NewSelect().With("played", played).With("totals", totals).
		TableExpr("totals").
		ColumnExpr("RANK() OVER (ORDER BY total_xp DESC, kills DESC) AS rank, *")
	return db.NewSelect().TableExpr("(?) AS ranked", ranked)
}

func (r *Repository) Leaderboard(ctx context.Context, limit, offset int) (Leaderboard, error) {
	board := Leaderboard{Players: make([]Stats, 0), Limit: limit, Offset: offset}
	err := r.db.RunInTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, tx bun.Tx) error {
		if err := tx.NewSelect().Table("match_players").ColumnExpr("COUNT(DISTINCT user_id)").
			Where("user_id IS NOT NULL").Scan(ctx, &board.Total); err != nil {
			return err
		}
		return statsQuery(tx).Where("matches > 0").Order("rank", "username").
			Limit(int64(limit)).Offset(int64(offset)).Scan(ctx, &board.Players)
	})
	return board, err
}

func (r *Repository) UserStats(ctx context.Context, idOrUsername string) (Stats, error) {
	var stats Stats
	filter, arg := "lower(username) = lower(?)", any(idOrUsername)
	if id, err := uuid.Parse(idOrUsername); err == nil {
		filter, arg = "user_id = ?", id
	}
	err := statsQuery(r.db).Where(filter, arg).Scan(ctx, &stats)
	return stats, err
}

func pagination(c *echo.Context, defaultLimit int) (limit, offset int, err error) {
	limit, offset = defaultLimit, 0
	if value := c.QueryParam("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 100 {
			return 0, 0, echo.NewHTTPError(http.StatusBadRequest, "limit must be between 1 and 100")
		}
	}
	if value := c.QueryParam("offset"); value != "" {
		offset, err = strconv.Atoi(value)
		if err != nil || offset < 0 {
			return 0, 0, echo.NewHTTPError(http.StatusBadRequest, "offset must be nonnegative")
		}
	}
	return limit, offset, nil
}

// getLeaderboard godoc
// @Summary      Get the leaderboard
// @Description  Ranks players who finished at least one match by total XP, then kills; equal players share a rank. total is the number of ranked players.
// @Description  A match is won when nobody has more XP, or the same XP and more kills; ties are shared and a match without any XP is never won.
// @Description  Accepts a login session cookie or X-API-Key, including unverified accounts. A supplied key takes precedence and invalid keys do not fall back to the session.
// @Description  API keys have rolling limits of 60 attempts per IP and 60 authenticated attempts per key per minute; limits are in memory.
// @Tags         Matches
// @Produce      json
// @Security     SessionCookie
// @Security     APIKeyAuth
// @Param        limit query int false "Maximum players to return (1–100)" minimum(1) maximum(100) default(25)
// @Param        offset query int false "Number of players to skip" minimum(0) default(0)
// @Success      200 {object} matches.Leaderboard
// @Failure      400 {object} map[string]string "Invalid pagination"
// @Failure      401 {object} map[string]string "Invalid or missing credentials"
// @Failure      429 {object} map[string]string "API key rate limit exceeded"
// @Failure      500 {object} map[string]string "Internal server error"
// @Router       /api/leaderboard [get].
func (h handler) getLeaderboard(c *echo.Context) error {
	limit, offset, err := pagination(c, 25)
	if err != nil {
		return err
	}
	board, err := h.repo.Leaderboard(c.Request().Context(), limit, offset)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, board)
}

// getStats godoc
// @Summary      Get a user's game statistics
// @Description  Sums all completed matches of a registered user, found by UUID or by username (case insensitive), with their leaderboard rank. A user who never played has zero stats.
// @Description  Accepts a login session cookie or X-API-Key, including unverified accounts. A supplied key takes precedence and invalid keys do not fall back to the session.
// @Description  API keys have rolling limits of 60 attempts per IP and 60 authenticated attempts per key per minute; limits are in memory.
// @Tags         Matches
// @Produce      json
// @Security     SessionCookie
// @Security     APIKeyAuth
// @Param        id path string true "Registered user UUID, or username"
// @Success      200 {object} matches.Stats
// @Failure      401 {object} map[string]string "Invalid or missing credentials"
// @Failure      404 {object} map[string]string "User not found"
// @Failure      429 {object} map[string]string "API key rate limit exceeded"
// @Failure      500 {object} map[string]string "Internal server error"
// @Router       /api/users/{id}/stats [get].
func (h handler) getStats(c *echo.Context) error {
	user := strings.TrimSpace(c.Param("id"))
	stats, err := h.repo.UserStats(c.Request().Context(), user)
	if errors.Is(err, sql.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "user not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, stats)
}
