package blockprint

import (
	"errors"
	"fmt"
)

// Layout is how the repeat is stepped across the cloth.
type Layout string

const (
	// Straight: every strike sits square beside and below the last.
	Straight Layout = "straight"
	// HalfDrop: every second column is dropped by half the repeat height.
	HalfDrop Layout = "half-drop"
	// HalfBrick: every second row is shifted by half the repeat width.
	HalfBrick Layout = "half-brick"
)

// ValidLayout reports whether l is one of the three layouts.
func ValidLayout(l Layout) bool { return l == Straight || l == HalfDrop || l == HalfBrick }

// Align says where the first full strike of a row starts.
type Align string

const (
	// FromSelvedge starts a full strike at the edge of the printable width; any
	// part-strike falls at the far edge.
	FromSelvedge Align = "selvedge"
	// Centred splits the part-strike equally between the two edges.
	Centred Align = "centre"
)

// PlanInput is everything the repeat planner needs. All lengths are Len.
type PlanInput struct {
	FabricWidth Len    `json:"fabricWidth"`
	Margin      Len    `json:"margin"` // left unprinted at EACH selvedge
	Length      Len    `json:"length"` // length of cloth to print
	RepeatW     Len    `json:"repeatW"`
	RepeatH     Len    `json:"repeatH"`
	Layout      Layout `json:"layout"`
	Align       Align  `json:"align"`
}

// Column is one vertical band of strikes across the printable width.
// X is measured from the inner edge of the left margin.
type Column struct {
	K       int  `json:"k"` // lattice index; 0 is the first full column
	X       Len  `json:"x"`
	Visible Len  `json:"visible"`
	Part    bool `json:"part"`
	Drop    Len  `json:"drop"` // half-drop offset of this column, else 0
}

// Rect is one strike clipped to the cloth, for the preview drawing.
type Rect struct {
	X    Len  `json:"x"`
	Y    Len  `json:"y"`
	W    Len  `json:"w"`
	H    Len  `json:"h"`
	Part bool `json:"part"`
}

// Plan is the answer: how many strikes each block takes, where they go, and
// every part-strike spelled out rather than rounded away.
type Plan struct {
	Input        PlanInput `json:"input"`
	Printable    Len       `json:"printable"`
	Columns      []Column  `json:"columns"`     // even rows (all rows unless half-brick)
	OddColumns   []Column  `json:"oddColumns"`  // odd rows of a half-brick
	FullAcross   int       `json:"fullAcross"`  // full strikes in an even row
	PartAcross   int       `json:"partAcross"`  // part-strikes in an even row
	FullRows     int64     `json:"fullRows"`    // full repeats along the length (undropped columns)
	TrailRow     Len       `json:"trailRow"`    // height of the last part row, 0 if none
	FullStrikes  int64     `json:"fullStrikes"` // per block, whole length
	PartStrikes  int64     `json:"partStrikes"` // per block, whole length
	TotalStrikes int64     `json:"totalStrikes"`
	Preview      []Rect    `json:"preview"`
	PreviewH     Len       `json:"previewH"`
	Notes        []string  `json:"notes"`
}

// Limits keep the arithmetic and the answer sensible.
const (
	minRepeat = 5 * MM
	maxRepeat = 3 * Metre
	maxWidth  = 10 * Metre
	maxLength = 100000 * Metre
)

// band is a stretch of a 1-D lattice clipped to [0,total].
type band struct {
	k            int
	start, size  Len
	part, isLead bool
}

// bands lists the clipped strikes of a lattice with the given period whose
// points sit at phase + k*period, over [0,total]. Used across the width, where
// the count is small.
func bands(total, period, phase Len) []band {
	var out []band
	// first k with phase+k*period+period > 0
	k := int(floorDiv(-phase, period))
	for ; ; k++ {
		start := phase + Len(k)*period
		end := start + period
		if start >= total {
			break
		}
		if end <= 0 {
			continue
		}
		s, e := max(start, 0), min(end, total)
		out = append(out, band{k: k, start: s, size: e - s, part: e-s < period})
	}
	return out
}

func floorDiv(a, b Len) Len {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// along summarises a column of strikes down the length without listing them:
// a leading part of height lead (from a drop), full strikes, a trailing part.
type along struct {
	lead  Len
	full  int64
	trail Len
}

func alongLength(length, period, drop Len) along {
	if drop >= length {
		return along{lead: length}
	}
	rest := length - drop
	full := int64(rest / period)
	return along{lead: drop, full: full, trail: rest - Len(full)*period}
}

func (a along) strikes() int64 {
	n := a.full
	if a.lead > 0 {
		n++
	}
	if a.trail > 0 {
		n++
	}
	return n
}

// MakePlan works out the repeat.
func MakePlan(in PlanInput) (Plan, error) {
	if err := checkInput(in); err != nil {
		return Plan{}, err
	}
	p := Plan{Input: in, Printable: in.FabricWidth - 2*in.Margin, Columns: []Column{}, OddColumns: []Column{}, Notes: []string{}}
	W, H := in.RepeatW, in.RepeatH
	full := p.Printable / W
	rem := p.Printable - full*W
	phase := Len(0)
	if in.Align == Centred && rem > 0 {
		phase = rem / 2 // the left part gets the smaller half when rem is odd
	}
	even := bands(p.Printable, W, phase)
	p.Columns = toColumns(even)
	var odd []band
	if in.Layout == HalfBrick {
		odd = bands(p.Printable, W, phase+W/2)
		p.OddColumns = toColumns(odd)
	}
	if in.Layout == HalfDrop {
		for i := range p.Columns {
			if p.Columns[i].K%2 != 0 {
				p.Columns[i].Drop = H / 2
			}
		}
	}
	for _, b := range even {
		if b.part {
			p.PartAcross++
		} else {
			p.FullAcross++
		}
	}
	rows := alongLength(in.Length, H, 0)
	p.FullRows, p.TrailRow = rows.full, rows.trail

	switch in.Layout {
	case Straight:
		countGrid(&p, even, rows)
	case HalfDrop:
		dropped := alongLength(in.Length, H, H/2)
		for _, c := range p.Columns {
			a := rows
			if c.Drop > 0 {
				a = dropped
			}
			n := a.strikes()
			p.TotalStrikes += n
			if !c.Part {
				p.FullStrikes += a.full
			}
		}
	case HalfBrick:
		evenRows := (rows.full + 1) / 2 // rows 0,2,4… among the full rows
		oddRows := rows.full / 2
		trailOdd := rows.full%2 == 1 // index of the trailing row is rows.full
		addRows := func(bs []band, n int64, partRow bool) {
			for _, b := range bs {
				p.TotalStrikes += n
				if !b.part && !partRow {
					p.FullStrikes += n
				}
			}
		}
		addRows(even, evenRows, false)
		addRows(odd, oddRows, false)
		if rows.trail > 0 {
			if trailOdd {
				addRows(odd, 1, true)
			} else {
				addRows(even, 1, true)
			}
		}
	}
	p.PartStrikes = p.TotalStrikes - p.FullStrikes
	p.Preview, p.PreviewH = preview(in, p.Printable, phase)
	p.Notes = notes(p, rem, phase)
	return p, nil
}

func countGrid(p *Plan, across []band, rows along) {
	for _, b := range across {
		p.TotalStrikes += rows.strikes()
		if !b.part {
			p.FullStrikes += rows.full
		}
	}
}

func toColumns(bs []band) []Column {
	out := make([]Column, 0, len(bs))
	for _, b := range bs {
		out = append(out, Column{K: b.k, X: b.start, Visible: b.size, Part: b.part})
	}
	return out
}

func checkInput(in PlanInput) error {
	switch {
	case in.FabricWidth <= 0:
		return errors.New("give the width of the cloth")
	case in.FabricWidth > maxWidth:
		return fmt.Errorf("a cloth width of %s mm is more than this tool plans for (10 m)", in.FabricWidth)
	case in.Margin < 0:
		return errors.New("the margin cannot be negative")
	case 2*in.Margin >= in.FabricWidth:
		return fmt.Errorf("margins of %s mm each side leave nothing to print on a %s mm cloth", in.Margin, in.FabricWidth)
	case in.Length <= 0:
		return errors.New("give the length of cloth to print")
	case in.Length > maxLength:
		return errors.New("that length is more than this tool plans for (100 km)")
	case in.RepeatW < minRepeat || in.RepeatH < minRepeat:
		return errors.New("a repeat must be at least 5 mm each way")
	case in.RepeatW > maxRepeat || in.RepeatH > maxRepeat:
		return errors.New("a repeat of more than 3 m is more than this tool plans for")
	case in.RepeatW%10 != 0 || in.RepeatH%10 != 0:
		return errors.New("give the repeat to one decimal of a millimetre")
	case !ValidLayout(in.Layout):
		return fmt.Errorf("%q is not a layout: use straight, half-drop or half-brick", in.Layout)
	case in.Align != FromSelvedge && in.Align != Centred:
		return fmt.Errorf("%q is not an alignment: use selvedge or centre", in.Align)
	}
	return nil
}

// preview lists the strikes in the first stretch of cloth (up to three repeats
// long) for the drawing. It enumerates strikes one by one, so a test can check
// the counting arithmetic against it.
func preview(in PlanInput, printable, phase Len) ([]Rect, Len) {
	h := min(in.Length, 3*in.RepeatH)
	return Enumerate(in, printable, phase, h), h
}

// Enumerate lists every strike clipped to [0,printable]×[0,length], one by one.
func Enumerate(in PlanInput, printable, phase, length Len) []Rect {
	W, H := in.RepeatW, in.RepeatH
	var out []Rect
	emit := func(x band, y band) {
		out = append(out, Rect{X: x.start, Y: y.start, W: x.size, H: y.size, Part: x.part || y.part})
	}
	switch in.Layout {
	case HalfBrick:
		for _, y := range bands(length, H, 0) {
			ph := phase
			if y.k%2 != 0 {
				ph += W / 2
			}
			for _, x := range bands(printable, W, ph) {
				emit(x, y)
			}
		}
	default:
		for _, x := range bands(printable, W, phase) {
			drop := Len(0)
			if in.Layout == HalfDrop && x.k%2 != 0 {
				drop = H / 2
			}
			for _, y := range bands(length, H, drop) {
				emit(x, y)
			}
		}
	}
	return out
}

// PhaseFor returns the across-phase MakePlan uses, for tests and callers that
// enumerate.
func PhaseFor(in PlanInput) Len {
	printable := in.FabricWidth - 2*in.Margin
	rem := printable - (printable/in.RepeatW)*in.RepeatW
	if in.Align == Centred && rem > 0 {
		return rem / 2
	}
	return 0
}

func pct(part, whole Len) string {
	// percentage to one decimal, rounded half up, in integers
	v := (int64(part)*1000 + int64(whole)/2) / int64(whole)
	return trimScaled(v, 1)
}

func notes(p Plan, rem, phase Len) []string {
	in := p.Input
	W, H := in.RepeatW, in.RepeatH
	var n []string
	switch {
	case p.FullAcross == 0:
		n = append(n, fmt.Sprintf("The repeat (%s mm wide) is wider than the printable width (%s mm): no strike fits whole across the cloth; every strike hangs off an edge.", W, p.Printable))
	case rem == 0:
		n = append(n, fmt.Sprintf("%d full repeats fit exactly across the printable width of %s mm.", p.FullAcross, p.Printable))
	case in.Align == Centred:
		left, right := phase, rem-phase
		n = append(n, fmt.Sprintf("%d full repeats across, and %s mm left over: a part-strike of %s mm at the left edge and %s mm at the right (%s%% and %s%% of the block). Mask the block or print past the edge.", p.FullAcross, rem, left, right, pct(left, W), pct(right, W)))
	default:
		n = append(n, fmt.Sprintf("%d full repeats across, and %s mm left over at the far edge: every row ends in a part-strike %s mm wide (%s%% of the block). Mask the block or print past the edge.", p.FullAcross, rem, rem, pct(rem, W)))
	}
	if p.TrailRow > 0 {
		n = append(n, fmt.Sprintf("The length is not a whole number of repeats: %d full repeats down the cloth, then a last part row %s mm deep.", p.FullRows, p.TrailRow))
	} else {
		n = append(n, fmt.Sprintf("Exactly %d repeats down the length.", p.FullRows))
	}
	switch in.Layout {
	case HalfDrop:
		n = append(n, fmt.Sprintf("Half-drop: every second column starts %s mm lower, so it begins with a half strike at the top and its strikes do not line up with the next column's.", H/2))
	case HalfBrick:
		n = append(n, fmt.Sprintf("Half-brick: every second row is shifted %s mm across, so the part-strikes at the edges differ between rows.", W/2))
	}
	return n
}
