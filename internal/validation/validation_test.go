package validation

import "testing"

func TestIsValidEmail(t *testing.T) {
	valid := []string{"fan@aduragbemeesings.com", "booking.team+vip@example.org"}
	for _, e := range valid {
		if !IsValidEmail(e) {
			t.Errorf("expected %q to be valid", e)
		}
	}
	invalid := []string{"", "not-an-email", "bad@", "@domain.com", "Name <a@b.com>"}
	for _, e := range invalid {
		if IsValidEmail(e) {
			t.Errorf("expected %q to be invalid", e)
		}
	}
}

func TestIsSafeURL(t *testing.T) {
	if !IsSafeURL("") || !IsSafeURL("https://aduragbemeesings.com/cover.jpg") || !IsSafeURL("http://localhost:9000/a.png") {
		t.Errorf("expected valid http/https/empty URLs to pass")
	}
	for _, bad := range []string{"javascript:alert(1)", "data:text/html,<script>", "ftp://example.com/file"} {
		if IsSafeURL(bad) {
			t.Errorf("expected unsafe URL %q to be rejected", bad)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("StrongPass123!"); err != nil {
		t.Errorf("expected strong password to pass, got %v", err)
	}
	for _, weak := range []string{"short1A", "alllowercase123", "ALLUPPERCASE123", "NoDigitsHere!"} {
		if err := ValidatePassword(weak); err == nil {
			t.Errorf("expected weak password %q to fail", weak)
		}
	}
}
