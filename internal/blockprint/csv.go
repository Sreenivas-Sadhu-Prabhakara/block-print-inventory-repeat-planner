package blockprint

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"
)

// safeCell stops a spreadsheet from running a cell as a formula.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeAll(w io.Writer, header []string, rows [][]string) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		for i := range row {
			row[i] = safeCell(row[i])
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteBlocksCSV exports the catalogue with each block's current state.
func (r *Register) WriteBlocksCSV(w io.Writer, now time.Time) error {
	var rows [][]string
	for _, s := range r.Statuses(now) {
		rows = append(rows, []string{s.Block.Code, s.Block.Kind, s.Block.Name, s.Block.Width.String(), s.Block.Height.String(),
			s.State, s.Location, s.Who, s.Since, s.LastSeen, s.LastLoc, strconv.FormatBool(s.Overdue), s.Block.Note})
	}
	return writeAll(w, []string{"code", "kind", "name", "width_mm", "height_mm", "state", "location", "out_with", "since", "last_seen", "last_location", "out_overdue", "note"}, rows)
}

// WriteMovesCSV exports the whole movement log, voided entries included.
func (r *Register) WriteMovesCSV(w io.Writer) error {
	voided := r.voided()
	var rows [][]string
	for _, m := range r.Moves {
		v := ""
		if m.Voids > 0 {
			v = strconv.Itoa(m.Voids)
		}
		rows = append(rows, []string{strconv.Itoa(m.Seq), m.Block, m.Kind, m.Location, m.Who, m.At, m.Recorded, v, strconv.FormatBool(voided[m.Seq]), m.Note})
	}
	return writeAll(w, []string{"entry", "block", "kind", "location", "who", "happened_at", "recorded_at", "voids_entry", "is_voided", "note"}, rows)
}

// WriteRunsCSV exports the whole production log, corrected entries included
// and marked, so the file shows how each total was reached.
func (r *Register) WriteRunsCSV(w io.Writer) error {
	var rows [][]string
	views := r.RunViews()
	for i := len(views) - 1; i >= 0; i-- {
		v := views[i]
		sup, by := "", ""
		if v.Supersedes > 0 {
			sup = strconv.Itoa(v.Supersedes)
		}
		if v.SupersededBy > 0 {
			by = strconv.Itoa(v.SupersededBy)
		}
		rows = append(rows, []string{strconv.Itoa(v.Seq), v.Design, v.Colourway, FormatMetres(v.Cm), v.PrintedOn, v.Recorded, sup, by, strconv.FormatBool(v.SupersededBy == 0 && v.Cm > 0), v.Note})
	}
	return writeAll(w, []string{"entry", "design", "colourway", "metres", "printed_on", "recorded_at", "corrects_entry", "corrected_by", "counted", "note"}, rows)
}
