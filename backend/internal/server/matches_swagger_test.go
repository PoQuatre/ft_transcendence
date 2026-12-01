package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMatchSwaggerDocumentation(t *testing.T) {
	handler, err := New()
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/docs/openapi.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("openapi response: %d %s", rec.Code, rec.Body)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			Security   []map[string][]string `json:"security"`
			Parameters []struct {
				Name    string   `json:"name"`
				In      string   `json:"in"`
				Default *int     `json:"default"`
				Minimum *float64 `json:"minimum"`
				Maximum *float64 `json:"maximum"`
			} `json:"parameters"`
			Responses map[string]struct {
				Schema struct {
					Ref string `json:"$ref"`
				} `json:"schema"`
			} `json:"responses"`
		} `json:"paths"`
		Definitions map[string]struct {
			Properties map[string]struct {
				Nullable bool `json:"x-nullable"`
			} `json:"properties"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	for path, response := range map[string]string{
		"/api/matches/{id}":       "#/definitions/matches.Match",
		"/api/users/{id}/matches": "#/definitions/matches.History",
	} {
		op, ok := spec.Paths[path]["get"]
		if !ok {
			t.Errorf("missing GET %s", path)
			continue
		}
		if len(op.Security) != 2 || op.Security[0]["SessionCookie"] == nil || op.Security[1]["APIKeyAuth"] == nil {
			t.Errorf("%s security = %+v", path, op.Security)
		}
		if op.Responses["200"].Schema.Ref != response {
			t.Errorf("%s response schema = %q", path, op.Responses["200"].Schema.Ref)
		}
		for _, code := range []string{"400", "401", "404", "429", "500"} {
			if _, ok := op.Responses[code]; !ok {
				t.Errorf("%s missing response %s", path, code)
			}
		}
		if len(op.Parameters) == 0 || op.Parameters[0].Name != "id" || op.Parameters[0].In != "path" {
			t.Errorf("%s parameters = %+v", path, op.Parameters)
		}
	}
	params := spec.Paths["/api/users/{id}/matches"]["get"].Parameters
	if len(params) != 3 || params[1].Name != "limit" || params[1].Default == nil || *params[1].Default != 20 ||
		params[1].Minimum == nil || *params[1].Minimum != 1 || params[1].Maximum == nil || *params[1].Maximum != 100 ||
		params[2].Name != "offset" || params[2].Default == nil || *params[2].Default != 0 || params[2].Minimum == nil || *params[2].Minimum != 0 {
		t.Errorf("history pagination parameters = %+v", params)
	}
	for _, field := range []string{"user_id", "username"} {
		if !spec.Definitions["matches.Player"].Properties[field].Nullable {
			t.Errorf("matches.Player.%s must be nullable", field)
		}
	}
	for path, response := range map[string]string{
		"/api/leaderboard":      "#/definitions/matches.Leaderboard",
		"/api/users/{id}/stats": "#/definitions/matches.Stats",
	} {
		op, ok := spec.Paths[path]["get"]
		if !ok {
			t.Errorf("missing GET %s", path)
			continue
		}
		if len(op.Security) != 2 || op.Responses["200"].Schema.Ref != response {
			t.Errorf("%s security = %+v, response = %q", path, op.Security, op.Responses["200"].Schema.Ref)
		}
	}
}
