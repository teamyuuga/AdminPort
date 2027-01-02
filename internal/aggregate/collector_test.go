package aggregate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestObservationAllowsOnlyFixedActionsAndCampaignCodes(t *testing.T) {
	store := New(nil, "site", "project-open-draftly,project-demo-golocal")
	for _, tc := range []struct {
		name  string
		input observation
		valid bool
	}{
		{"pageview", observation{Kind: "pageview"}, true},
		{"campaign", observation{Kind: "pageview", Campaign: "0123456789abcdef01234567"}, true},
		{"person in campaign", observation{Kind: "pageview", Campaign: "recruiter@example.com"}, false},
		{"static click", observation{Kind: "click", Label: "project-open-draftly"}, true},
		{"arbitrary click", observation{Kind: "click", Label: "salary"}, false},
		{"campaign joined with click", observation{Kind: "click", Label: "project-open-draftly", Campaign: "0123456789abcdef01234567"}, false},
		{"event against old collector", observation{Kind: "heatmap"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := store.valid(tc.input); got != tc.valid {
				t.Fatalf("valid = %v, want %v", got, tc.valid)
			}
		})
	}
}

func TestDecodeRejectsVisitorIdentifiers(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/v2/count", strings.NewReader(`{"kind":"pageview","visitor":"persistent-id"}`))
	var event observation
	if decode(httptest.NewRecorder(), r, &event) {
		t.Fatal("accepted visitor identifier")
	}
}

func TestCampaignLabelStaysSeparateFromURLCode(t *testing.T) {
	good := campaignInput{Label: "Example Company", Source: "linkedin", Medium: "dm"}
	if !good.valid() {
		t.Fatal("valid campaign rejected")
	}
	bad := good
	bad.Source = "linkedin?email=private"
	if bad.valid() {
		t.Fatal("accepted arbitrary source")
	}
}
