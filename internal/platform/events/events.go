// Package events defines the event contract shared by producers and consumers (the "published language").
//
// Every message on a crm.* topic is a JSON Envelope (CloudEvents-inspired). The Kafka record key is the aggregate id
// (Subject) so all events for one deal/lead/account land on one partition and are consumed in order.
// Schema evolution rule: only ADD optional fields; consumers must ignore unknown fields and unknown event types.
package events

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	TopicAccounts = "crm.accounts"
	TopicLeads    = "crm.leads"
	TopicDeals    = "crm.deals"
	TopicDLQ      = "crm.dlq"
)

const (
	TypeAccountCreated   = "account.created"
	TypeLeadCreated      = "lead.created"
	TypeLeadScored       = "lead.scored"
	TypeDealCreated      = "deal.created"
	TypeDealStageChanged = "deal.stage_changed"
)

type Envelope struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Source   string          `json:"source"`
	Time     time.Time       `json:"time"`
	TenantID string          `json:"tenant_id"`
	Subject  string          `json:"subject"`
	Data     json.RawMessage `json:"data"`
}

func New(source, typ, tenantID, subject string, data any) (Envelope, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{ID: uuid.NewString(), Type: typ, Source: source, Time: time.Now().UTC(), TenantID: tenantID, Subject: subject, Data: raw}, nil
}

var ErrInvalid = errors.New("invalid event envelope")

// Decode parses and validates an envelope. Errors wrap ErrInvalid (a permanent failure: retrying cannot help).
func Decode(b []byte) (Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(b, &e); err != nil {
		return e, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if e.ID == "" || e.Type == "" || e.TenantID == "" || e.Subject == "" {
		return e, fmt.Errorf("%w: missing id/type/tenant_id/subject", ErrInvalid)
	}
	return e, nil
}

type AccountCreated struct {
	AccountID string `json:"account_id"`
	Name      string `json:"name"`
	Industry  string `json:"industry"`
}

type LeadCreated struct {
	LeadID  string `json:"lead_id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Company string `json:"company"`
	Source  string `json:"source"`
}

type LeadScored struct {
	LeadID string `json:"lead_id"`
	Score  int    `json:"score"`
	Status string `json:"status"`
}

type DealCreated struct {
	DealID      string `json:"deal_id"`
	AccountID   string `json:"account_id"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

type DealStageChanged struct {
	DealID      string `json:"deal_id"`
	AccountID   string `json:"account_id"`
	Name        string `json:"name"`
	AmountCents int64  `json:"amount_cents"`
	From        string `json:"from"`
	To          string `json:"to"`
}
