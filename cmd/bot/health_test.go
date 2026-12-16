package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthMux(t *testing.T) {
	mux := newHealthMux()

	for _, path := range []string{"/", "/health"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: code=%d, want 200", path, rec.Code)
		}
		if rec.Body.String() != "Bot is alive!" {
			t.Fatalf("%s: body=%q", path, rec.Body.String())
		}
	}
}
