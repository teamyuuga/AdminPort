package sites

import "testing"

func TestOrigin(t *testing.T) {
	for _, s := range []string{"https://*.example.org", "http://example.org", "https://a.example:0", "https://a.example:70000", "https://example.org/path", "https://user@example.org", "https://example.org?x", "https://example.org#", "https://a..example", "https://127.0.0.1", "https://example.org/%2F"} {
		if normalize(s) != "" {
			t.Errorf("accepted %q", s)
		}
	}
	if normalize(" HTTPS://WWW.Example.org:443/ ") != "https://www.example.org" || normalize("https://a.example:8443") != "https://a.example:8443" {
		t.Fatal("origin normalization")
	}
}
func TestSettings(t *testing.T) {
	s := Site{Name: "Demo", Origins: []string{"https://a.example"}, VisitorDays: 180, EventDays: 180, SessionDays: 365}
	if s.validate(true) != "" || s.Mode != "disabled" {
		t.Fatal("unsafe default")
	}
	s.Mode = "consent"
	if s.validate(true) == "" || s.validate(false) != "" {
		t.Fatal("mode transition")
	}
	s.SessionDays = 90
	if s.validate(false) != "invalid_retention" {
		t.Fatal("event window")
	}
	s.SessionDays = 365
	s.Origins = append(s.Origins, "https://a.example:443")
	if s.validate(false) != "invalid_origins" {
		t.Fatal("duplicate")
	}
}
