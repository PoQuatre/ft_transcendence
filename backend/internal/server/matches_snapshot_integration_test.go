package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/PoQuatre/ft_transcendence/backend/internal/matches"
)

type deleteBetweenMatchQueries struct {
	db      *bun.DB
	user    uuid.UUID
	trigger string
	fired   bool
	err     error
}

func (h *deleteBetweenMatchQueries) BeforeQuery(ctx context.Context, event *bun.QueryEvent) context.Context {
	if !h.fired && strings.Contains(event.Query, h.trigger) {
		h.fired = true
		_, h.err = h.db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", h.user)
	}
	return ctx
}

func (*deleteBetweenMatchQueries) AfterQuery(context.Context, *bun.QueryEvent) {}

func TestMatchReadsUseConsistentSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name, trigger string
		history       bool
	}{
		{"history after user lookup", "SELECT m.id AS match_id", true},
		{"history after match lookup", "FROM match_players AS p LEFT JOIN users", true},
		{"match after match lookup", "FROM match_players AS p LEFT JOIN users", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := integrationDB(t, "match_snapshot")
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			user := uuid.New()
			if _, err := db.ExecContext(ctx, `INSERT INTO users (id, username, email, password_hash)
				VALUES (?, 'alice', 'alice@example.com', 'hash')`, user); err != nil {
				t.Fatal(err)
			}
			repo := matches.NewRepository(db)
			id, saveErr := matches.NewService(repo).Save(ctx, time.Now(), []matches.PlayerInput{{UserID: &user}})
			if saveErr != nil {
				t.Fatal(saveErr)
			}
			hook := &deleteBetweenMatchQueries{db: db, user: user, trigger: tc.trigger}
			repo = matches.NewRepository(db.WithQueryHook(hook))
			var match matches.Match
			if tc.history {
				history, err := repo.History(ctx, user, 20, 0)
				if err != nil || len(history.Matches) != 1 {
					t.Fatalf("history after concurrent delete = %+v, %v", history, err)
				}
				match = history.Matches[0]
			} else {
				var err error
				match, err = repo.Get(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
			}
			if !hook.fired || hook.err != nil {
				t.Fatalf("concurrent deletion: fired=%v, err=%v", hook.fired, hook.err)
			}
			if len(match.Players) != 1 || match.Players[0].UserStatus != "registered" ||
				match.Players[0].UserID == nil || *match.Players[0].UserID != user ||
				match.Players[0].Username == nil || *match.Players[0].Username != "alice" {
				t.Fatalf("mixed snapshot: %+v", match)
			}
			after, err := repo.Get(ctx, id)
			if err != nil || len(after.Players) != 1 || after.Players[0].UserStatus != "deleted" {
				t.Fatalf("subsequent read = %+v, %v", after, err)
			}
		})
	}
}
