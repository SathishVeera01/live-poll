package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		mongo, redis, indexes bool
		code                  int
		status                string
	}{
		{true, true, true, 200, "ok"}, {true, false, true, 200, "degraded"}, {false, true, true, 503, "unavailable"},
		{false, false, false, 503, "unavailable"}, {true, true, false, 503, "unavailable"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router(func(context.Context) health { return health{Mongo: tc.mongo, Redis: tc.redis, Indexes: tc.indexes} }).ServeHTTP(rec, httptest.NewRequest("GET", "/api/health", nil))
			var got health
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			want := health{"poll-api", tc.status, tc.mongo, tc.redis, tc.indexes}
			if got != want || rec.Code != tc.code || rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%d %v", rec.Code, got)
			}
		})
	}
}
func TestUnknownRoute(t *testing.T) {
	rec := httptest.NewRecorder()
	router(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/api/unknown", nil))
	if rec.Code != 404 || !json.Valid(rec.Body.Bytes()) {
		t.Fatal(rec.Body.String())
	}
}
