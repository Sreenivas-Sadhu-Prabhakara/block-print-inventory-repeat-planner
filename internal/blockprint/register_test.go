package blockprint

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local)

func blk(code string, w, h Len) Block {
	return Block{Code: code, Kind: KindBlock, Name: code, Width: w, Height: h}
}

func mustAdd(t *testing.T, r *Register, b Block, loc, at string) {
	t.Helper()
	if _, err := r.AddBlock(b, loc, at, now); err != nil {
		t.Fatal(err)
	}
}

func mustRecord(t *testing.T, r *Register, m Move) {
	t.Helper()
	if _, err := r.Record(m, now); err != nil {
		t.Fatal(err)
	}
}

func status(t *testing.T, r *Register, code string) Status {
	t.Helper()
	for _, s := range r.Statuses(now) {
		if Key(s.Block.Code) == Key(code) {
			return s
		}
	}
	t.Fatalf("no status for %s", code)
	return Status{}
}

func TestDuplicateCodeTypedTwoWays(t *testing.T) {
	r := New()
	mustAdd(t, r, blk("R-12", 150*MM, 150*MM), "Rack 1", "")
	if _, err := r.AddBlock(blk("r 12", 150*MM, 150*MM), "Rack 1", "", now); err == nil || !strings.Contains(err.Error(), "R-12") {
		t.Fatalf("look-alike code accepted: %v", err)
	}
}

func TestLocationLookAlikeFilesUnderExisting(t *testing.T) {
	r := New()
	mustAdd(t, r, blk("A1", 150*MM, 150*MM), "Rack 1", "")
	msg, err := r.AddBlock(blk("A2", 150*MM, 150*MM), "rack-1", "", now)
	if err != nil || !strings.Contains(msg, "Rack 1") {
		t.Fatalf("msg %q err %v", msg, err)
	}
	groups := Locations(r.Statuses(now))
	if len(groups) != 1 || len(groups[0].Blocks) != 2 {
		t.Fatalf("one rack became %d places: %+v", len(groups), groups)
	}
}

// A "missing" typed in late, for a time after the last "seen", must win; a
// "seen" typed in late, for a time before the "missing", must not undo it.
func TestReplayOrderIsEventOrder(t *testing.T) {
	r := New()
	mustAdd(t, r, blk("B7", 150*MM, 150*MM), "Rack 2", "2026-12-01T09:00")
	mustRecord(t, r, Move{Block: "B7", Kind: MoveMissing, At: "2026-12-20T10:00"})
	mustRecord(t, r, Move{Block: "B7", Kind: MoveSeen, Location: "Rack 2", At: "2026-12-10T10:00"})
	s := status(t, r, "B7")
	if s.State != StateMissing || s.LastLoc != "Rack 2" || s.LastAt != "2026-12-10T10:00" {
		t.Fatalf("status %+v, want missing, last seen Rack 2 on the 10th", s)
	}
	// Same entries typed in time order give the same answer.
	r2 := New()
	mustAdd(t, r2, blk("B7", 150*MM, 150*MM), "Rack 2", "2026-12-01T09:00")
	mustRecord(t, r2, Move{Block: "B7", Kind: MoveSeen, Location: "Rack 2", At: "2026-12-10T10:00"})
	mustRecord(t, r2, Move{Block: "B7", Kind: MoveMissing, At: "2026-12-20T10:00"})
	s2 := status(t, r2, "B7")
	if s2.State != s.State || s2.Since != s.Since || s2.LastAt != s.LastAt {
		t.Fatalf("order of typing changed the answer: %+v vs %+v", s, s2)
	}
}

func TestOutOverdueAndVoid(t *testing.T) {
	r := New()
	mustAdd(t, r, blk("C3", 150*MM, 150*MM), "Shelf A", "2026-12-01T09:00")
	mustRecord(t, r, Move{Block: "C3", Kind: MoveOut, Who: "Ramesh", At: "2026-12-20T09:00"})
	s := status(t, r, "C3")
	if s.State != StateOut || s.Who != "Ramesh" || s.Days != 9 || !s.Overdue {
		t.Fatalf("status %+v, want out with Ramesh 9 days, overdue", s)
	}
	out := r.Moves[len(r.Moves)-1].Seq
	if _, err := r.Record(Move{Block: "C3", Kind: MoveVoid, Voids: out}, now); err == nil {
		t.Fatal("a void with no reason was accepted")
	}
	mustRecord(t, r, Move{Block: "C3", Kind: MoveVoid, Voids: out, Note: "typed against the wrong block"})
	if s := status(t, r, "C3"); s.State != StateIn || s.Location != "Shelf A" {
		t.Fatalf("after void %+v", s)
	}
	if _, err := r.Record(Move{Block: "C3", Kind: MoveVoid, Voids: out, Note: "again"}, now); err == nil {
		t.Fatal("voided twice")
	}
	if len(r.Moves) != 3 {
		t.Fatal("the log lost an entry")
	}
}

func TestMovementRefusals(t *testing.T) {
	r := New()
	mustAdd(t, r, blk("D1", 150*MM, 150*MM), "Shelf A", "")
	bad := []Move{
		{Block: "D9", Kind: MoveSeen, Location: "Shelf A"},
		{Block: "D1", Kind: MoveOut},
		{Block: "D1", Kind: MovePlaced},
		{Block: "D1", Kind: MoveSeen, Location: "Shelf A", At: "2027-01-05T10:00"},
		{Block: "D1", Kind: "lost"},
		{Block: "D1", Kind: MoveVoid, Voids: 99, Note: "x"},
	}
	for _, m := range bad {
		if _, err := r.Record(m, now); err == nil {
			t.Errorf("accepted %+v", m)
		}
	}
}

func designFixture(t *testing.T) *Register {
	r := New()
	mustAdd(t, r, blk("OUT-1", 150*MM, 150*MM), "Rack 1", "")
	mustAdd(t, r, blk("FIL-1", 150*MM, 150*MM), "Rack 1", "")
	mustAdd(t, r, blk("FIL-2", 150*MM, 150*MM), "Rack 1", "")
	if err := r.PutDesign(Design{ID: "BUTI-01", Name: "Small buti", RepeatW: 150 * MM, RepeatH: 150 * MM, Layout: HalfDrop,
		Passes:     []Pass{{Block: "out-1", Role: "outline"}, {Block: "FIL-1", Role: "fill"}, {Block: "FIL-2", Role: "background"}},
		Colourways: []Colourway{{Name: "Indigo", Colours: []string{"black", "indigo", ""}}, {Name: "Madder", Colours: []string{"black", "red", "ivory"}}},
	}, false); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReadinessIsNotFalselyReassuring(t *testing.T) {
	r := designFixture(t)
	res, _ := r.CheckDesign("buti-01", 7, now)
	if !res.Ready {
		t.Fatalf("all in and the right size, yet not ready: %+v", res.Findings)
	}
	mustRecord(t, r, Move{Block: "FIL-1", Kind: MoveMissing})
	mustRecord(t, r, Move{Block: "FIL-2", Kind: MoveOut, Who: "Sita"})
	r.Blocks[0].Width = 151 * MM
	res, _ = r.CheckDesign("BUTI-01", 7, now)
	if res.Ready {
		t.Fatal("ready with a missing block")
	}
	text := ""
	for _, f := range res.Findings {
		text += f.Severity + ": " + f.Text + "\n"
	}
	for _, want := range []string{"bad: Block FIL-1 is reported missing", "last seen at Rack 1", "warn: Block FIL-2 is out with Sita", "+1 mm across", "7 mm by the end of a row of 7"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

func TestToleranceAndOrientation(t *testing.T) {
	r := designFixture(t)
	r.Blocks[0].Width = 150*MM + 40 // inside 0.5 mm
	if res, _ := r.CheckDesign("BUTI-01", 7, now); !res.Ready {
		t.Fatalf("a 0.4 mm difference inside the tolerance was flagged: %+v", res.Findings)
	}
	r.Designs[0].RepeatH = 200 * MM
	r.Blocks[0].Width, r.Blocks[0].Height = 200*MM, 150*MM
	res, _ := r.CheckDesign("BUTI-01", 7, now)
	if res.Ready || !strings.Contains(res.Findings[1].Text, "turned 90°") {
		t.Fatalf("%+v", res.Findings)
	}
}

func TestDesignValidation(t *testing.T) {
	r := designFixture(t)
	d := r.Designs[0]
	d.Passes = append(d.Passes, Pass{Block: "NOPE"})
	if err := r.PutDesign(d, true); err == nil {
		t.Fatal("a pass with an uncatalogued block was accepted")
	}
	d = r.Designs[0]
	d.Colourways = append(d.Colourways, Colourway{Name: "indigo ", Colours: []string{"a", "b", "c"}})
	if err := r.PutDesign(d, true); err == nil {
		t.Fatal("a colourway typed two ways was accepted")
	}
	d = r.Designs[0]
	d.Colourways = []Colourway{{Name: "Short", Colours: []string{"a"}}}
	if err := r.PutDesign(d, true); err == nil {
		t.Fatal("too few colours accepted")
	}
}

func TestTotalsCorrectionsAndOrder(t *testing.T) {
	r := designFixture(t)
	log := func(run Run) {
		t.Helper()
		if err := r.LogRun(run, now); err != nil {
			t.Fatal(err)
		}
	}
	log(Run{Design: "BUTI-01", Colourway: "indigo", Cm: 4000, PrintedOn: "2026-12-02"}) // 1
	log(Run{Design: "buti01", Colourway: "Madder ", Cm: 2550, PrintedOn: "2026-12-03"}) // 2
	log(Run{Design: "BUTI-01", Colourway: "Indigo", Cm: 1200, PrintedOn: "2026-12-04"}) // 3
	// Entry 1 was really 40.5 m; correction recorded late.
	log(Run{Design: "BUTI-01", Colourway: "Indigo", Cm: 4050, PrintedOn: "2026-12-02", Supersedes: 1, Note: "miscounted"})
	// Entry 3 was never printed: withdrawn.
	log(Run{Design: "BUTI-01", Colourway: "Indigo", Cm: 0, PrintedOn: "2026-12-04", Supersedes: 3, Note: "duplicate"})
	totals, all := r.Totals("", "")
	// Hand: Indigo 40.50 m, Madder 25.50 m, together 66.00 m.
	if len(totals) != 2 || totals[0].Colourway != "Indigo" || totals[0].Cm != 4050 || totals[1].Cm != 2550 || all != 6600 {
		t.Fatalf("totals %+v all %d", totals, all)
	}
	if err := r.LogRun(Run{Design: "BUTI-01", Colourway: "Indigo", Cm: 100, Supersedes: 1, Note: "x"}, now); err == nil {
		t.Fatal("an already-corrected entry was corrected again")
	}
	// Replaying the same entries in any order gives the same totals.
	shuffled := New()
	shuffled.Designs = r.Designs
	for _, i := range []int{4, 0, 3, 2, 1} {
		shuffled.Runs = append(shuffled.Runs, r.Runs[i])
	}
	t2, all2 := shuffled.Totals("", "")
	a, _ := json.Marshal(totals)
	b, _ := json.Marshal(t2)
	if !bytes.Equal(a, b) || all != all2 {
		t.Fatalf("order changed totals: %s vs %s", a, b)
	}
	if in, _ := r.Totals("2026-12-03", "2026-12-31"); len(in) != 1 || in[0].Colourway != "Madder" {
		t.Fatalf("date filter %+v", in)
	}
}

func TestRunRefusals(t *testing.T) {
	r := designFixture(t)
	bad := []Run{
		{Design: "BUTI-01", Colourway: "Indigo", Cm: 0},
		{Design: "BUTI-01", Colourway: "Saffron", Cm: 100},
		{Design: "NOPE", Colourway: "Indigo", Cm: 100},
		{Design: "BUTI-01", Colourway: "Indigo", Cm: 100, PrintedOn: "2027-02-01"},
		{Design: "BUTI-01", Colourway: "Indigo", Cm: 100, Supersedes: 9, Note: "x"},
	}
	for _, run := range bad {
		if err := r.LogRun(run, now); err == nil {
			t.Errorf("accepted %+v", run)
		}
	}
}

func TestColourwayWithMetresCannotBeDropped(t *testing.T) {
	r := designFixture(t)
	if err := r.LogRun(Run{Design: "BUTI-01", Colourway: "Madder", Cm: 1000}, now); err != nil {
		t.Fatal(err)
	}
	d := r.Designs[0]
	d.Colourways = d.Colourways[:1]
	if err := r.PutDesign(d, true); err == nil || !strings.Contains(err.Error(), "Madder") {
		t.Fatalf("dropping a colourway with logged metres: %v", err)
	}
}

func TestCSVExportDefusesFormulas(t *testing.T) {
	r := designFixture(t)
	if err := r.LogRun(Run{Design: "BUTI-01", Colourway: "Madder", Cm: 1000, Note: "=HYPERLINK(1)"}, now); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := r.WriteRunsCSV(&b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "'=HYPERLINK") || !strings.Contains(b.String(), "10.00") {
		t.Fatalf("csv:\n%s", b.String())
	}
}

// Review: adding a design whose id matches an existing one (typed another
// way) must be refused, not silently replace its repeat, layout and passes.
func TestNewDesignCannotReplaceAnother(t *testing.T) {
	r := designFixture(t)
	other := Design{ID: "Buti 01", Name: "Big new buti", RepeatW: 200 * MM, RepeatH: 200 * MM, Layout: Straight,
		Passes:     []Pass{{Block: "OUT-1", Role: "outline"}},
		Colourways: []Colourway{{Name: "Indigo", Colours: []string{"black"}}, {Name: "Madder", Colours: []string{"red"}}}}
	if err := r.PutDesign(other, false); err == nil || !strings.Contains(err.Error(), `already a design as "BUTI-01"`) {
		t.Fatalf("a new design with a matching id: %v", err)
	}
	if d := r.Designs[0]; len(r.Designs) != 1 || d.RepeatW != 150*MM || d.Layout != HalfDrop || len(d.Passes) != 3 {
		t.Fatalf("existing design changed: %+v", r.Designs)
	}
	other.ID = "NEW-9"
	if err := r.PutDesign(other, true); err == nil || !strings.Contains(err.Error(), "no design") {
		t.Fatalf("editing a design that does not exist: %v", err)
	}
}
