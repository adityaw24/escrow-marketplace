package payout

import (
	"context"
	"encoding/json"
	"sync"
)

// Channel is a destination sellers can withdraw to.
type Channel struct {
	Code     string `json:"code"` // Xendit channel code
	Name     string `json:"name"`
	Category string `json:"category"` // BANK or EWALLET
	Min      int64  `json:"min"`
	Max      int64  `json:"max"`
}

// Channels are the destinations offered in the UI, with Xendit's limits
// (GET /payouts_channels?currency=IDR). The service's minimum payout also applies.
var Channels = []Channel{
	{"ID_BCA", "BCA", "BANK", 1, 999_999_999_999},
	{"ID_BNI", "BNI", "BANK", 1, 999_999_999_999},
	{"ID_BRI", "BRI", "BANK", 1, 999_999_999_999},
	{"ID_MANDIRI", "Mandiri", "BANK", 1, 999_999_999_999},
	{"ID_PERMATA", "Permata", "BANK", 1, 999_999_999_999},
	{"ID_CIMB", "CIMB Niaga", "BANK", 10_000, 999_999_999_999},
	{"ID_BSI", "Bank Syariah Indonesia", "BANK", 10_000, 999_999_999_999},
	{"ID_JAGO", "Bank Jago", "BANK", 10_000, 999_999_999_999},
	{"ID_SEABANK", "SeaBank", "BANK", 10_000, 999_999_999_999},
	{"ID_DANA", "DANA", "EWALLET", 1, 10_000_000},
	{"ID_OVO", "OVO", "EWALLET", 1, 10_000_000},
	{"ID_GOPAY", "GoPay", "EWALLET", 10_000, 10_000_000},
	{"ID_SHOPEEPAY", "ShopeePay", "EWALLET", 8_000, 10_000_000},
	{"ID_LINKAJA", "LinkAja", "EWALLET", 1, 10_000_000},
}

func findChannel(code string) (Channel, bool) {
	for _, c := range Channels {
		if c.Code == code {
			return c, true
		}
	}
	return Channel{}, false
}

// Simulator succeeds every payout at once. It stands in for Xendit in
// development when no payout key is configured.
type Simulator struct {
	mu   sync.Mutex
	byID map[string]Transfer
}

func NewSimulator() *Simulator { return &Simulator{byID: map[string]Transfer{}} }

func (s *Simulator) Name() string { return "simulator" }

func (s *Simulator) CreatePayout(_ context.Context, req Request) (Transfer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.byID {
		if t.ReferenceID == req.ReferenceID {
			return t, nil
		}
	}
	t := Transfer{ID: "sim_" + req.ReferenceID, ReferenceID: req.ReferenceID, Status: "SUCCEEDED", Amount: req.Amount}
	t.Raw, _ = json.Marshal(map[string]any{"id": t.ID, "status": t.Status, "simulated": true})
	s.byID[t.ID] = t
	return t, nil
}

func (s *Simulator) GetPayout(_ context.Context, id string) (Transfer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.byID[id]
	if !ok {
		return Transfer{}, ErrNoSuchPayout
	}
	return t, nil
}

func (s *Simulator) FindPayout(_ context.Context, referenceID string) (*Transfer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.byID {
		if t.ReferenceID == referenceID {
			return &t, nil
		}
	}
	return nil, nil
}
