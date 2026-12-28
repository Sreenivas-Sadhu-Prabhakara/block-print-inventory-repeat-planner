package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/block-print-inventory-repeat-planner/internal/blockprint"
)

const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same origin.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router. now is injected so tests can fix "today".
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/totals", s.handleTotals)
	s.mux.HandleFunc("POST /api/plan", s.handlePlan)
	s.mux.HandleFunc("POST /api/block", s.handleBlock)
	s.mux.HandleFunc("POST /api/move", s.handleMove)
	s.mux.HandleFunc("POST /api/design", s.handleDesign)
	s.mux.HandleFunc("POST /api/run", s.handleRun)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	s.mux.HandleFunc("GET /api/blocks.csv", s.csv("blocks.csv", func(r *blockprint.Register, w io.Writer, now time.Time) error { return r.WriteBlocksCSV(w, now) }))
	s.mux.HandleFunc("GET /api/movements.csv", s.csv("movements.csv", func(r *blockprint.Register, w io.Writer, _ time.Time) error { return r.WriteMovesCSV(w) }))
	s.mux.HandleFunc("GET /api/production.csv", s.csv("production.csv", func(r *blockprint.Register, w io.Writer, _ time.Time) error { return r.WriteRunsCSV(w) }))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type moveView struct {
	blockprint.Move
	Voided bool `json:"voided"`
}

type stateResponse struct {
	Now       string                     `json:"now"`
	DataFile  string                     `json:"dataFile"`
	Settings  settingsView               `json:"settings"`
	Blocks    []blockprint.Status        `json:"blocks"`
	Locations []blockprint.LocationGroup `json:"locations"`
	Moves     []moveView                 `json:"moves"`
	Designs   []blockprint.Design        `json:"designs"`
	Runs      []blockprint.RunView       `json:"runs"`
}

type settingsView struct {
	OutDays   int    `json:"outDays"`
	Tolerance string `json:"tolerance"`
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	now := s.now()
	out := stateResponse{Now: now.Format("2006-01-02T15:04"), DataFile: s.store.Path()}
	s.store.Read(func(r *blockprint.Register) {
		out.Settings = settingsView{OutDays: r.Settings.OutDays, Tolerance: r.Settings.Tolerance.String()}
		out.Blocks = r.Statuses(now)
		out.Locations = blockprint.Locations(out.Blocks)
		voided := map[int]bool{}
		for _, m := range r.Moves {
			if m.Kind == blockprint.MoveVoid {
				voided[m.Voids] = true
			}
		}
		out.Moves = []moveView{}
		for i := len(r.Moves) - 1; i >= 0; i-- {
			out.Moves = append(out.Moves, moveView{Move: r.Moves[i], Voided: voided[r.Moves[i].Seq]})
		}
		out.Designs = append([]blockprint.Design{}, r.Designs...)
		out.Runs = r.RunViews()
	})
	if out.Locations == nil {
		out.Locations = []blockprint.LocationGroup{}
	}
	writeJSON(w, http.StatusOK, out)
}

type totalView struct {
	blockprint.Total
	Metres string `json:"metres"`
}

func (s *Server) handleTotals(w http.ResponseWriter, r *http.Request) {
	from, to := strings.TrimSpace(r.URL.Query().Get("from")), strings.TrimSpace(r.URL.Query().Get("to"))
	for _, d := range []string{from, to} {
		if d != "" {
			if _, err := time.Parse("2006-01-02", d); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a date (YYYY-MM-DD)", d))
				return
			}
		}
	}
	if from != "" && to != "" && to < from {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the range ends on %s, before it starts on %s", to, from))
		return
	}
	var totals []blockprint.Total
	var all int64
	s.store.Read(func(reg *blockprint.Register) { totals, all = reg.Totals(from, to) })
	out := struct {
		Totals []totalView `json:"totals"`
		All    string      `json:"all"`
	}{Totals: []totalView{}, All: blockprint.FormatMetres(all)}
	for _, t := range totals {
		out.Totals = append(out.Totals, totalView{Total: t, Metres: blockprint.FormatMetres(t.Cm)})
	}
	writeJSON(w, http.StatusOK, out)
}

type planRequest struct {
	Width     string `json:"width"`
	WidthUnit string `json:"widthUnit"`
	Margin    string `json:"margin"`
	Length    string `json:"length"` // metres
	Design    string `json:"design"`
	RepeatW   string `json:"repeatW"`
	RepeatH   string `json:"repeatH"`
	Layout    string `json:"layout"`
	Align     string `json:"align"`
}

type planResponse struct {
	Plan      blockprint.Plan       `json:"plan"`
	Design    *blockprint.Design    `json:"design,omitempty"`
	Readiness *blockprint.Readiness `json:"readiness,omitempty"`
}

func parseWidth(raw, unit string) (blockprint.Len, error) {
	switch unit {
	case "mm":
		return blockprint.ParseMM(raw, 2, "cloth width")
	case "cm":
		return blockprint.ParseCM(raw, "cloth width")
	case "in":
		return blockprint.ParseInches(raw, "cloth width")
	}
	return 0, fmt.Errorf("%q is not a unit: use mm, cm or in", unit)
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	var req planRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in, err := func() (blockprint.PlanInput, error) {
		var in blockprint.PlanInput
		var err error
		if in.FabricWidth, err = parseWidth(req.Width, req.WidthUnit); err != nil {
			return in, err
		}
		if strings.TrimSpace(req.Margin) != "" {
			if in.Margin, err = blockprint.ParseMM(req.Margin, 2, "margin"); err != nil {
				return in, err
			}
		}
		cm, err := blockprint.ParseMetres(req.Length, "length to print")
		if err != nil {
			return in, err
		}
		in.Length = blockprint.Len(cm) * 10 * blockprint.MM
		in.Align = blockprint.Align(req.Align)
		if strings.TrimSpace(req.Design) == "" {
			if in.RepeatW, err = blockprint.ParseMM(req.RepeatW, 1, "repeat width"); err != nil {
				return in, err
			}
			if in.RepeatH, err = blockprint.ParseMM(req.RepeatH, 1, "repeat height"); err != nil {
				return in, err
			}
			in.Layout = blockprint.Layout(req.Layout)
		}
		return in, nil
	}()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out planResponse
	var planErr error
	s.store.Read(func(reg *blockprint.Register) {
		if strings.TrimSpace(req.Design) != "" {
			i, ok := reg.FindDesign(req.Design)
			if !ok {
				planErr = fmt.Errorf("no design %q", req.Design)
				return
			}
			d := reg.Designs[i]
			out.Design = &d
			in.RepeatW, in.RepeatH, in.Layout = d.RepeatW, d.RepeatH, d.Layout
		}
		out.Plan, planErr = blockprint.MakePlan(in)
		if planErr != nil || out.Design == nil {
			return
		}
		rd, err := reg.CheckDesign(out.Design.ID, out.Plan.FullAcross+out.Plan.PartAcross, s.now())
		if err != nil {
			planErr = err
			return
		}
		out.Readiness = &rd
	})
	if planErr != nil {
		writeError(w, http.StatusBadRequest, planErr)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

type blockRequest struct {
	Edit     bool   `json:"edit"`
	Code     string `json:"code"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Width    string `json:"width"`
	Height   string `json:"height"`
	Note     string `json:"note"`
	Location string `json:"location"`
	At       string `json:"at"`
}

func (s *Server) handleBlock(w http.ResponseWriter, r *http.Request) {
	var req blockRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	width, err := blockprint.ParseMM(req.Width, 1, "width")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	height, err := blockprint.ParseMM(req.Height, 1, "height")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	b := blockprint.Block{Code: req.Code, Kind: req.Kind, Name: req.Name, Width: width, Height: height, Note: req.Note}
	msg := ""
	if err := s.store.Write(func(reg *blockprint.Register) error {
		if req.Edit {
			return reg.EditBlock(b)
		}
		m, err := reg.AddBlock(b, req.Location, req.At, s.now())
		msg = m
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	var m blockprint.Move
	if err := decodeBody(r, &m); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if m.Seq != 0 || m.Recorded != "" {
		writeError(w, http.StatusBadRequest, errors.New("the entry number and recording time are set by the tool"))
		return
	}
	msg := ""
	if err := s.store.Write(func(reg *blockprint.Register) error {
		var err error
		msg, err = reg.Record(m, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": msg})
}

type designRequest struct {
	Edit       bool                   `json:"edit"`
	ID         string                 `json:"id"`
	Name       string                 `json:"name"`
	RepeatW    string                 `json:"repeatW"`
	RepeatH    string                 `json:"repeatH"`
	Layout     string                 `json:"layout"`
	Passes     []blockprint.Pass      `json:"passes"`
	Colourways []blockprint.Colourway `json:"colourways"`
}

func (s *Server) handleDesign(w http.ResponseWriter, r *http.Request) {
	var req designRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rw, err := blockprint.ParseMM(req.RepeatW, 1, "repeat width")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rh, err := blockprint.ParseMM(req.RepeatH, 1, "repeat height")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	d := blockprint.Design{ID: req.ID, Name: req.Name, RepeatW: rw, RepeatH: rh, Layout: blockprint.Layout(req.Layout), Passes: req.Passes, Colourways: req.Colourways}
	if err := s.store.Write(func(reg *blockprint.Register) error { return reg.PutDesign(d, req.Edit) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": ""})
}

type runRequest struct {
	Design     string `json:"design"`
	Colourway  string `json:"colourway"`
	Metres     string `json:"metres"`
	PrintedOn  string `json:"printedOn"`
	Note       string `json:"note"`
	Supersedes int    `json:"supersedes"`
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	var req runRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cm, err := blockprint.ParseMetres(req.Metres, "metres printed")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	run := blockprint.Run{Design: req.Design, Colourway: req.Colourway, Cm: cm, PrintedOn: req.PrintedOn, Note: req.Note, Supersedes: req.Supersedes}
	if err := s.store.Write(func(reg *blockprint.Register) error { return reg.LogRun(run, s.now()) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": ""})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsView
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if req.OutDays < 1 || req.OutDays > 365 {
		writeError(w, http.StatusBadRequest, errors.New("days out before a block is flagged must be between 1 and 365"))
		return
	}
	tol, err := blockprint.ParseMM(req.Tolerance, 1, "size tolerance")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if tol > 10*blockprint.MM {
		writeError(w, http.StatusBadRequest, errors.New("a size tolerance above 10 mm would hide real misfits"))
		return
	}
	if err := s.store.Write(func(reg *blockprint.Register) error {
		reg.Settings = blockprint.Settings{OutDays: req.OutDays, Tolerance: tol}
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": ""})
}

func (s *Server) csv(name string, write func(*blockprint.Register, io.Writer, time.Time) error) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		var b strings.Builder
		var err error
		s.store.Read(func(reg *blockprint.Register) { err = write(reg, &b, s.now()) })
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		_, _ = io.WriteString(w, b.String())
	}
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
