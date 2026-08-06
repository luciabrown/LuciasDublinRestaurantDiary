package models

import "testing"

func TestNextStatus(t *testing.T) {
	cases := []struct {
		current string
		want    string
	}{
		{StatusUnvisited, StatusWantToGo},
		{StatusWantToGo, StatusVisited},
		{StatusVisited, StatusUnvisited},
		{"", StatusUnvisited},
		{"bogus", StatusUnvisited},
	}
	for _, c := range cases {
		if got := NextStatus(c.current); got != c.want {
			t.Errorf("NextStatus(%q) = %q, want %q", c.current, got, c.want)
		}
	}
}
