package sizex

import (
	"errors"
	"testing"
)

func TestParseValid(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"1024", 1024},
		{"0", 0},
		{"500MB", 500 << 20},
		{"2GB", 2 << 30},
		{"1.5TB", 1536 << 30},
		{"1kb", 1024},
		{"  2 GB ", 2 << 30},
		{".5KB", 512},
		{"256B", 256},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q) = error %v, want %d", c.in, err, c.want)
		}
		if got != c.want {
			t.Errorf("Parse(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, in := range []string{"", "  ", "abc", "5 gigs", "MB", "1.2.3GB", "-5MB", "5PB", "1e9"} {
		if _, err := Parse(in); !errors.Is(err, ErrInvalidSize) {
			t.Errorf("Parse(%q) error = %v, want ErrInvalidSize", in, err)
		}
	}
}

func TestParseOverflow(t *testing.T) {
	if _, err := Parse("99999999999TB"); !errors.Is(err, ErrInvalidSize) {
		t.Errorf("Parse overflow = %v, want ErrInvalidSize", err)
	}
}

func TestHuman(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{940, "940 B"},
		{1023, "1023 B"},
		{1024, "1.00 KB"},
		{1536, "1.50 KB"},
		{1 << 20, "1.00 MB"},
		{500 << 20, "500.00 MB"},
		{1 << 30, "1.00 GB"},
		{2 << 30, "2.00 GB"},
		{1 << 40, "1.00 TB"},
		{4000 << 40, "4000.00 TB"}, // capped at TB like the legacy formatter
	}
	for _, c := range cases {
		if got := Human(c.in); got != c.want {
			t.Errorf("Human(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
