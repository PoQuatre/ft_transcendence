package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/PoQuatre/ft_transcendence/backend/internal/matches"
)

func TestLeaderboardAndStatsWithPostgres(t *testing.T) {
	db := integrationDB(t, "stats")
	handler, err := New(WithDatabase(db))
	if err != nil {
		t.Fatal(err)
	}
	request := func(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	signup := func(name string) uuid.UUID {
		t.Helper()
		body := `{"username":"` + name + `","email":"` + name + `@example.com","password":"SuperPassword123!"}`
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/signup", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("signup %s: %d %s", name, rec.Code, rec.Body)
		}
		var id uuid.UUID
		if err := db.NewSelect().Table("users").Column("id").Where("username = ?", name).Scan(t.Context(), &id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	alice, bob, carol := signup("alice"), signup("bob"), signup("carol")
	signup("dave")

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"email":"alice@example.com","password":"SuperPassword123!"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	cookie := rec.Result().Cookies()[0]

	if rec = request("/api/leaderboard", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous leaderboard: %d", rec.Code)
	}

	repo := matches.NewService(matches.NewRepository(db))
	now := time.Now().UTC()
	for _, players := range [][]matches.PlayerInput{
		// alice 13 XP beats bob 13 XP on kills; the guest scores 1.
		{{UserID: &alice, Kills: 2, DestroyedResources: 3}, {UserID: &bob, Kills: 1, DestroyedResources: 8}, {DestroyedResources: 1}},
		// Same XP and kills: both win.
		{{UserID: &bob, Kills: 3}, {UserID: &alice, Kills: 3}},
		// Nobody scored: nobody wins.
		{{UserID: &carol, Deaths: 2}},
	} {
		if _, err := repo.Save(t.Context(), now, players); err != nil {
			t.Fatal(err)
		}
	}

	rec = request("/api/leaderboard?limit=2", cookie)
	var board matches.Leaderboard
	if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("leaderboard: %d %s (%v)", rec.Code, rec.Body, err)
	}
	want := []matches.Stats{
		{UserID: alice, Username: "alice", Rank: 1, Matches: 2, Wins: 2, Kills: 5, DestroyedResources: 3, TotalXP: 28, BestXP: 15},
		{UserID: bob, Username: "bob", Rank: 2, Matches: 2, Wins: 1, Kills: 4, DestroyedResources: 8, TotalXP: 28, BestXP: 15},
	}
	if board.Total != 3 || board.Limit != 2 || len(board.Players) != 2 || board.Players[0] != want[0] || board.Players[1] != want[1] {
		t.Fatalf("leaderboard = %+v", board)
	}
	rec = request("/api/leaderboard?offset=2", cookie)
	if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil || len(board.Players) != 1 ||
		board.Players[0].Username != "carol" || board.Players[0].Rank != 3 || board.Players[0].Wins != 0 || board.Players[0].Deaths != 2 {
		t.Fatalf("leaderboard page 2 = %+v (%v)", board, err)
	}
	for _, path := range []string{"/api/leaderboard?limit=0", "/api/leaderboard?limit=101", "/api/leaderboard?offset=-1"} {
		if rec = request(path, cookie); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}

	var stats matches.Stats
	for _, user := range []string{bob.String(), "BOB"} {
		rec = request("/api/users/"+user+"/stats", cookie)
		if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil || rec.Code != http.StatusOK || stats != want[1] {
			t.Fatalf("stats %s: %d %+v (%v)", user, rec.Code, stats, err)
		}
	}
	// A user who never played gets zero stats and the last rank.
	rec = request("/api/users/dave/stats", cookie)
	if err := json.Unmarshal(rec.Body.Bytes(), &stats); err != nil || rec.Code != http.StatusOK ||
		stats.Matches != 0 || stats.TotalXP != 0 || stats.Rank != 3 {
		t.Fatalf("stats without matches: %d %+v (%v)", rec.Code, stats, err)
	}
	for _, user := range []string{"nobody", uuid.NewString()} {
		if rec = request("/api/users/"+user+"/stats", cookie); rec.Code != http.StatusNotFound {
			t.Errorf("unknown user %s: %d", user, rec.Code)
		}
	}
}
