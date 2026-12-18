package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/egiwibowo13/weir/internal/platform/config"
	"github.com/egiwibowo13/weir/internal/platform/crypto"
	"github.com/egiwibowo13/weir/internal/platform/db/dbtest"
)

type fakeTraffic struct {
	routes  map[string]int64
	latency map[uuid.UUID]int32
	err     error
}

func (f fakeTraffic) RouteRequests(context.Context) (map[string]int64, error) {
	return f.routes, f.err
}

func (f fakeTraffic) ModelLatencyP95(context.Context) (map[uuid.UUID]int32, error) {
	return f.latency, f.err
}

func TestTrafficFigures(t *testing.T) {
	ctx := context.Background()
	database := dbtest.Start(t)
	if _, err := database.MigrateUp(ctx); err != nil {
		t.Fatal(err)
	}
	cipher, err := crypto.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	module := New(Deps{DB: database, Crypto: cipher, Audit: &fakeTrail{}})
	router := chi.NewRouter()
	module.Routes(router)
	posture := config.Posture{Location: "Cloud", ZeroRetention: "enabled", TrainingUse: "no"}
	err = module.Service().SyncFile(ctx, FileCatalog{
		Providers: map[string]config.Provider{"filed": {Kind: "openai_compatible", BaseURL: "https://host.test/v1", APIKey: "sk-sample", Posture: posture}},
		Models:    map[string]config.Model{"filed_model": {Provider: "filed", Model: "m", DisplayName: "Filed", MaxClass: "internal"}},
		Routes:    map[string]config.Route{"filed_route": {Primary: "filed_model", TimeoutMS: ptr(1000), MaxRetries: ptr(0)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	first := func(path string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var body struct {
			Data []map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Data) != 1 {
			t.Fatalf("%s: %v %s", path, err, rec.Body)
		}
		return body.Data[0]
	}
	modelID := uuid.MustParse(first("/models")["id"].(string))

	tests := []struct {
		name     string
		traffic  Traffic
		requests float64
		latency  any
	}{
		{"not connected", nil, 0, nil},
		{"figures", fakeTraffic{routes: map[string]int64{"filed_route": 1234}, latency: map[uuid.UUID]int32{modelID: 420}}, 1234, float64(420)},
		{"no traffic", fakeTraffic{}, 0, nil},
		{"read failure", fakeTraffic{err: errors.New("down")}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			module.svc.traffic = tt.traffic
			if got := first("/routes")["requests_24h"]; got != tt.requests {
				t.Errorf("requests_24h = %v, want %v", got, tt.requests)
			}
			if got := first("/models")["latency_p95_ms"]; got != tt.latency {
				t.Errorf("latency_p95_ms = %v, want %v", got, tt.latency)
			}
		})
	}
}
