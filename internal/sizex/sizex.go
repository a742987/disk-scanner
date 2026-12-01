// Package sizex parses human sizes ("500MB", "2GB", "1.5TB") and formats
// byte counts back for display, using 1024-based units — byte-compatible
// with the legacy Python scanner's --min-size values and human_size column.
package sizex

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ErrInvalidSize marks all human-size parse failures.
var ErrInvalidSize = errors.New("invalid size")

var sizePattern = regexp.MustCompile(`^(\d+(?:\.\d+)?|\.\d+)([A-Z]*)$`)

var units = map[string]int64{
	"":   1,
	"B":  1,
	"KB": 1 << 10,
	"MB": 1 << 20,
	"GB": 1 << 30,
	"TB": 1 << 40,
}

// Parse converts a human size to bytes. A bare number means bytes.
// Accepted forms are case-insensitive: "500MB", "2gb", "1.5TB", "4096".
func Parse(s string) (int64, error) {
	text := strings.ToUpper(strings.Join(strings.Fields(s), ""))
	if text == "" {
		return 0, fmt.Errorf("%w: size cannot be empty; use e.g. 500MB, 2GB, 1.5TB", ErrInvalidSize)
	}
	m := sizePattern.FindStringSubmatch(text)
	if m == nil {
		return 0, fmt.Errorf("%w: %q; use e.g. 500MB, 2GB, 1.5TB", ErrInvalidSize, s)
	}
	num, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrInvalidSize, s)
	}
	mult, ok := units[m[2]]
	if !ok {
		return 0, fmt.Errorf("%w: unknown unit %q in %q; use one of: B, KB, MB, GB, TB", ErrInvalidSize, m[2], s)
	}
	if num*float64(mult) > math.MaxInt64 {
		return 0, fmt.Errorf("%w: %q exceeds the maximum representable size", ErrInvalidSize, s)
	}
	return int64(num * float64(mult)), nil
}

// Human formats a byte count the way the legacy human_size column does:
// integral "N B" below 1 KiB, otherwise two decimals against 1024-based
// units, capped at TB.
func Human(n int64) string {
	size := float64(n)
	if size < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	for _, u := range []string{"KB", "MB", "GB", "TB"} {
		size /= 1024
		if size < 1024 || u == "TB" {
			return fmt.Sprintf("%.2f %s", size, u)
		}
	}
	return fmt.Sprintf("%d B", n) // unreachable
}
