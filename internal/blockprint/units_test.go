package blockprint

import "testing"

func TestParseMetresCommas(t *testing.T) {
	good := map[string]int64{
		"12.5":        1250,
		"12":          1200,
		"0.05":        5,
		"1,250":       125000,
		"1,250.75":    125075,
		"1,00,000":    10000000, // Indian grouping
		"10,00,000":   100000000,
		"100,000":     10000000, // international
		"1,000,000":   100000000,
		" 3.10 ":      310,
		".5":          50,
		"1,23,45,678": 12345678 * 100,
	}
	for in, want := range good {
		got, err := ParseMetres(in, "metres")
		if err != nil || got != want {
			t.Errorf("%q = %d, %v; want %d", in, got, err, want)
		}
	}
	// Each of these has been read as a wrong number by an earlier tool.
	for _, in := range []string{"1,5", "1,00,00", "80,50", "12,5", "1,0000", "12,345,67,890", "1.2.3", "12.345", "-3", "", "abc", "1,250,5", "5."} {
		if v, err := ParseMetres(in, "metres"); err == nil {
			t.Errorf("%q accepted as %d", in, v)
		}
	}
}

func TestParseMM(t *testing.T) {
	if v, err := ParseMM("150.5", 1, "repeat"); err != nil || v != 15050 {
		t.Fatalf("150.5 = %d %v", v, err)
	}
	if _, err := ParseMM("150.55", 1, "repeat"); err == nil {
		t.Fatal("two decimals accepted for a repeat")
	}
	if v, err := ParseMM("150.55", 2, "width"); err != nil || v != 15055 {
		t.Fatalf("150.55 = %d %v", v, err)
	}
	if _, err := ParseMM("150,5", 1, "repeat"); err == nil {
		t.Fatal("a decimal comma was accepted")
	}
}

func TestParseInches(t *testing.T) {
	// 44 in × 25.4 = 1117.6 mm; 44.25 in = 1123.95 mm.
	if v, err := ParseInches("44", "width"); err != nil || v != 111760 {
		t.Fatalf("44 in = %d %v", v, err)
	}
	if v, err := ParseInches("44.25", "width"); err != nil || v != 112395 {
		t.Fatalf("44.25 in = %d %v", v, err)
	}
	if _, err := ParseInches("44.33", "width"); err == nil {
		t.Fatal("an inexact inch width was accepted")
	}
}

func TestKeyAndFormat(t *testing.T) {
	if Key("Rack 1") != Key("rack-1") || Key("RACK1 ") != "rack1" {
		t.Fatal("look-alikes do not share a key")
	}
	if Len(15050).String() != "150.5" || Len(7525).String() != "75.25" || Len(-50).String() != "-0.5" {
		t.Fatal("length formatting")
	}
	if FormatMetres(1250) != "12.50" || FormatMetres(5) != "0.05" {
		t.Fatal("metre formatting")
	}
}
