package win

import "testing"

func TestQuoteArg(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", `""`},
		{"plain", "plain"},
		{`C:\Users\me`, `C:\Users\me`}, // no specials: raw
		{"with space", `"with space"`},
		{`say "hi"`, `"say \"hi\""`},
		{`ends with backslash\`, `"ends with backslash\\"`}, // space forces quoting; trailing run doubled
		{`only\backslashes`, `only\backslashes`},            // no space/quote: raw, runs inert
		{`a\"b`, `"a\\\"b"`},                                // quote forces doubling of the run
		{`C:\path with space\`, `"C:\path with space\\"`},   // legacy -Drives "C:\" shape
	}
	for _, c := range cases {
		if got := quoteArg(c.in); got != c.want {
			t.Errorf("quoteArg(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCommandLinePassthrough(t *testing.T) {
	args := []string{
		`C:\`, `D:\Program Files (x86)`,
		"--min-size", "2GB", "--workers", "16", "--out-dir", `E:\my "weird" dir\`,
	}
	want := `C:\ "D:\Program Files (x86)" --min-size 2GB --workers 16 --out-dir "E:\my \"weird\" dir\\"`
	if got := CommandLine(args); got != want {
		t.Errorf("CommandLine =\n%s\nwant\n%s", got, want)
	}
}
