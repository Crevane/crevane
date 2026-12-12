package events

import (
	"errors"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	e, err := New("pipeline", TypeDealCreated, "tenant-1", "deal-1", DealCreated{DealID: "deal-1", AmountCents: 500})
	if err != nil {
		t.Fatal(err)
	}
	if e.ID == "" || e.Time.IsZero() {
		t.Fatal("id and time must be set")
	}
}

func TestDecodeRejectsInvalid(t *testing.T) {
	for name, in := range map[string]string{
		"not json":       `{`,
		"missing id":     `{"type":"x","tenant_id":"t","subject":"s"}`,
		"missing tenant": `{"id":"1","type":"x","subject":"s"}`,
		"empty":          ``,
	} {
		if _, err := Decode([]byte(in)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: expected ErrInvalid, got %v", name, err)
		}
	}
}

func TestDecodeIgnoresUnknownFields(t *testing.T) {
	in := `{"id":"1","type":"future.type","tenant_id":"t","subject":"s","data":{},"added_later":true}`
	if _, err := Decode([]byte(in)); err != nil {
		t.Fatalf("forward compatibility broken: %v", err)
	}
}
