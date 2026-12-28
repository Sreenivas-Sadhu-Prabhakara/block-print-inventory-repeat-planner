package blockprint

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Register is everything the tool keeps, in one JSON file.
//
// Blocks and designs are master data and can be corrected. Movements and
// production runs are append-only logs: nothing in them is edited or deleted;
// a mistake is put right by a new entry that voids or supersedes the old one,
// and where a block is and how many metres were printed are always worked out
// by replaying the logs, never stored as a running figure.
type Register struct {
	Blocks   []Block  `json:"blocks"`
	Moves    []Move   `json:"moves"`
	Designs  []Design `json:"designs"`
	Runs     []Run    `json:"runs"`
	Settings Settings `json:"settings"`
}

// Kind of a printing tool.
const (
	KindBlock  = "block"
	KindScreen = "screen"
)

// Block is one carved wooden block or one screen.
type Block struct {
	Code     string `json:"code"`
	Kind     string `json:"kind"`
	Name     string `json:"name"` // what it prints, in the owner's words
	Width    Len    `json:"width"`
	Height   Len    `json:"height"`
	Note     string `json:"note"`
	Recorded string `json:"recorded"`
}

// Movement kinds.
const (
	MovePlaced  = "placed"  // put at a location (first shelving, or returned)
	MoveOut     = "out"     // taken out by a person
	MoveSeen    = "seen"    // seen at a location during a count
	MoveMissing = "missing" // looked for and not found
	MoveFound   = "found"   // found again, at a location
	MoveVoid    = "void"    // cancels an earlier entry recorded by mistake
)

// Move is one entry in the movement log.
type Move struct {
	Seq      int    `json:"seq"`
	Block    string `json:"block"`
	Kind     string `json:"kind"`
	Location string `json:"location,omitempty"`
	Who      string `json:"who,omitempty"`
	At       string `json:"at"`       // when it happened, as the person says: YYYY-MM-DDTHH:MM local
	Recorded string `json:"recorded"` // when it was typed in, set by the tool
	Note     string `json:"note,omitempty"`
	Voids    int    `json:"voids,omitempty"`
}

// Pass is one colour pass of a design: which block, in what role.
type Pass struct {
	Block string `json:"block"`
	Role  string `json:"role"`
}

// Colourway names a colour for each pass; an empty colour means that pass is
// not printed in this colourway.
type Colourway struct {
	Name    string   `json:"name"`
	Colours []string `json:"colours"`
}

// Design is a print: its repeat, layout, colour sequence and colourways.
type Design struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	RepeatW    Len         `json:"repeatW"`
	RepeatH    Len         `json:"repeatH"`
	Layout     Layout      `json:"layout"`
	Passes     []Pass      `json:"passes"`
	Colourways []Colourway `json:"colourways"`
}

// Run is one entry in the production log: metres printed of a design in a
// colourway. Cm is whole centimetres.
type Run struct {
	Seq        int    `json:"seq"`
	Design     string `json:"design"`
	Colourway  string `json:"colourway"`
	Cm         int64  `json:"cm"`
	PrintedOn  string `json:"printedOn"` // YYYY-MM-DD, as the person says
	Recorded   string `json:"recorded"`
	Note       string `json:"note,omitempty"`
	Supersedes int    `json:"supersedes,omitempty"`
}

// Settings are the owner's own working figures. Neither is a standard.
type Settings struct {
	OutDays   int `json:"outDays"`   // a block out longer than this is flagged
	Tolerance Len `json:"tolerance"` // block-to-repeat size difference allowed before a warning
}

// DefaultSettings are starting values only.
func DefaultSettings() Settings { return Settings{OutDays: 7, Tolerance: 50} }

// New returns an empty register.
func New() *Register {
	r := &Register{Settings: DefaultSettings()}
	r.Normalise()
	return r
}

// Normalise fills nil slices and missing settings after loading.
func (r *Register) Normalise() {
	if r.Blocks == nil {
		r.Blocks = []Block{}
	}
	if r.Moves == nil {
		r.Moves = []Move{}
	}
	if r.Designs == nil {
		r.Designs = []Design{}
	}
	if r.Runs == nil {
		r.Runs = []Run{}
	}
	if r.Settings.OutDays <= 0 {
		r.Settings.OutDays = DefaultSettings().OutDays
	}
	if r.Settings.Tolerance < 0 {
		r.Settings.Tolerance = DefaultSettings().Tolerance
	}
}

const (
	timeLayout = "2006-01-02T15:04"
	dateLayout = "2006-01-02"
)

func stamp(now time.Time) string { return now.Format(time.RFC3339) }

// eventTime reads a person's "when it happened": empty means now; a time in
// the future is refused.
func eventTime(raw string, now time.Time) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return now.Format(timeLayout), nil
	}
	t, err := time.ParseInLocation(timeLayout, raw, now.Location())
	if err != nil {
		return "", fmt.Errorf("%q is not a date and time (YYYY-MM-DDTHH:MM)", raw)
	}
	if t.After(now.Add(time.Minute)) {
		return "", fmt.Errorf("%s is in the future: record a movement once it has happened", raw)
	}
	return t.Format(timeLayout), nil
}

func eventDate(raw string, now time.Time) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return now.Format(dateLayout), nil
	}
	t, err := time.ParseInLocation(dateLayout, raw, now.Location())
	if err != nil {
		return "", fmt.Errorf("%q is not a date (YYYY-MM-DD)", raw)
	}
	if t.After(now) {
		return "", fmt.Errorf("%s is in the future: log metres once they are printed", raw)
	}
	return raw, nil
}

// ---------- blocks ----------

// FindBlock returns the block whose code matches by key.
func (r *Register) FindBlock(code string) (int, bool) {
	k := Key(code)
	for i, b := range r.Blocks {
		if Key(b.Code) == k {
			return i, true
		}
	}
	return -1, false
}

// AddBlock catalogues a new block and records where it is put.
func (r *Register) AddBlock(b Block, location, at string, now time.Time) (string, error) {
	b.Code, b.Name, b.Note = Clean(b.Code), Clean(b.Name), strings.TrimSpace(b.Note)
	if Key(b.Code) == "" {
		return "", errors.New("give the block a code with at least one letter or digit")
	}
	if i, ok := r.FindBlock(b.Code); ok {
		return "", fmt.Errorf("%q is already catalogued as %q (codes are matched ignoring case, spaces and punctuation)", b.Code, r.Blocks[i].Code)
	}
	if err := checkBlock(b); err != nil {
		return "", err
	}
	if Key(location) == "" {
		return "", errors.New("say where the block is kept")
	}
	b.Recorded = stamp(now)
	r.Blocks = append(r.Blocks, b)
	msg, err := r.Record(Move{Block: b.Code, Kind: MovePlaced, Location: location, At: at, Note: "catalogued"}, now)
	if err != nil {
		r.Blocks = r.Blocks[:len(r.Blocks)-1]
		return "", err
	}
	return msg, nil
}

// EditBlock corrects a block's description or measured size. The code cannot
// change: the movement log and designs refer to it.
func (r *Register) EditBlock(b Block) error {
	i, ok := r.FindBlock(b.Code)
	if !ok {
		return fmt.Errorf("no block %q in the catalogue", b.Code)
	}
	b.Code, b.Name, b.Note = r.Blocks[i].Code, Clean(b.Name), strings.TrimSpace(b.Note)
	if err := checkBlock(b); err != nil {
		return err
	}
	b.Recorded = r.Blocks[i].Recorded
	r.Blocks[i] = b
	return nil
}

func checkBlock(b Block) error {
	if b.Kind != KindBlock && b.Kind != KindScreen {
		return fmt.Errorf("%q is not a kind: use block or screen", b.Kind)
	}
	if b.Width < minRepeat || b.Height < minRepeat || b.Width > maxRepeat || b.Height > maxRepeat {
		return errors.New("a block or screen must measure between 5 mm and 3 m each way")
	}
	if b.Width%10 != 0 || b.Height%10 != 0 {
		return errors.New("give the measured size to one decimal of a millimetre")
	}
	return nil
}

// ---------- movements ----------

// canonicalLocation returns the spelling already in use for a location with
// the same key, so "rack1" files under an existing "Rack 1".
func (r *Register) canonicalLocation(loc string) string {
	loc = Clean(loc)
	k := Key(loc)
	for _, m := range r.Moves {
		if m.Location != "" && Key(m.Location) == k {
			return m.Location
		}
	}
	return loc
}

// Record appends a movement. It returns a message when it changed what was
// typed (a location filed under an existing spelling).
func (r *Register) Record(m Move, now time.Time) (string, error) {
	i, ok := r.FindBlock(m.Block)
	if !ok {
		return "", fmt.Errorf("no block %q in the catalogue", m.Block)
	}
	m.Block = r.Blocks[i].Code
	m.Who, m.Note = Clean(m.Who), strings.TrimSpace(m.Note)
	at, err := eventTime(m.At, now)
	if err != nil {
		return "", err
	}
	m.At = at
	msg := ""
	switch m.Kind {
	case MovePlaced, MoveSeen, MoveFound:
		if Key(m.Location) == "" {
			return "", fmt.Errorf("a %q entry needs the location", m.Kind)
		}
		typed := Clean(m.Location)
		m.Location = r.canonicalLocation(typed)
		if m.Location != typed {
			msg = fmt.Sprintf("Filed under the existing location %q (you typed %q).", m.Location, typed)
		}
		m.Who = ""
	case MoveOut:
		if Key(m.Who) == "" {
			return "", errors.New("say who took the block out")
		}
		m.Location = ""
	case MoveMissing:
		m.Location, m.Who = "", ""
	case MoveVoid:
		if m.Note == "" {
			return "", errors.New("say why the earlier entry is being voided")
		}
		target, found := r.move(m.Voids)
		switch {
		case !found:
			return "", fmt.Errorf("there is no movement number %d", m.Voids)
		case target.Kind == MoveVoid:
			return "", errors.New("a void cannot itself be voided: record the movement again instead")
		case Key(target.Block) != Key(m.Block):
			return "", fmt.Errorf("movement %d is for block %s, not %s", m.Voids, target.Block, m.Block)
		case r.voided()[m.Voids]:
			return "", fmt.Errorf("movement %d is already voided", m.Voids)
		}
		m.Location, m.Who = "", ""
	default:
		return "", fmt.Errorf("%q is not a movement kind", m.Kind)
	}
	if m.Kind != MoveVoid {
		m.Voids = 0
	}
	m.Seq = len(r.Moves) + 1
	m.Recorded = stamp(now)
	r.Moves = append(r.Moves, m)
	return msg, nil
}

func (r *Register) move(seq int) (Move, bool) {
	for _, m := range r.Moves {
		if m.Seq == seq {
			return m, true
		}
	}
	return Move{}, false
}

func (r *Register) voided() map[int]bool {
	v := map[int]bool{}
	for _, m := range r.Moves {
		if m.Kind == MoveVoid {
			v[m.Voids] = true
		}
	}
	return v
}

// Block states.
const (
	StateIn      = "in"
	StateOut     = "out"
	StateMissing = "missing"
	StateUnknown = "unknown"
)

// Status is where a block is, worked out by replaying its movements in the
// order they happened (not the order they were typed in).
type Status struct {
	Block    Block  `json:"block"`
	State    string `json:"state"`
	Location string `json:"location"` // current, when in
	LastAt   string `json:"lastAt"`   // last place it was known to be
	LastLoc  string `json:"lastLoc"`
	Who      string `json:"who"` // when out
	Since    string `json:"since"`
	Days     int    `json:"days"`    // days in the current state
	Overdue  bool   `json:"overdue"` // out longer than the setting
	LastSeen string `json:"lastSeen"`
}

// Statuses lists every block's current state.
func (r *Register) Statuses(now time.Time) []Status {
	voided := r.voided()
	byBlock := map[string][]Move{}
	for _, m := range r.Moves {
		if m.Kind == MoveVoid || voided[m.Seq] {
			continue
		}
		byBlock[Key(m.Block)] = append(byBlock[Key(m.Block)], m)
	}
	out := make([]Status, 0, len(r.Blocks))
	for _, b := range r.Blocks {
		moves := byBlock[Key(b.Code)]
		sort.SliceStable(moves, func(i, j int) bool {
			if moves[i].At != moves[j].At {
				return moves[i].At < moves[j].At
			}
			return moves[i].Seq < moves[j].Seq
		})
		s := Status{Block: b, State: StateUnknown}
		for _, m := range moves {
			switch m.Kind {
			case MovePlaced, MoveSeen, MoveFound:
				if s.State != StateIn || s.Location != m.Location {
					s.Since = m.At
				}
				s.State, s.Location, s.Who = StateIn, m.Location, ""
				s.LastLoc, s.LastAt, s.LastSeen = m.Location, m.At, m.At
			case MoveOut:
				s.State, s.Location, s.Who, s.Since = StateOut, "", m.Who, m.At
			case MoveMissing:
				if s.State != StateMissing {
					s.Since = m.At
				}
				s.State, s.Location, s.Who = StateMissing, "", ""
			}
		}
		if s.Since != "" {
			if t, err := time.ParseInLocation(timeLayout, s.Since, now.Location()); err == nil {
				s.Days = int(now.Sub(t).Hours() / 24)
			}
		}
		s.Overdue = s.State == StateOut && s.Days >= r.Settings.OutDays
		out = append(out, s)
	}
	return out
}

// LocationGroup lists the blocks currently in one place.
type LocationGroup struct {
	Location string   `json:"location"`
	Blocks   []string `json:"blocks"`
}

// Locations groups the blocks that are in, by place.
func Locations(st []Status) []LocationGroup {
	idx := map[string]int{}
	var out []LocationGroup
	for _, s := range st {
		if s.State != StateIn {
			continue
		}
		i, ok := idx[s.Location]
		if !ok {
			i = len(out)
			idx[s.Location] = i
			out = append(out, LocationGroup{Location: s.Location})
		}
		out[i].Blocks = append(out[i].Blocks, s.Block.Code)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Location < out[j].Location })
	return out
}

// ---------- designs ----------

// FindDesign returns the design whose id matches by key.
func (r *Register) FindDesign(id string) (int, bool) {
	k := Key(id)
	for i, d := range r.Designs {
		if Key(d.ID) == k {
			return i, true
		}
	}
	return -1, false
}

// PutDesign adds a design (edit false) or replaces the one with the same id
// (edit true). Adding an id that matches an existing design is refused, so a
// new design typed "Buti 01" cannot overwrite BUTI-01. A colourway that
// already has metres logged against it cannot be removed or renamed, or its
// totals would be orphaned without a word.
func (r *Register) PutDesign(d Design, edit bool) error {
	d.ID, d.Name = Clean(d.ID), Clean(d.Name)
	if Key(d.ID) == "" {
		return errors.New("give the design an id with at least one letter or digit")
	}
	if d.RepeatW < minRepeat || d.RepeatH < minRepeat || d.RepeatW > maxRepeat || d.RepeatH > maxRepeat {
		return errors.New("a repeat must be between 5 mm and 3 m each way")
	}
	if d.RepeatW%10 != 0 || d.RepeatH%10 != 0 {
		return errors.New("give the repeat to one decimal of a millimetre")
	}
	if !ValidLayout(d.Layout) {
		return fmt.Errorf("%q is not a layout", d.Layout)
	}
	if len(d.Passes) == 0 {
		return errors.New("a design needs at least one colour pass")
	}
	for i := range d.Passes {
		p := &d.Passes[i]
		bi, ok := r.FindBlock(p.Block)
		if !ok {
			return fmt.Errorf("pass %d: no block %q in the catalogue — catalogue it first", i+1, p.Block)
		}
		p.Block, p.Role = r.Blocks[bi].Code, Clean(p.Role)
	}
	if len(d.Colourways) == 0 {
		return errors.New("a design needs at least one colourway")
	}
	seen := map[string]string{}
	for i := range d.Colourways {
		c := &d.Colourways[i]
		c.Name = Clean(c.Name)
		k := Key(c.Name)
		if k == "" {
			return fmt.Errorf("colourway %d has no name", i+1)
		}
		if prev, dup := seen[k]; dup {
			return fmt.Errorf("colourways %q and %q are the same name typed two ways", prev, c.Name)
		}
		seen[k] = c.Name
		if len(c.Colours) != len(d.Passes) {
			return fmt.Errorf("colourway %q gives %d colours for %d passes", c.Name, len(c.Colours), len(d.Passes))
		}
		printed := false
		for j := range c.Colours {
			c.Colours[j] = Clean(c.Colours[j])
			printed = printed || c.Colours[j] != ""
		}
		if !printed {
			return fmt.Errorf("colourway %q prints no pass at all", c.Name)
		}
	}
	i, exists := r.FindDesign(d.ID)
	switch {
	case exists && !edit:
		return fmt.Errorf("%q is already a design as %q (ids are matched ignoring case, spaces and punctuation): use Edit on that design to change it", d.ID, r.Designs[i].ID)
	case !exists && edit:
		return fmt.Errorf("no design %q to edit", d.ID)
	case !exists:
		r.Designs = append(r.Designs, d)
		return nil
	}
	d.ID = r.Designs[i].ID
	counts := r.activeRunsByColourway(d.ID)
	for k, n := range counts {
		if _, kept := seen[k]; !kept {
			return fmt.Errorf("%d production entr%s still counted against colourway %q of %s: keep that colourway (rename it in a correction entry first if it was wrong)", n.count, plural(n.count, "y is", "ies are"), n.name, d.ID)
		}
	}
	r.Designs[i] = d
	return nil
}

type cwCount struct {
	name  string
	count int
}

func (r *Register) activeRunsByColourway(design string) map[string]cwCount {
	sup := r.superseded()
	out := map[string]cwCount{}
	for _, run := range r.Runs {
		if sup[run.Seq] || Key(run.Design) != Key(design) || run.Cm == 0 {
			continue
		}
		c := out[Key(run.Colourway)]
		c.name, c.count = run.Colourway, c.count+1
		out[Key(run.Colourway)] = c
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Severity of a readiness finding.
const (
	SevBad  = "bad"
	SevWarn = "warn"
	SevOK   = "ok"
)

// Finding is one line of a readiness check, with the reason it came from.
type Finding struct {
	Pass     int    `json:"pass"` // 1-based, 0 for the whole design
	Block    string `json:"block"`
	Severity string `json:"severity"`
	Text     string `json:"text"`
}

// Readiness checks a design's colour sequence against the catalogue: every
// block must be found, in, and the size of the repeat. It never answers "ready"
// without saying what it checked; it cannot see a cracked block or worn
// carving.
type Readiness struct {
	Design   string    `json:"design"`
	Ready    bool      `json:"ready"`
	Findings []Finding `json:"findings"`
}

// CheckDesign runs the readiness check. across is the number of strikes in a
// row, used to say how far a size error grows; 0 if no plan was made.
func (r *Register) CheckDesign(id string, across int, now time.Time) (Readiness, error) {
	di, ok := r.FindDesign(id)
	if !ok {
		return Readiness{}, fmt.Errorf("no design %q", id)
	}
	d := r.Designs[di]
	st := map[string]Status{}
	for _, s := range r.Statuses(now) {
		st[Key(s.Block.Code)] = s
	}
	res := Readiness{Design: d.ID, Ready: true, Findings: []Finding{}}
	add := func(p int, block, sev, text string) {
		res.Findings = append(res.Findings, Finding{Pass: p, Block: block, Severity: sev, Text: text})
		if sev == SevBad || sev == SevWarn {
			res.Ready = false
		}
	}
	tol := r.Settings.Tolerance
	for i, p := range d.Passes {
		n := i + 1
		s, found := st[Key(p.Block)]
		if !found {
			add(n, p.Block, SevBad, fmt.Sprintf("Block %s is not in the catalogue.", p.Block))
			continue
		}
		switch s.State {
		case StateMissing:
			last := "never seen"
			if s.LastLoc != "" {
				last = fmt.Sprintf("last seen at %s on %s", s.LastLoc, human(s.LastAt))
			}
			add(n, p.Block, SevBad, fmt.Sprintf("Block %s is reported missing since %s (%s).", p.Block, human(s.Since), last))
		case StateOut:
			add(n, p.Block, SevWarn, fmt.Sprintf("Block %s is out with %s since %s (%d days).", p.Block, s.Who, human(s.Since), s.Days))
		case StateUnknown:
			add(n, p.Block, SevBad, fmt.Sprintf("Block %s has no movement on record: where it is is unknown.", p.Block))
		default:
			add(n, p.Block, SevOK, fmt.Sprintf("Block %s is at %s.", p.Block, s.Location))
		}
		dw, dh := s.Block.Width-d.RepeatW, s.Block.Height-d.RepeatH
		if abs(dw) > tol || abs(dh) > tol {
			text := fmt.Sprintf("Block %s measures %s × %s mm against the repeat of %s × %s mm (%s mm across, %s mm down), more than your tolerance of %s mm.",
				p.Block, s.Block.Width, s.Block.Height, d.RepeatW, d.RepeatH, signed(dw), signed(dh), tol)
			if dw != 0 && across > 1 {
				text += fmt.Sprintf(" If each strike is placed against the last, the error grows %s mm per strike: %s mm by the end of a row of %d.", abs(dw), abs(dw)*Len(across), across)
			}
			if s.Block.Width == d.RepeatH && s.Block.Height == d.RepeatW {
				text += " It matches the repeat turned 90°: check its orientation."
			}
			add(n, p.Block, SevWarn, text)
		}
		for j := 0; j < i; j++ {
			if Key(d.Passes[j].Block) == Key(p.Block) {
				add(n, p.Block, SevOK, fmt.Sprintf("Block %s is also pass %d: it must be washed between the two colours.", p.Block, j+1))
				break
			}
		}
	}
	return res, nil
}

func abs(l Len) Len {
	if l < 0 {
		return -l
	}
	return l
}

func signed(l Len) string {
	if l > 0 {
		return "+" + l.String()
	}
	return l.String()
}

// ---------- production ----------

func (r *Register) superseded() map[int]bool {
	s := map[int]bool{}
	for _, run := range r.Runs {
		if run.Supersedes > 0 {
			s[run.Supersedes] = true
		}
	}
	return s
}

// LogRun appends a production entry. A correction supersedes an earlier entry
// in full; zero metres is allowed only as a correction (a withdrawal).
func (r *Register) LogRun(run Run, now time.Time) error {
	di, ok := r.FindDesign(run.Design)
	if !ok {
		return fmt.Errorf("no design %q", run.Design)
	}
	d := r.Designs[di]
	run.Design = d.ID
	matched := ""
	for _, c := range d.Colourways {
		if Key(c.Name) == Key(run.Colourway) {
			matched = c.Name
		}
	}
	if matched == "" {
		return fmt.Errorf("design %s has no colourway %q", d.ID, run.Colourway)
	}
	run.Colourway = matched
	if run.Cm < 0 {
		return errors.New("metres cannot be negative: correct the entry instead")
	}
	if run.Cm == 0 && run.Supersedes == 0 {
		return errors.New("give the metres printed")
	}
	if run.Cm > 100000*100 {
		return errors.New("that is more than 100 km in one entry: check the figure")
	}
	date, err := eventDate(run.PrintedOn, now)
	if err != nil {
		return err
	}
	run.PrintedOn = date
	run.Note = strings.TrimSpace(run.Note)
	if run.Supersedes != 0 {
		found := false
		for _, old := range r.Runs {
			found = found || old.Seq == run.Supersedes
		}
		if !found {
			return fmt.Errorf("there is no production entry %d to correct", run.Supersedes)
		}
		if r.superseded()[run.Supersedes] {
			return fmt.Errorf("entry %d has already been corrected: correct the latest entry instead", run.Supersedes)
		}
		if run.Note == "" {
			return errors.New("say why the entry is being corrected")
		}
	}
	run.Seq = len(r.Runs) + 1
	run.Recorded = stamp(now)
	r.Runs = append(r.Runs, run)
	return nil
}

// Total is metres printed of one design in one colourway.
type Total struct {
	Design    string `json:"design"`
	Colourway string `json:"colourway"`
	Cm        int64  `json:"cm"`
	Entries   int    `json:"entries"`
}

// Totals replays the production log: superseded entries drop out, and the
// rest are summed per design and colourway, within an optional date range
// (inclusive; empty means open). The result does not depend on the order the
// entries were typed in.
func (r *Register) Totals(from, to string) ([]Total, int64) {
	sup := r.superseded()
	idx := map[string]int{}
	out := []Total{}
	var all int64
	for _, run := range r.Runs {
		if sup[run.Seq] || (from != "" && run.PrintedOn < from) || (to != "" && run.PrintedOn > to) {
			continue
		}
		if run.Cm == 0 {
			continue
		}
		k := Key(run.Design) + "\x00" + Key(run.Colourway)
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, Total{Design: run.Design, Colourway: run.Colourway})
		}
		out[i].Cm += run.Cm
		out[i].Entries++
		all += run.Cm
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Design != out[j].Design {
			return out[i].Design < out[j].Design
		}
		return out[i].Colourway < out[j].Colourway
	})
	return out, all
}

// RunView is a production entry as shown: with what corrected it.
type RunView struct {
	Run
	SupersededBy int `json:"supersededBy,omitempty"`
}

// RunViews lists the log, newest first, marking corrected entries.
func (r *Register) RunViews() []RunView {
	by := map[int]int{}
	for _, run := range r.Runs {
		if run.Supersedes > 0 {
			by[run.Supersedes] = run.Seq
		}
	}
	out := make([]RunView, 0, len(r.Runs))
	for i := len(r.Runs) - 1; i >= 0; i-- {
		out = append(out, RunView{Run: r.Runs[i], SupersededBy: by[r.Runs[i].Seq]})
	}
	return out
}

// human prints a stored event time for a sentence: "2026-12-29 09:30".
func human(at string) string { return strings.Replace(at, "T", " ", 1) }
