package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/library/internal/fees"
	"example.com/library/internal/loan"
	"example.com/library/internal/memstore"
)

func TestRequests(t *testing.T) {
	calculator, err := fees.NewRegistry().Build("daily", fees.Config{CentsPerDay: 25})
	if err != nil {
		t.Fatal(err)
	}
	desk := loan.NewDesk(memstore.New(), time.Now)
	handler := New(desk, fees.NewCashier(calculator))

	for _, tt := range []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"POST", "/loans", `{"book":"dune","member":"ana"}`, 201, `"id":1`},
		{"POST", "/loans", `{"book":"dune","member":"ana"}`, 409, "on loan"},
		{"POST", "/loans", `{"book":"dune"}`, 400, "required"},
		{"POST", "/loans", `[]`, 400, "not a JSON object"},
		{"POST", "/renewals", `{"loan":1}`, 200, `"id":1`},
		{"POST", "/renewals", `{"loan":9}`, 404, "not found"},
		{"POST", "/renewals", `{}`, 400, "required"},
		{"GET", "/loans", "", 200, `"days_late":0`},
		{"POST", "/returns", `{"loan":1}`, 200, `"fee":0`},
		{"POST", "/returns", `{"loan":1}`, 409, "already returned"},
		{"POST", "/returns", `{}`, 400, "required"},
		{"GET", "/members/ana/balance", "", 200, `"cents":0`},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body)))
		if w.Code != tt.code || !strings.Contains(w.Body.String(), tt.want) {
			t.Errorf("%s %s %s: %d %s, want %d %s", tt.method, tt.path, tt.body,
				w.Code, w.Body, tt.code, tt.want)
		}
	}
}
