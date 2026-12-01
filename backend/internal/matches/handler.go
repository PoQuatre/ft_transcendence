package matches

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"github.com/PoQuatre/ft_transcendence/backend/internal/auth"
)

func RegisterRoutes(group *echo.Group, service *Service, sessions *scs.SessionManager, authService *auth.Service) {
	group = group.Group("", auth.APIKeyMiddleware(sessions, authService, auth.AuthenticatedUser))
	h := handler{service: service}
	group.GET("/matches/:id", h.getMatch)
	group.GET("/users/:id/matches", h.getHistory)
	group.GET("/users/:id/stats", h.getStats)
	group.GET("/leaderboard", h.getLeaderboard)
}

type handler struct{ service *Service }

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
	match, err := h.service.Get(c.Request().Context(), id)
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
	history, err := h.service.History(c.Request().Context(), id, limit, offset)
	if errors.Is(err, sql.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "user not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, history)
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
	board, err := h.service.Leaderboard(c.Request().Context(), limit, offset)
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
	stats, err := h.service.UserStats(c.Request().Context(), user)
	if errors.Is(err, sql.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "user not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, stats)
}
