package blockprint

import (
	"strings"
	"testing"
)

// Worked by hand: a 112 cm cloth, a 150 × 150 mm repeat, 10 m to print.
// Across: 1120 / 150 = 7 full (1050 mm) with 70 mm over. Down: 10000 / 150 =
// 66 full (9900 mm) with 100 mm over.
func base(l Layout) PlanInput {
	return PlanInput{FabricWidth: 1120 * MM, Length: 10 * Metre, RepeatW: 150 * MM, RepeatH: 150 * MM, Layout: l, Align: FromSelvedge}
}

func TestStraightKeepsThePartStrike(t *testing.T) {
	p, err := MakePlan(base(Straight))
	if err != nil {
		t.Fatal(err)
	}
	// Misleading answer this guards: "7 per row" with the 70 mm strip unmentioned.
	if p.FullAcross != 7 || p.PartAcross != 1 {
		t.Fatalf("across = %d full + %d part, want 7 + 1", p.FullAcross, p.PartAcross)
	}
	last := p.Columns[len(p.Columns)-1]
	if !last.Part || last.Visible != 70*MM || last.X != 1050*MM {
		t.Fatalf("last column %+v, want a 70 mm part at 1050 mm", last)
	}
	if p.FullRows != 66 || p.TrailRow != 100*MM {
		t.Fatalf("down = %d + %s mm, want 66 + 100", p.FullRows, p.TrailRow)
	}
	// 8 columns × 67 rows = 536; full 7 × 66 = 462.
	if p.TotalStrikes != 536 || p.FullStrikes != 462 || p.PartStrikes != 74 {
		t.Fatalf("strikes %d total %d full %d part, want 536/462/74", p.TotalStrikes, p.FullStrikes, p.PartStrikes)
	}
	if !strings.Contains(strings.Join(p.Notes, " "), "part-strike 70 mm wide (46.7% of the block)") {
		t.Fatalf("notes do not name the part-strike: %q", p.Notes)
	}
}

func TestHalfDropCounts(t *testing.T) {
	p, err := MakePlan(base(HalfDrop))
	if err != nil {
		t.Fatal(err)
	}
	// Even columns k=0,2,4,6: 66 full + 100 mm trail = 67 strikes.
	// Odd columns k=1,3,5,7 drop 75 mm: 75 lead, 9925 → 66 full + 25 trail = 68.
	// Total 4×67 + 4×68 = 540; full = 7 whole columns × 66 = 462.
	if p.TotalStrikes != 540 || p.FullStrikes != 462 {
		t.Fatalf("strikes %d total %d full, want 540/462", p.TotalStrikes, p.FullStrikes)
	}
	if p.Columns[1].Drop != 75*MM || p.Columns[0].Drop != 0 {
		t.Fatalf("drops %s, %s; want 0 and 75 mm", p.Columns[0].Drop, p.Columns[1].Drop)
	}
}

func TestHalfDropOfAnOddRepeatStaysExact(t *testing.T) {
	in := base(HalfDrop)
	in.RepeatH = 150*MM + 50 // 150.5 mm
	p, err := MakePlan(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Columns[1].Drop != 7525 { // 75.25 mm, not 75
		t.Fatalf("drop = %s mm, want 75.25", p.Columns[1].Drop)
	}
}

func TestHalfBrickCounts(t *testing.T) {
	p, err := MakePlan(base(HalfBrick))
	if err != nil {
		t.Fatal(err)
	}
	// Even rows: 7 full + 70 mm part. Odd rows (shifted 75): 75 part, 6 full, 145 part.
	// 33 even + 33 odd full rows, then the trailing 100 mm row (index 66, even).
	// Total 33×8 + 33×8 + 8 = 536; full 33×7 + 33×6 = 429.
	if p.TotalStrikes != 536 || p.FullStrikes != 429 {
		t.Fatalf("strikes %d total %d full, want 536/429", p.TotalStrikes, p.FullStrikes)
	}
	if len(p.OddColumns) != 8 || p.OddColumns[0].Visible != 75*MM || p.OddColumns[7].Visible != 145*MM {
		t.Fatalf("odd row columns %+v", p.OddColumns)
	}
}

func TestCentredSplitsTheLeftover(t *testing.T) {
	in := base(Straight)
	in.Align = Centred
	p, err := MakePlan(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.FullAcross != 7 || p.PartAcross != 2 || p.Columns[0].Visible != 35*MM || p.Columns[8].Visible != 35*MM {
		t.Fatalf("centred columns %+v", p.Columns)
	}
}

func TestRepeatWiderThanCloth(t *testing.T) {
	in := base(Straight)
	in.FabricWidth = 100 * MM
	p, err := MakePlan(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.FullAcross != 0 || p.PartAcross != 1 || p.FullStrikes != 0 || !strings.Contains(p.Notes[0], "wider than the printable width") {
		t.Fatalf("plan %+v", p)
	}
}

// The arithmetic summary must agree with counting strikes one by one.
func TestCountsMatchEnumeration(t *testing.T) {
	widths := []Len{1120 * MM, 1143 * MM, 900 * MM, 1500*MM + 37}
	repeats := [][2]Len{{150 * MM, 150 * MM}, {125 * MM, 200 * MM}, {150*MM + 50, 99*MM + 70}, {300 * MM, 300 * MM}, {1200 * MM, 600 * MM}}
	lengths := []Len{1 * Metre, 2*Metre + 333, 75 * MM, 450 * MM}
	for _, w := range widths {
		for _, r := range repeats {
			for _, l := range lengths {
				for _, lay := range []Layout{Straight, HalfDrop, HalfBrick} {
					for _, al := range []Align{FromSelvedge, Centred} {
						in := PlanInput{FabricWidth: w, Margin: 10 * MM, Length: l, RepeatW: r[0], RepeatH: r[1], Layout: lay, Align: al}
						p, err := MakePlan(in)
						if err != nil {
							t.Fatal(err)
						}
						rects := Enumerate(in, p.Printable, PhaseFor(in), l)
						var full, area int64
						for _, x := range rects {
							if !x.Part {
								full++
							}
							area += int64(x.W) * int64(x.H)
						}
						if int64(len(rects)) != p.TotalStrikes || full != p.FullStrikes {
							t.Fatalf("%+v: plan %d/%d, enumerated %d/%d", in, p.TotalStrikes, p.FullStrikes, len(rects), full)
						}
						if area != int64(p.Printable)*int64(l) {
							t.Fatalf("%+v: strikes cover %d, cloth is %d", in, area, int64(p.Printable)*int64(l))
						}
					}
				}
			}
		}
	}
}

func TestPlanRefusesNonsense(t *testing.T) {
	cases := map[string]func(*PlanInput){
		"no width":      func(p *PlanInput) { p.FabricWidth = 0 },
		"margins eat":   func(p *PlanInput) { p.Margin = 560 * MM },
		"tiny repeat":   func(p *PlanInput) { p.RepeatW = 4 * MM },
		"two decimals":  func(p *PlanInput) { p.RepeatH = 150*MM + 5 },
		"bad layout":    func(p *PlanInput) { p.Layout = "diagonal" },
		"bad alignment": func(p *PlanInput) { p.Align = "middle" },
		"no length":     func(p *PlanInput) { p.Length = 0 },
	}
	for name, change := range cases {
		in := base(Straight)
		change(&in)
		if _, err := MakePlan(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
