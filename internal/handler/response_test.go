package handler

import "testing"

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Grace & Glory (Live in Lagos)": "grace-glory-live-in-lagos",
		"  New Single 2026! ":           "new-single-2026",
		"AduragbemeeSings":              "aduragbemeesings",
	}
	for in, want := range cases {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
