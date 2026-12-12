package main

import (
	"testing"

	"github.com/crevane/crevane/internal/platform/events"
)

func env(t *testing.T, typ string, data any) events.Envelope {
	t.Helper()
	e, err := events.New("test", typ, "tenant", "subj", data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestDescribe(t *testing.T) {
	cases := []struct {
		name       string
		e          events.Envelope
		wantNotify bool
		wantTitle  string
	}{
		{"account created", env(t, events.TypeAccountCreated, events.AccountCreated{Name: "Acme"}), false, "New account"},
		{"lead created notifies", env(t, events.TypeLeadCreated, events.LeadCreated{Name: "A", Company: "B", Source: "web"}), true, "New lead"},
		{"hot lead notifies", env(t, events.TypeLeadScored, events.LeadScored{Score: 91}), true, "Lead scored"},
		{"cold lead silent", env(t, events.TypeLeadScored, events.LeadScored{Score: 20}), false, "Lead scored"},
		{"deal won notifies", env(t, events.TypeDealStageChanged, events.DealStageChanged{From: "negotiation", To: "won"}), true, "Deal moved"},
		{"deal progress silent", env(t, events.TypeDealStageChanged, events.DealStageChanged{From: "proposal", To: "negotiation"}), false, "Deal moved"},
		{"unknown type ignored", env(t, "something.new", struct{}{}), false, ""},
	}
	for _, tc := range cases {
		title, _, notify, err := describe(tc.e)
		if err != nil || title != tc.wantTitle || notify != tc.wantNotify {
			t.Errorf("%s: title=%q notify=%v err=%v", tc.name, title, notify, err)
		}
	}
}

func TestDescribeMalformedDataIsError(t *testing.T) {
	e := env(t, events.TypeDealCreated, struct{}{})
	e.Data = []byte(`"not an object"`)
	if _, _, _, err := describe(e); err == nil {
		t.Fatal("expected decode error for malformed payload")
	}
}

func TestBoundedTypeCapsCardinality(t *testing.T) {
	if boundedType("attacker-"+"random") != "other" || boundedType(events.TypeDealCreated) != events.TypeDealCreated {
		t.Fatal("metric label must be bounded")
	}
}
