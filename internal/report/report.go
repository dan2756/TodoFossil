// Package report formats todo-age results as a table, JSON, CSV or NDJSON.
package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dan2756/todo-age/internal/age"
)

// Row is one marker together with the blame of its line.
type Row struct {
	File        string `json:"file"`
	Line        int    `json:"line"`
	Tag         string `json:"tag"`
	Text        string `json:"text"`
	Owner       string `json:"owner"`
	Author      string `json:"author"`
	Email       string `json:"email"`
	Commit      string `json:"commit"`
	Date        string `json:"date"`
	AgeDays     int    `json:"age_days"`
	Uncommitted bool   `json:"uncommitted"`

	Time time.Time     `json:"-"` // author time, or the current time if uncommitted
	Age  time.Duration `json:"-"` // exact age, for filtering and sorting
}

// Formats are the supported output formats; the first is the default.
var Formats = []string{"table", "json", "csv", "ndjson"}

// ValidFormat reports whether format is one of Formats.
func ValidFormat(format string) bool {
	return slices.Contains(Formats, format)
}

// Write writes rows to w in format.
func Write(w io.Writer, format string, rows []Row) error {
	switch format {
	case "table":
		return writeTable(w, rows)
	case "json":
		if rows == nil {
			rows = []Row{}
		}
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	case "ndjson":
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
		return nil
	case "csv":
		return writeCSV(w, rows)
	}
	return fmt.Errorf("unknown format %q (want %s)", format, strings.Join(Formats, ", "))
}

var csvHeader = []string{
	"file", "line", "tag", "text", "owner", "author", "email",
	"commit", "date", "age_days", "uncommitted",
}

func writeCSV(w io.Writer, rows []Row) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return err
	}
	for _, r := range rows {
		rec := []string{
			r.File, strconv.Itoa(r.Line), r.Tag, r.Text, r.Owner, r.Author, r.Email,
			r.Commit, r.Date, strconv.Itoa(r.AgeDays), strconv.FormatBool(r.Uncommitted),
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// columnGap is the space between table columns. It matches the padding
// text/tabwriter used to add on top of the widest cell.
const columnGap = 2

type tableRow struct {
	cols [5]string
	text string
}

func writeTable(w io.Writer, rows []Row) error {
	recs := make([]tableRow, 0, len(rows)+1)
	recs = append(recs, tableRow{
		cols: [5]string{"AGE", "DATE", "AUTHOR", "TAG", "LOCATION"},
		text: "TEXT",
	})
	for _, r := range rows {
		tag := r.Tag
		if r.Owner != "" {
			tag += "(" + r.Owner + ")"
		}
		recs = append(recs, tableRow{
			cols: [5]string{
				age.Human(r.Age),
				r.Date,
				cell(r.Author),
				cell(tag),
				fmt.Sprintf("%s:%d", cell(r.File), r.Line),
			},
			text: cell(r.Text),
		})
	}
	// text/tabwriter counts runes and treats every rune as one column, so a
	// wide character shifts the rest of the row right and a combining mark
	// shifts it left. Pad by display columns instead.
	var widths [5]int
	for _, rec := range recs {
		for i, c := range rec.cols {
			widths[i] = max(widths[i], displayWidth(c)+columnGap)
		}
	}
	var line strings.Builder
	for _, rec := range recs {
		line.Reset()
		for i, c := range rec.cols {
			line.WriteString(c)
			if n := widths[i] - displayWidth(c); n > 0 {
				line.WriteString(strings.Repeat(" ", n))
			}
		}
		line.WriteString(rec.text)
		line.WriteByte('\n')
		if _, err := io.WriteString(w, line.String()); err != nil {
			return err
		}
	}
	return nil
}

// displayWidth is the number of terminal columns s occupies: most runes are
// one, East Asian wide and fullwidth runes are two, and combining marks and
// format characters are zero.
func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		w += runeWidth(r)
	}
	return w
}

func runeWidth(r rune) int {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if isWide(r) {
		return 2
	}
	return 1
}

// isWide reports whether r has East Asian width Wide or Fullwidth.
func isWide(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115F,
		r == 0x2329 || r == 0x232A,
		r >= 0x2E80 && r <= 0x303E,
		r >= 0x3040 && r <= 0x3247,
		r >= 0x3250 && r <= 0x4DBF,
		r >= 0x4E00 && r <= 0xA4CF,
		r >= 0xA960 && r <= 0xA97C,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE10 && r <= 0xFE19,
		r >= 0xFE30 && r <= 0xFE6F,
		r >= 0xFF01 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x20000 && r <= 0x3FFFD:
		return true
	default:
		return false
	}
}

// cell keeps tabs, newlines and other control characters in a value from
// breaking table columns or emitting a terminal escape. Line and paragraph
// separators and bidi controls are not control characters, but they break a
// row the same way: a separator splits it, and a right-to-left override
// reorders the rest of it so marker text can land in another column.
func cell(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || isBidiControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
}

// isBidiControl reports whether r is a bidirectional control (Unicode
// Bidi_Control), including embeds, overrides, isolates and marks.
func isBidiControl(r rune) bool {
	switch r {
	case '\u061C', '\u200E', '\u200F',
		'\u202A', '\u202B', '\u202C', '\u202D', '\u202E',
		'\u2066', '\u2067', '\u2068', '\u2069':
		return true
	default:
		return false
	}
}
