package scan

import "testing"

func TestFind(t *testing.T) {
	m, err := NewMatcher(DefaultTags)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		line  string
		want  Match
		found bool
	}{
		{"// TODO: fix this", Match{"TODO", "", "fix this"}, true},
		{"# FIXME(alice): handle nil", Match{"FIXME", "alice", "handle nil"}, true},
		{"/* HACK work around the vendor bug */", Match{"HACK", "", "work around the vendor bug"}, true},
		{"<!-- XXX: remove before release -->", Match{"XXX", "", "remove before release"}, true},
		{"<!-- TODO: send -->", Match{"TODO", "", "send"}, true},
		{"// TODO: send -->", Match{"TODO", "", "send -->"}, true},
		{"// TODO: write <!-- comment -->", Match{"TODO", "", "write <!-- comment -->"}, true},
		{"<!-- note --> TODO: a -->", Match{"TODO", "", "a -->"}, true},
		{"<!-- note --> <!-- TODO: nested -->", Match{"TODO", "", "nested"}, true},
		{" * TODO: continued */", Match{"TODO", "", "continued"}, true},
		{"// TODO: set {1#}", Match{"TODO", "", "set {1#}"}, true},
		{"{# TODO: inside #}", Match{"TODO", "", "inside"}, true},
		{"// TODO: 100%>", Match{"TODO", "", "100%>"}, true},
		{"<% TODO: inside %>", Match{"TODO", "", "inside"}, true},
		{"	x := f() // TODO(bob) no colon", Match{"TODO", "bob", "no colon"}, true},
		{"-- TODO - dash separator", Match{"TODO", "", "dash separator"}, true},
		{"// TODO\uFF0D fullwidth hyphen", Match{"TODO", "", "fullwidth hyphen"}, true},
		{"// XXX \uFF0D remove before launch", Match{"XXX", "", "remove before launch"}, true},
		{"// TODO\u3000\uFF0D\u3000both fullwidth", Match{"TODO", "", "both fullwidth"}, true},
		{"// TODO\uFF0Dtext", Match{"TODO", "", "\uFF0Dtext"}, true},
		{"; FIXME:no space", Match{"FIXME", "", "no space"}, true},
		{"// TODO( carol ): padded owner", Match{"TODO", "carol", "padded owner"}, true},
		{"// TODO(): empty owner", Match{"TODO", "", "empty owner"}, true},
		{"// TODO", Match{"TODO", "", ""}, true},
		{"/* TODO */", Match{"TODO", "", ""}, true},
		{"// TODO and FIXME on one line", Match{"TODO", "", "and FIXME on one line"}, true},
		{"tags := []string{\"TODO\", \"FIXME\"} // HACK: keep in sync", Match{"HACK", "", "keep in sync"}, true},
		{"// TODOS are not markers", Match{}, false},
		{"// TODO's problem", Match{}, false},
		{"// TODO’s problem", Match{}, false},
		{"// TODO\uFF07s problem", Match{}, false},
		{"// TODO's, then TODO: real", Match{"TODO", "", "real"}, true},
		{"// TODO: it's fine", Match{"TODO", "", "it's fine"}, true},
		{"don't TODO this", Match{"TODO", "", "this"}, true},
		{"// todo: lowercase is not a marker", Match{}, false},
		{"var TODO_LIST = nil", Match{}, false},
		{"var TODO＿LIST = nil", Match{}, false},
		{"var FIXME＿FLAG = 1", Match{}, false},
		{"// XXX‿REMOVE", Match{}, false},
		{"// ＿TODO: glued to a connector", Match{}, false},
		{"var TODO＿LIST = nil // TODO: real", Match{"TODO", "", "real"}, true},
		{"const mask = 0xXXX", Match{}, false},
		{"// ÄTODO: glued to a letter", Match{}, false},
		{"// TODOα: glued to a letter", Match{}, false},
		{"// TODO²: glued to a digit", Match{}, false},
		{"// TODO\u0301: combining mark", Match{}, false},
		{"// ÄTODO then TODO: real", Match{"TODO", "", "real"}, true},
		{"// café TODO: keep", Match{"TODO", "", "keep"}, true},
		{"// TODO: über", Match{"TODO", "", "über"}, true},
		{"// TODO：fullwidth colon", Match{"TODO", "", "fullwidth colon"}, true},
		{"// TODO（sam）：fullwidth owner", Match{"TODO", "sam", "fullwidth owner"}, true},
		{"// TODO（ carol ）：padded fullwidth owner", Match{"TODO", "carol", "padded fullwidth owner"}, true},
		{"// TODO(sam)：ascii owner, fullwidth colon", Match{"TODO", "sam", "ascii owner, fullwidth colon"}, true},
		{"// TODO（sam): mismatched parens", Match{"TODO", "", "（sam): mismatched parens"}, true},
		{"tags := []string{\"TODO\", 'FIXME', `XXX`}", Match{}, false},
		{"// see “TODO” here", Match{}, false},
		{"// see ‘FIXME’ here", Match{}, false},
		{"// see «XXX» here", Match{}, false},
		{"// see \uFF02TODO\uFF02 here", Match{}, false},
		{"// see \uFF07FIXME\uFF07 here", Match{}, false},
		{"// see \u201ETODO\u201C here", Match{}, false},
		{"// see \u201AFIXME\u2018 here", Match{}, false},
		{"// see \u2039XXX\u203A here", Match{}, false},
		{"// see 「TODO」 here", Match{}, false},
		{"// see 『FIXME』 here", Match{}, false},
		{"// see 〝TODO〞 here", Match{}, false},
		{"// see 〝FIXME〟 here", Match{}, false},
		{"// see ‟TODO” here", Match{}, false},
		{"// see ‛XXX’ here", Match{}, false},
		{"// see ｢XXX｣ here", Match{}, false},
		{"// see ﹁TODO﹂ here", Match{}, false},
		{"// see ﹃HACK﹄ here", Match{}, false},
		{"// \uFF02TODO\uFF02 then TODO: real", Match{"TODO", "", "real"}, true},
		{"// “TODO” then TODO: real", Match{"TODO", "", "real"}, true},
		{"// 「TODO」 then TODO: real", Match{"TODO", "", "real"}, true},
		{"// 『FIXME』 then FIXME: real", Match{"FIXME", "", "real"}, true},
		{"// 〝TODO〞 then TODO: real", Match{"TODO", "", "real"}, true},
		{"// ‟HACK” then HACK: real", Match{"HACK", "", "real"}, true},
		{"// “TODO: inside quotes”", Match{"TODO", "", "inside quotes”"}, true},
		{"// 「TODO: inside quotes」", Match{"TODO", "", "inside quotes」"}, true},
		{"// 〝TODO: inside quotes〞", Match{"TODO", "", "inside quotes〞"}, true},
		{"", Match{}, false},
	}
	for _, tt := range tests {
		got, found := m.Find(tt.line)
		if found != tt.found || got != tt.want {
			t.Errorf("Find(%q) = %+v, %v; want %+v, %v", tt.line, got, found, tt.want, tt.found)
		}
	}
}

func TestCustomTags(t *testing.T) {
	m, err := NewMatcher([]string{"BUG", "NOTE"})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := m.Find("// BUG(dan): off by one"); !ok || got != (Match{"BUG", "dan", "off by one"}) {
		t.Errorf("BUG marker: got %+v, %v", got, ok)
	}
	if _, ok := m.Find("// TODO: not configured"); ok {
		t.Error("TODO matched although only BUG and NOTE were configured")
	}
}

func TestNewMatcherErrors(t *testing.T) {
	for _, tags := range [][]string{nil, {"TO DO"}, {"TODO", ""}, {"@todo"}} {
		if _, err := NewMatcher(tags); err == nil {
			t.Errorf("NewMatcher(%q): expected an error", tags)
		}
	}
}
