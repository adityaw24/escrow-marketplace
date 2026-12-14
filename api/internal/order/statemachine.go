// Package order handles orders and the rules for how their status may change.
package order

import "errors"

type Status string

const (
	StatusPendingPayment Status = "pending_payment"
	StatusPaid           Status = "paid"
	StatusInProgress     Status = "in_progress"
	StatusDelivered      Status = "delivered"
	StatusCompleted      Status = "completed"
	StatusCancelled      Status = "cancelled"
)

// Party is who performs an action, relative to the order.
type Party string

const (
	PartyBuyer  Party = "buyer"
	PartySeller Party = "seller"
	PartySystem Party = "system" // payment webhooks and background jobs
)

type Action string

const (
	ActionPay             Action = "pay"
	ActionCancel          Action = "cancel"
	ActionExpire          Action = "expire"
	ActionStart           Action = "start"
	ActionDeliver         Action = "deliver"
	ActionRequestRevision Action = "request_revision"
	ActionAccept          Action = "accept"
	ActionAutoAccept      Action = "auto_accept"
)

var (
	ErrUnknownAction     = errors.New("unknown action")
	ErrNotAllowed        = errors.New("you are not allowed to perform this action on this order")
	ErrInvalidTransition = errors.New("this action is not possible in the order's current status")
)

type rule struct {
	from      Status
	to        Status
	by        Party
	needsNote bool
}

// rules is the whole state machine. Every status change in the system goes through it.
//
//	pending_payment --pay--> paid --start--> in_progress --deliver--> delivered --accept/auto_accept--> completed
//	      |                                      ^                        |
//	      +--cancel/expire--> cancelled          +----request_revision----+
//
// expire and auto_accept are run by a background job when the buyer does not act in time.
var rules = map[Action]rule{
	ActionPay:             {from: StatusPendingPayment, to: StatusPaid, by: PartySystem},
	ActionCancel:          {from: StatusPendingPayment, to: StatusCancelled, by: PartyBuyer},
	ActionExpire:          {from: StatusPendingPayment, to: StatusCancelled, by: PartySystem},
	ActionStart:           {from: StatusPaid, to: StatusInProgress, by: PartySeller},
	ActionDeliver:         {from: StatusInProgress, to: StatusDelivered, by: PartySeller, needsNote: true},
	ActionRequestRevision: {from: StatusDelivered, to: StatusInProgress, by: PartyBuyer, needsNote: true},
	ActionAccept:          {from: StatusDelivered, to: StatusCompleted, by: PartyBuyer},
	ActionAutoAccept:      {from: StatusDelivered, to: StatusCompleted, by: PartySystem},
}

// actionOrder keeps AvailableActions output stable for the UI.
var actionOrder = []Action{
	ActionPay, ActionStart, ActionDeliver, ActionAccept, ActionRequestRevision, ActionCancel, ActionExpire, ActionAutoAccept,
}

// Next returns the status after party performs action on an order in status current.
func Next(current Status, action Action, party Party) (Status, error) {
	r, ok := rules[action]
	if !ok {
		return "", ErrUnknownAction
	}
	if r.by != party {
		return "", ErrNotAllowed
	}
	if r.from != current {
		return "", ErrInvalidTransition
	}
	return r.to, nil
}

// NeedsNote reports whether the action must come with an explanation,
// such as what was delivered or what needs to change.
func NeedsNote(action Action) bool {
	return rules[action].needsNote
}

// AvailableActions lists what party can do right now.
func AvailableActions(current Status, party Party) []Action {
	out := []Action{}
	for _, a := range actionOrder {
		if r := rules[a]; r.by == party && r.from == current {
			out = append(out, a)
		}
	}
	return out
}
