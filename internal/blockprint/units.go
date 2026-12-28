// Package blockprint holds the pure logic of the block-print inventory and
// repeat planner: lengths and how they are typed, the repeat arithmetic, and
// the register of blocks, movements, designs and metres printed.
package blockprint

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Len is a length in hundredths of a millimetre. Every size, width and length
// in the tool is one of these, so no arithmetic ever touches a binary float.
// A repeat is typed to one decimal of a millimetre, which keeps half of it
// (the half-drop offset) exact in this unit.
type Len int64

// MM is one millimetre as a Len.
const MM Len = 100

// Inch is one inch as a Len: 25.4 mm exactly.
const Inch Len = 2540

// Metre is one metre as a Len.
const Metre Len = 100000

// String prints the length in millimetres with only the decimals it needs.
func (l Len) String() string { return trimScaled(int64(l), 2) }

// trimScaled prints v / 10^places without trailing zero decimals.
func trimScaled(v int64, places int) string {
	neg := v < 0
	if neg {
		v = -v
	}
	scale := int64(1)
	for i := 0; i < places; i++ {
		scale *= 10
	}
	s := strconv.FormatInt(v/scale, 10)
	if frac := v % scale; frac != 0 {
		f := fmt.Sprintf("%0*d", places, frac)
		s += "." + strings.TrimRight(f, "0")
	}
	if neg {
		s = "-" + s
	}
	return s
}

// FormatMetres prints a whole number of centimetres as metres, always with two
// decimals, so 1250 reads 12.50.
func FormatMetres(cm int64) string {
	neg := cm < 0
	if neg {
		cm = -cm
	}
	s := fmt.Sprintf("%d.%02d", cm/100, cm%100)
	if neg {
		s = "-" + s
	}
	return s
}

// parseDecimal reads a non-negative decimal typed by a person and returns it
// scaled by 10^places as an exact integer. A comma is accepted only as a
// well-formed thousands separator — international (1,000,000) or Indian
// (10,00,000) grouping. "1,5" is refused, never read as 15.
func parseDecimal(raw string, places int, what string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("%s is empty", what)
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%s cannot be negative (you typed %q)", what, raw)
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if hasDot && strings.Contains(frac, ",") {
		return 0, fmt.Errorf("%s: %q has a comma after the decimal point", what, raw)
	}
	if strings.Contains(whole, ",") {
		if !wellGrouped(whole) {
			return 0, fmt.Errorf("%s: %q is not a number this tool can read — a comma is only accepted between groups of thousands (1,000 or 1,00,000); use a point for decimals", what, raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if whole == "" {
		whole = "0"
	}
	if !allDigits(whole) || (hasDot && (frac == "" || !allDigits(frac))) {
		return 0, fmt.Errorf("%s: %q is not a number", what, raw)
	}
	if len(frac) > places {
		if places == 0 {
			return 0, fmt.Errorf("%s: %q must be a whole number", what, raw)
		}
		return 0, fmt.Errorf("%s: %q has more than %d decimal place(s)", what, raw, places)
	}
	if len(whole) > 12 {
		return 0, fmt.Errorf("%s: %q is too large", what, raw)
	}
	frac += strings.Repeat("0", places-len(frac))
	v, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a number", what, raw)
	}
	return v, nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// wellGrouped accepts 1,234,567 (groups of three) and 12,34,567 (Indian:
// three at the end, twos before it). The first group may be shorter.
func wellGrouped(s string) bool {
	groups := strings.Split(s, ",")
	if len(groups) < 2 || len(groups[0]) == 0 || len(groups[0]) > 3 {
		return false
	}
	for _, g := range groups {
		if !allDigits(g) {
			return false
		}
	}
	if len(groups[len(groups)-1]) != 3 {
		return false
	}
	middle := groups[1 : len(groups)-1]
	international, indian := true, len(groups[0]) <= 2
	for _, g := range middle {
		if len(g) != 3 {
			international = false
		}
		if len(g) != 2 {
			indian = false
		}
	}
	return international || indian
}

// ParseMM reads a length typed in millimetres, to at most `places` decimals
// (1 for a repeat or block size, 2 elsewhere).
func ParseMM(raw string, places int, what string) (Len, error) {
	if places < 0 || places > 2 {
		places = 2
	}
	v, err := parseDecimal(raw, places, what+" (mm)")
	if err != nil {
		return 0, err
	}
	for i := places; i < 2; i++ {
		v *= 10
	}
	return Len(v), nil
}

// ParseInches reads a width typed in inches. It must be in steps of 0.05 inch
// so the conversion to hundredths of a millimetre is exact (0.05 in = 1.27 mm).
func ParseInches(raw, what string) (Len, error) {
	v, err := parseDecimal(raw, 2, what+" (inches)")
	if err != nil {
		return 0, err
	}
	if v%5 != 0 {
		return 0, fmt.Errorf("%s: %q inches is not a step of 0.05 inch; give it in mm or cm instead", what, raw)
	}
	return Len(v * 254 / 10), nil
}

// ParseMetres reads metres typed to at most two decimals and returns whole
// centimetres.
func ParseMetres(raw, what string) (int64, error) {
	return parseDecimal(raw, 2, what+" (metres)")
}

// Key is the matching form of a name: letters and digits only, lower case.
// "Rack 1", "rack-1" and "RACK1" share one key, so they cannot silently become
// three places.
func Key(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Clean trims a name and collapses inner runs of spaces.
func Clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// ParseCM reads a width typed in centimetres, to at most two decimals.
func ParseCM(raw, what string) (Len, error) {
	v, err := parseDecimal(raw, 2, what+" (cm)")
	if err != nil {
		return 0, err
	}
	return Len(v * 10), nil
}
