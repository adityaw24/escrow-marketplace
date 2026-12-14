package order

import (
	"errors"
	"slices"
	"testing"
)

var allStatuses = []Status{
	StatusPendingPayment, StatusPaid, StatusInProgress, StatusDelivered, StatusCompleted, StatusCancelled,
}

var allParties = []Party{PartyBuyer, PartySeller, PartySystem}

func TestHappyPath(t *testing.T) {
	steps := []struct {
		action Action
		party  Party
		want   Status
	}{
		{ActionPay, PartySystem, StatusPaid},
		{ActionStart, PartySeller, StatusInProgress},
		{ActionDeliver, PartySeller, StatusDelivered},
		{ActionRequestRevision, PartyBuyer, StatusInProgress},
		{ActionDeliver, PartySeller, StatusDelivered},
		{ActionAccept, PartyBuyer, StatusCompleted},
	}
	status := StatusPendingPayment
	for _, s := range steps {
		next, err := Next(status, s.action, s.party)
		if err != nil || next != s.want {
			t.Fatalf("%s by %s from %s: got %q, %v; want %q", s.action, s.party, status, next, err, s.want)
		}
		status = next
	}
}

// Every (status, action, party) combination is either exactly one rule or an error.
func TestExhaustiveTransitions(t *testing.T) {
	for _, status := range allStatuses {
		for action, r := range rules {
			for _, party := range allParties {
				next, err := Next(status, action, party)
				switch {
				case party != r.by:
					if !errors.Is(err, ErrNotAllowed) {
						t.Errorf("%s by %s from %s: want ErrNotAllowed, got %q, %v", action, party, status, next, err)
					}
				case status != r.from:
					if !errors.Is(err, ErrInvalidTransition) {
						t.Errorf("%s by %s from %s: want ErrInvalidTransition, got %q, %v", action, party, status, next, err)
					}
				default:
					if err != nil || next != r.to {
						t.Errorf("%s by %s from %s: want %q, got %q, %v", action, party, status, r.to, next, err)
					}
				}
			}
		}
	}
}

func TestTerminalStatesHaveNoActions(t *testing.T) {
	for _, status := range []Status{StatusCompleted, StatusCancelled} {
		for _, party := range allParties {
			if got := AvailableActions(status, party); len(got) != 0 {
				t.Errorf("%s/%s: expected no actions, got %v", status, party, got)
			}
		}
	}
}

func TestAvailableActions(t *testing.T) {
	cases := []struct {
		status Status
		party  Party
		want   []Action
	}{
		{StatusPendingPayment, PartyBuyer, []Action{ActionCancel}},
		{StatusPendingPayment, PartySeller, []Action{}},
		{StatusPendingPayment, PartySystem, []Action{ActionPay, ActionExpire}},
		{StatusPaid, PartySeller, []Action{ActionStart}},
		{StatusDelivered, PartyBuyer, []Action{ActionAccept, ActionRequestRevision}},
	}
	for _, c := range cases {
		if got := AvailableActions(c.status, c.party); !slices.Equal(got, c.want) {
			t.Errorf("%s/%s: got %v, want %v", c.status, c.party, got, c.want)
		}
	}
}

func TestUnknownAction(t *testing.T) {
	if _, err := Next(StatusPaid, "refund_everything", PartyBuyer); !errors.Is(err, ErrUnknownAction) {
		t.Fatalf("want ErrUnknownAction, got %v", err)
	}
}

func TestEveryActionIsListed(t *testing.T) {
	for a := range rules {
		if !slices.Contains(actionOrder, a) {
			t.Errorf("action %q is missing from actionOrder", a)
		}
	}
}
