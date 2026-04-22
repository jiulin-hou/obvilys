package config

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	def := 99 * time.Second
	cases := []struct {
		input string
		want  time.Duration
	}{
		{"30s", 30 * time.Second},
		{"5m", 5 * time.Minute},
		{"2h", 2 * time.Hour},
		{"1d", 24 * time.Hour},
		{"", def},
		{"bad", def},
	}
	for _, c := range cases {
		got := parseDuration(c.input, def)
		if got != c.want {
			t.Errorf("parseDuration(%q) = %v, want %v", c.input, got, c.want)
		}
	}
}
