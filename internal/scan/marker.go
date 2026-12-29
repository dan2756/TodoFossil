// Package scan finds TODO-style markers in source files.
package scan

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultTags are the markers looked for when none are configured.
var DefaultTags = []string{"TODO", "FIXME", "HACK", "XXX"}

// Match is a marker found on a line.
type Match struct {
	Tag   string // the marker, e.g. "TODO"
	Owner string // from TODO(owner), if present
	Text  string // the text after the marker
}

// Matcher finds markers in lines of text.
type Matcher struct {
	re *regexp.Regexp // any tag as a whole word
}

var (
	validTag    = regexp.MustCompile(`^\w+$`)
	ownerRE     = regexp.MustCompile(`^\(([^()]*)\)`)
	ownerFullRE = regexp.MustCompile(`^（([^（）]*)）`)
)

// commentClosers are stripped from the end of a marker's text.
// A closer with an opener is removed only when that comment is still open
// before the marker, so "-->" stays an arrow unless an HTML comment is
// open, and "#}" or "%>" stay in ordinary text. A closer with no opener is
// always removed: a block comment's "/*" may be on an earlier line.
var commentClosers = []struct {
	closer string
	opener string
}{
	{"*/", ""},
	{"-->", "<!--"},
	{"#}", "{#"},
	{"%>", "<%"},
}

// NewMatcher returns a Matcher for tags. Tags are case-sensitive and may
// contain only letters, digits and underscores.
func NewMatcher(tags []string) (*Matcher, error) {
	if len(tags) == 0 {
		return nil, errors.New("no tags to look for")
	}
	alts := make([]string, len(tags))
	for i, t := range tags {
		if !validTag.MatchString(t) {
			return nil, fmt.Errorf("invalid tag %q: use only letters, digits and underscores", t)
		}
		alts[i] = regexp.QuoteMeta(t)
	}
	return &Matcher{re: regexp.MustCompile(`\b(?:` + strings.Join(alts, "|") + `)\b`)}, nil
}

// Find returns the first marker on line, if any. A marker is a tag as a
// whole word, optionally followed by "(owner)" and a colon; its text is the
// rest of the line. The parentheses, the colon and the dash may be the
// fullwidth forms （ ）, ： and －, which an IME writes in place of the ASCII
// ones. Letters,
// digits, combining marks and connector punctuation outside ASCII are part
// of the word, so "ÄTODO" and "TODO＿LIST" are not markers. So is an
// apostrophe followed by a letter, as in "TODO's".
// A tag that is itself a quoted string, as in
// []string{"TODO"}, “TODO”, 「TODO」, 〝TODO〞 or ＂TODO＂, is not a marker.
func (m *Matcher) Find(line string) (Match, bool) {
	for _, loc := range m.re.FindAllStringIndex(line, -1) {
		start, end := loc[0], loc[1]
		if !wholeWord(line, start, end) || quoted(line, start, end) {
			continue
		}
		match := Match{Tag: line[start:end]}
		rest := line[end:]
		if owner, after, ok := splitOwner(rest); ok {
			match.Owner = owner
			rest = after
		}
		match.Text = cleanText(line[:start], rest)
		return match, true
	}
	return Match{}, false
}

// mayContain reports whether data contains any tag at all, so that most
// files can be skipped without splitting them into lines.
func (m *Matcher) mayContain(data []byte) bool {
	return m.re.Match(data)
}

// identRune reports whether r continues a word. The matcher's \b is
// ASCII-only, so without this a tag glued to a non-ASCII letter, digit or
// connector would look like a whole word. Connector punctuation includes
// the underscore and the fullwidth low line an IME writes in its place.
func identRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.M, r) || unicode.Is(unicode.Pc, r)
}

// wholeWord reports whether line[start:end] is bounded by a word break,
// counting Unicode letters, digits, combining marks and connector
// punctuation as part of the word. An apostrophe followed by a letter is
// part of the word too, so "TODO's" and "TODO’s" are not markers.
func wholeWord(line string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(line[:start])
		if identRune(r) {
			return false
		}
	}
	if end < len(line) {
		r, size := utf8.DecodeRuneInString(line[end:])
		if identRune(r) || cliticSuffix(r, line[end+size:]) {
			return false
		}
	}
	return true
}

// cliticSuffix reports whether r is an apostrophe introducing a letter,
// as in "TODO's" or "TODO’s". The fullwidth apostrophe counts too, since
// an IME writes it in place of "'".
func cliticSuffix(r rune, rest string) bool {
	if r != '\'' && r != '\u2019' && r != '\uFF07' {
		return false
	}
	next, _ := utf8.DecodeRuneInString(rest)
	return unicode.IsLetter(next)
}

// quotePairs maps an opening quote to the quotes that may close it.
// Straight quotes, backticks, curly quotes, guillemets, CJK corner quotes,
// CJK prime quotes and the fullwidth forms an IME writes all count, so a
// tag wrapped as "TODO", “TODO”, 「TODO」, 〝TODO〞 or ＂TODO＂ is not a marker.
// A low-9 quote („ “ or ‚ ‘) closes with the curly quote facing it. A
// reversed-9 quote (‟ or ‛) closes with the curly quote facing it. A prime
// quote 〝 closes with 〞 or 〟. Halfwidth and vertical presentation forms of
// the corner quotes count too.
var quotePairs = map[rune]string{
	'"':      `"`,
	'\'':     `'`,
	'`':      "`",
	'“':      "”",
	'‘':      "’",
	'«':      "»",
	'‹':      "›",
	'„':      "“", // U+201E closes with U+201C
	'‚':      "‘", // U+201A closes with U+2018
	'‟':      "”", // U+201F closes with U+201D
	'‛':      "’", // U+201B closes with U+2019
	'「':      "」",
	'『':      "』",
	'〝':      "〞〟", // U+301D closes with U+301E or U+301F
	'\uFF02': "\uFF02",
	'\uFF07': "\uFF07",
	'｢':      "｣", // U+FF62 U+FF63 halfwidth corner quotes
	'﹁':      "﹂", // U+FE41 U+FE42 vertical corner quotes
	'﹃':      "﹄", // U+FE43 U+FE44 vertical white corner quotes
}

// quoted reports whether line[start:end] is wrapped in a matching quote pair.
func quoted(line string, start, end int) bool {
	if start == 0 || end >= len(line) {
		return false
	}
	prev, _ := utf8.DecodeLastRuneInString(line[:start])
	next, _ := utf8.DecodeRuneInString(line[end:])
	closers, ok := quotePairs[prev]
	return ok && strings.ContainsRune(closers, next)
}

// cleanText strips the separator between a marker and its text, and a
// comment terminator at the end of the line. before is the text that
// precedes the marker.
func cleanText(before, s string) string {
	s = strings.TrimSpace(s)
	for _, c := range commentClosers {
		if !closerApplies(before, c.opener, c.closer) {
			continue
		}
		if t, ok := strings.CutSuffix(s, c.closer); ok {
			s = strings.TrimSpace(t)
			break
		}
	}
	if t, ok := strings.CutPrefix(s, ":"); ok {
		s = t
	} else if t, ok := strings.CutPrefix(s, "："); ok {
		s = t
	} else if t, ok := cutDash(s); ok {
		s = t
	}
	return strings.TrimSpace(s)
}

// cutDash strips a dash used as a separator. The dash may be "-" or the
// fullwidth hyphen "－" (U+FF0D); the space after it may be any Unicode
// space. A dash glued to the next word, as in "TODO-list", is left alone.
func cutDash(s string) (string, bool) {
	for _, dash := range []string{"-", "\uFF0D"} {
		t, ok := strings.CutPrefix(s, dash)
		if !ok {
			continue
		}
		trimmed := strings.TrimLeftFunc(t, unicode.IsSpace)
		if len(trimmed) < len(t) {
			return trimmed, true
		}
	}
	return "", false
}

// splitOwner parses a parenthetical owner glued to the tag. ASCII and
// fullwidth parentheses are both accepted; a mismatched pair is left as text.
func splitOwner(rest string) (owner, after string, ok bool) {
	for _, re := range [2]*regexp.Regexp{ownerRE, ownerFullRE} {
		if sm := re.FindStringSubmatch(rest); sm != nil {
			return strings.TrimSpace(sm[1]), rest[len(sm[0]):], true
		}
	}
	return "", rest, false
}

// closerApplies reports whether a trailing closer belongs to a comment that
// is still open before the marker. An empty opener is always eligible.
// Otherwise the last opener must sit after the last closer, so a finished
// comment earlier on the line does not eat an arrow or a template closer
// in the marker text.
func closerApplies(before, opener, closer string) bool {
	if opener == "" {
		return true
	}
	open := strings.LastIndex(before, opener)
	if open < 0 {
		return false
	}
	return open > strings.LastIndex(before, closer)
}
