package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixedNow() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local) }

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, ui, fixedNow)
}

func call(t *testing.T, h http.Handler, method, path, body string, want int) map[string]any {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	out := map[string]any{}
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestFullFlow(t *testing.T) {
	h := newTestServer(t)
	call(t, h, "GET", "/", "", 200)
	call(t, h, "POST", "/api/block", `{"code":"OUT-1","kind":"block","name":"buti outline","width":"150","height":"150","location":"Rack 1"}`, 200)
	call(t, h, "POST", "/api/block", `{"code":"FIL-1","kind":"block","width":"150","height":"150","location":"rack 1"}`, 200)
	call(t, h, "POST", "/api/block", `{"code":"BAD","kind":"block","width":"150,5","height":"150","location":"rack 1"}`, 400)
	call(t, h, "POST", "/api/design", `{"id":"BUTI-01","name":"Buti","repeatW":"150","repeatH":"150","layout":"half-drop",
		"passes":[{"block":"OUT-1","role":"outline"},{"block":"FIL-1","role":"fill"}],
		"colourways":[{"name":"Indigo","colours":["black","indigo"]}]}`, 200)
	// A new design typed "buti 01" must not overwrite BUTI-01; Edit may change it.
	other := `"id":"buti 01","repeatW":"200","repeatH":"200","layout":"straight","passes":[{"block":"OUT-1"}],"colourways":[{"name":"Indigo","colours":["black"]}]}`
	call(t, h, "POST", "/api/design", `{`+other, 400)
	call(t, h, "POST", "/api/design", `{"edit":true,"id":"BUTI-01","repeatW":"150","repeatH":"150","layout":"half-drop",
		"passes":[{"block":"OUT-1","role":"outline"},{"block":"FIL-1","role":"fill"}],
		"colourways":[{"name":"Indigo","colours":["black","indigo"]}]}`, 200)
	call(t, h, "POST", "/api/move", `{"block":"FIL-1","kind":"missing"}`, 200)

	plan := call(t, h, "POST", "/api/plan", `{"width":"112","widthUnit":"cm","length":"10","design":"buti-01","align":"selvedge"}`, 200)
	p := plan["plan"].(map[string]any)
	if p["totalStrikes"].(float64) != 540 || p["fullStrikes"].(float64) != 462 {
		t.Fatalf("plan %v", p)
	}
	rd := plan["readiness"].(map[string]any)
	if rd["ready"].(bool) {
		t.Fatal("design reads ready with a missing block")
	}

	call(t, h, "POST", "/api/run", `{"design":"BUTI-01","colourway":"indigo","metres":"1,5"}`, 400)
	call(t, h, "POST", "/api/run", `{"design":"BUTI-01","colourway":"indigo","metres":"40.5","printedOn":"2026-12-20"}`, 200)
	tot := call(t, h, "GET", "/api/totals", "", 200)
	if tot["all"] != "40.50" {
		t.Fatalf("totals %v", tot)
	}
	st := call(t, h, "GET", "/api/state", "", 200)
	if len(st["locations"].([]any)) != 1 {
		t.Fatalf("Rack 1 and rack 1 became two places: %v", st["locations"])
	}
	call(t, h, "PUT", "/api/settings", `{"outDays":3,"tolerance":"0.5"}`, 200)
	call(t, h, "PUT", "/api/settings", `{"outDays":3,"tolerance":"50"}`, 400)
	call(t, h, "POST", "/api/move", `{"seq":9,"block":"FIL-1","kind":"seen","location":"Rack 1"}`, 400)
	call(t, h, "POST", "/api/move", `{"block":"FIL-1","kind":"seen","location":"Rack 1","extra":1}`, 400)
	call(t, h, "GET", "/api/production.csv", "", 200)
	call(t, h, "GET", "/api/blocks.csv", "", 200)
	call(t, h, "GET", "/api/movements.csv", "", 200)
}

func TestPlanWithoutDesign(t *testing.T) {
	h := newTestServer(t)
	plan := call(t, h, "POST", "/api/plan", `{"width":"44","widthUnit":"in","length":"1","repeatW":"150","repeatH":"150","layout":"straight","align":"centre"}`, 200)
	p := plan["plan"].(map[string]any)
	// 44 in = 1117.6 mm: 7 full (1050), 67.6 left, centred 33.8 + 33.8.
	cols := p["columns"].([]any)
	if p["fullAcross"].(float64) != 7 || cols[0].(map[string]any)["visible"].(float64) != 3380 {
		t.Fatalf("plan %v", p)
	}
	call(t, h, "POST", "/api/plan", `{"width":"44.33","widthUnit":"in","length":"1","repeatW":"150","repeatH":"150","layout":"straight","align":"centre"}`, 400)
	call(t, h, "POST", "/api/plan", `{"width":"112","widthUnit":"yards","length":"1","repeatW":"150","repeatH":"150","layout":"straight","align":"centre"}`, 400)
}
