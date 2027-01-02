package analytics

import (
	"testing"
	"time"
)

func TestCollectionBatchValidation(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	const session = "00000000-0000-4000-8000-000000000001"
	const visitor = "00000000-0000-4000-8000-000000000002"
	const eventID = "00000000-0000-4000-8000-000000000003"
	pageView := event{ID: eventID, Name: "page_view", Path: "/work", At: now}
	withEvent := func(name, path, tag string, at time.Time) batch {
		return batch{Session: session, Events: []event{{ID: eventID, Name: name, Path: path, Label: tag, At: at}}}
	}
	for _, test := range []struct {
		name  string
		input batch
		valid bool
	}{
		{"session only", batch{Session: session, Events: []event{pageView}}, true},
		{"consented visitor", batch{Session: session, Visitor: visitor, Consent: true, Events: []event{pageView}}, true},
		{"visitor without consent", batch{Session: session, Visitor: visitor, Events: []event{pageView}}, false},
		{"withdrawal", batch{Visitor: visitor, Withdraw: true}, true},
		{"withdrawal with event", batch{Visitor: visitor, Withdraw: true, Events: []event{pageView}}, false},
		{"interaction", withEvent("interaction", "/work", "project-open", now), true},
		{"query in path", withEvent("page_view", "/work?search=private", "", now), false},
		{"fragment in path", withEvent("page_view", "/work#private", "", now), false},
		{"arbitrary event name", withEvent("search", "/work", "", now), false},
		{"batch too old", withEvent("page_view", "/work", "", now.Add(-31*time.Minute)), false},
		{"event from the future", withEvent("page_view", "/work", "", now.Add(2*time.Minute)), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.input.valid(now); got != test.valid {
				t.Fatalf("batch.valid() = %t, want %t", got, test.valid)
			}
		})
	}
}

func TestObservationBounds(t *testing.T) {
	for _, test := range []struct {
		name  string
		event event
		valid bool
	}{
		{"last heatmap cell", event{Name: "heatmap", Label: "click", Zone: "projects", Layout: "wide", X: 11, Y: 11}, true},
		{"cell past grid", event{Name: "heatmap", Label: "click", Zone: "projects", Layout: "wide", X: 12}, false},
		{"scroll with horizontal coordinate", event{Name: "heatmap", Label: "scroll", Zone: "page", Layout: "compact", X: 1}, false},
		{"rounded timing", event{Name: "diagnostic", Label: "navigation", Value: 1_350}, true},
		{"unrounded timing", event{Name: "diagnostic", Label: "navigation", Value: 1_351}, false},
		{"overlong timing", event{Name: "diagnostic", Label: "navigation", Value: 60_050}, false},
		{"error category only", event{Name: "diagnostic", Label: "script-error"}, true},
		{"unsanitized error label", event{Name: "diagnostic", Label: "script-error: private message"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.event.validObservation(); got != test.valid {
				t.Fatalf("validObservation() = %t, want %t", got, test.valid)
			}
		})
	}
}
