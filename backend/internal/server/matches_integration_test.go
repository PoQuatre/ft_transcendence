package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"

	"github.com/PoQuatre/ft_transcendence/backend/internal/auth"
	"github.com/PoQuatre/ft_transcendence/backend/internal/matches"
)

type matchQueryCounter struct{ count atomic.Int64 }

func (h *matchQueryCounter) BeforeQuery(ctx context.Context, event *bun.QueryEvent) context.Context {
	if strings.HasPrefix(strings.TrimSpace(event.Query), "SELECT") {
		h.count.Add(1)
	}
	return ctx
}

func (*matchQueryCounter) AfterQuery(context.Context, *bun.QueryEvent) {}

func TestMatchStatsWithPostgres(t *testing.T) {
	counter := new(matchQueryCounter)
	db := integrationDB(t, "match").WithQueryHook(counter)
	handler, serverErr := New(WithDatabase(db))
	if serverErr != nil {
		t.Fatal(serverErr)
	}
	request := func(method, path, body, key string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-API-Key", key)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	rec := request("POST", "/api/auth/signup", `{"username":"alice","email":"alice@example.com","password":"SuperPassword123!"}`, "", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup: %d %s", rec.Code, rec.Body)
	}
	rec = request("POST", "/api/auth/login", `{"email":"alice@example.com","password":"SuperPassword123!"}`, "", nil)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	cookie := rec.Result().Cookies()[0]
	rec = request("POST", "/api/auth/login", `{"email":"alice@example.com","password":"SuperPassword123!"}`, "", nil)
	if rec.Code != http.StatusOK || len(rec.Result().Cookies()) == 0 {
		t.Fatalf("second login: %d %s", rec.Code, rec.Body)
	}
	staleCookie := rec.Result().Cookies()[0]
	// Key creation requires verification; reads must still work after it is removed.
	if _, err := db.ExecContext(t.Context(), "UPDATE users SET verified = true"); err != nil {
		t.Fatal(err)
	}
	rec = request("POST", "/api/auth/api-key", "{}", "", cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create key: %d %s", rec.Code, rec.Body)
	}
	var key struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &key); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "UPDATE users SET verified = false"); err != nil {
		t.Fatal(err)
	}
	var user uuid.UUID
	if err := db.NewRaw("SELECT id FROM users WHERE username = ?", "alice").Scan(t.Context(), &user); err != nil {
		t.Fatal(err)
	}
	repo := matches.NewService(matches.NewRepository(db))
	exports := auth.NewRepository(db)
	emptyExport, repoErr := exports.GetMatchesFromUserID(t.Context(), user)
	if repoErr != nil || emptyExport == nil || len(emptyExport) != 0 {
		t.Fatalf("empty match export: %+v, %v", emptyExport, repoErr)
	}
	now := time.Now().UTC()
	historyPath := "/api/users/" + user.String() + "/matches"
	rec = request("GET", historyPath, "", "", cookie)
	var empty matches.History
	if err := json.Unmarshal(rec.Body.Bytes(), &empty); err != nil || rec.Code != http.StatusOK || empty.Matches == nil || len(empty.Matches) != 0 {
		t.Fatalf("empty history: %d %s (%v)", rec.Code, rec.Body, err)
	}
	players := []matches.PlayerInput{{UserID: &user, Kills: 2, DestroyedResources: 3, Deaths: 1, MaxXP: 12}, {Deaths: 2}}
	id, saveErr := repo.Save(t.Context(), now, players)
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	if id.Version() != 7 {
		t.Fatalf("match ID version = %d, want 7", id.Version())
	}
	missing := uuid.New()
	deletedMatch, saveErr := repo.Save(t.Context(), now, []matches.PlayerInput{{}, {UserID: &missing}})
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	deleted, getErr := repo.Get(t.Context(), deletedMatch)
	if getErr != nil || len(deleted.Players) != 2 || deleted.Players[1].UserStatus != "deleted" {
		t.Fatalf("deleted participant: %+v, %v", deleted, getErr)
	}
	newer, saveErr := repo.Save(t.Context(), now.Add(time.Hour), players)
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	export, repoErr := exports.GetMatchesFromUserID(t.Context(), user)
	if repoErr != nil || len(export) != 2 || export[0].MatchID != newer || export[1].MatchID != id ||
		export[0].Kills != 2 || export[0].DestroyedResources != 3 || export[0].Deaths != 1 ||
		export[0].TotalXP != 13 || export[0].MaxXP != 12 {
		t.Fatalf("match export: %+v, %v", export, repoErr)
	}
	otherExport, repoErr := exports.GetMatchesFromUserID(t.Context(), uuid.New())
	if repoErr != nil || len(otherExport) != 0 {
		t.Fatalf("other user's export: %+v, %v", otherExport, repoErr)
	}
	counter.count.Store(0)
	gotHistory, repoErr := repo.History(t.Context(), user, 20, 0)
	if repoErr != nil || len(gotHistory.Matches) != 2 || len(gotHistory.Matches[0].Players) != 2 {
		t.Fatalf("history players: %+v, %v", gotHistory, repoErr)
	}
	if queries := counter.count.Load(); queries > 3 {
		t.Errorf("history used %d queries, want at most 3 regardless of match count", queries)
	}
	matchPath := "/api/matches/" + id.String()
	if _, err := db.ExecContext(t.Context(), "UPDATE users SET username = ? WHERE id = ?", "renamed", user); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{matchPath, historyPath} {
		for _, credentials := range []struct {
			key    string
			cookie *http.Cookie
		}{{key: key.Key}, {cookie: cookie}} {
			rec = request("GET", path, "", credentials.key, credentials.cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
			}
		}
		if rec = request("GET", path, "", "", nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous access: %d", rec.Code)
		}
	}
	rec = request("GET", historyPath+"?limit=1&offset=0", "", "", cookie)
	var history matches.History
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil || len(history.Matches) != 1 || history.Matches[0].MatchID != newer || history.Matches[0].Players[0].TotalXP != 13 {
		t.Fatalf("history: %s (%v)", rec.Body, err)
	}
	if history.Matches[0].Players[0].UserStatus != "registered" || history.Matches[0].Players[0].Username == nil || *history.Matches[0].Players[0].Username != "renamed" {
		t.Fatalf("current user identity: %s", rec.Body)
	}
	rec = request("GET", historyPath+"?limit=1&offset=1", "", "", cookie)
	if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil || len(history.Matches) != 1 || history.Matches[0].MatchID != id {
		t.Fatalf("history offset: %s (%v)", rec.Body, err)
	}
	for _, path := range []string{"/api/matches/" + uuid.NewString(), "/api/users/" + uuid.NewString() + "/matches"} {
		if rec = request("GET", path, "", "", cookie); rec.Code != http.StatusNotFound {
			t.Fatalf("missing %s: %d", path, rec.Code)
		}
	}
	if rec = request("GET", historyPath+"?limit=0", "", "", cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid pagination: %d", rec.Code)
	}
	if _, err := db.ExecContext(t.Context(), "DELETE FROM users WHERE id = ?", user); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{matchPath, historyPath, "/api/auth/me", "/api/friends/list"} {
		if rec = request("GET", path, "", "", staleCookie); rec.Code != http.StatusUnauthorized {
			t.Errorf("deleted account session GET %s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if rec = request("GET", matchPath, "", key.Key, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("deleted account key: %d %s", rec.Code, rec.Body)
	}
	match, repoErr := repo.Get(t.Context(), id)
	if repoErr != nil || len(match.Players) != 2 || match.Players[0].UserStatus != "deleted" || match.Players[0].UserID != nil || match.Players[0].Username != nil || match.Players[1].UserStatus != "guest" {
		t.Fatalf("anonymized match: %+v, %v", match, repoErr)
	}
}
