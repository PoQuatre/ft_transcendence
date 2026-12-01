package matches

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

type Repository struct{ db *bun.DB }

func NewRepository(db *bun.DB) *Repository { return &Repository{db: db} }

func (r *Repository) save(ctx context.Context, endedAt time.Time, players []PlayerInput) (uuid.UUID, error) {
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
