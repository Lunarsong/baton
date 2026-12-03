package registry

import (
	"encoding/json"
	"reflect"

	"baton/internal/problem"
)

// A batch operation (Spec.Batch; slice 2b plan, ruling 2; ruling R45) runs
// each of its items through another operation, the item operation, as its
// own command. Its input names the items; core runs them and answers with
// a BatchReply.

// MaxBatchItems is the most items a batch holds (ruling R46).
const MaxBatchItems = 50

// BatchItemsLimit is the most items a batch may declare (Spec.BatchMax):
// ticket.transition_many's 200.
const BatchItemsLimit = 200

// Items is the most items the batch holds: its BatchMax, or MaxBatchItems.
func (s *Spec) Items() int {
	if s.BatchMax > 0 {
		return s.BatchMax
	}
	return MaxBatchItems
}

// BatchItemKeySep joins a batch's idempotency key and an item's index into
// the item's own key (ruling R45): "ui-b1#0", "ui-b1#1" and so on. A key a
// caller sends never contains it, so an item's key never collides with one.
const BatchItemKeySep = "#"

// BatchInput is implemented by a batch operation's input (a pointer to it):
// its items, in order, each a pointer to the item operation's input type.
type BatchInput interface {
	BatchItems() []BatchItem
}

// BatchItem is one item of a batch: the key that names its object to the
// caller (a decision's PA-D7), which its result repeats, and the item
// operation's input, a pointer to that operation's input type, without an
// idempotency key: core sets the item's own.
type BatchItem struct {
	Key string
	In  any
}

// BatchResult is one item's result in a batch's reply (ruling R45): its
// index in the request, the key that names its object, the status it
// would have answered alone, and either its acknowledgement (a success,
// the item operation's reply body as that operation answers it, a replay
// included) or its RFC 9457 problem.
type BatchResult struct {
	Index   int              `json:"index"`
	Key     string           `json:"key"`
	Status  int              `json:"status"`
	Ack     json.RawMessage  `json:"ack,omitempty"`
	Problem *problem.Problem `json:"problem,omitempty"`
}

// BatchReply is a batch's reply: 200 with a result per item, in request
// order. A batch operation's declared output type describes it for the
// OpenAPI file and must have the same members (TestBatchReplyShape).
type BatchReply struct {
	Results []BatchResult `json:"results"`
}

var batchInputType = reflect.TypeFor[BatchInput]()

// implementsBatch reports whether a batch's input type, as a pointer,
// implements BatchInput.
func implementsBatch(in reflect.Type) bool {
	if in.Kind() != reflect.Pointer {
		in = reflect.PointerTo(in)
	}
	return in.Implements(batchInputType)
}
