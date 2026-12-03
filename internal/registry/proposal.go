package registry

import "reflect"

// A proposable operation (Spec.Proposable; follow-up plan, section 2 and
// ruling 5) is an admin operation an agent may propose and a human then
// approves by sending the operation itself with the proposal's key and
// the body exactly as proposed.

// ProposalInput is implemented by a proposable operation's input (a
// pointer to it). core.ProposalInput is the same interface: core imports
// registry, so registry states the method set it checks in Validate.
type ProposalInput interface {
	// ProposalKey is the "proposal" member the body carries ("PA-P7"), or
	// "" when the call is not an approval.
	ProposalKey() string
	// ProposalBody is the body without its proposal and idempotency_key
	// members, which the proposal's hash covers (expected_version stays
	// in, so an approval of a moved object applies nothing).
	ProposalBody() any
}

var proposalInputType = reflect.TypeFor[ProposalInput]()

// implementsProposal reports whether an input type, as a pointer,
// implements ProposalInput.
func implementsProposal(in reflect.Type) bool {
	if in.Kind() != reflect.Pointer {
		in = reflect.PointerTo(in)
	}
	return in.Implements(proposalInputType)
}

// proposalCodes are the refusals a proposable operation adds to its own
// (follow-up plan, section 2): an approval whose body is not the one
// proposed, of a proposal no longer open, or naming none.
var proposalCodes = []string{"proposal_mismatch", "request_closed", "invalid_reference"}

// ProposalEvent is the event an approval records beside the operation's
// own, in the same command.
const ProposalEvent = "proposal.approved"
