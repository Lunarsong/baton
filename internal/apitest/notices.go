package apitest

import "bytes"

// noticesMember opens the notices member httpapi splices last into a reply
// to a session token.
var noticesMember = []byte(`,"notices":[`)

// OwnBytes is the reply's body less the notices member a reply to a
// session token carries last, within httpapi.NoticeBudget beside the
// operation's own budget (slice 3 plan, section 5), and that member's
// bytes. A reply with no such member is its whole body and 0.
func (r *Response) OwnBytes() (own []byte, notices int) {
	body := bytes.TrimRight(r.Body, " \n")
	i := bytes.LastIndex(body, noticesMember)
	if i < 0 || !bytes.HasSuffix(body, []byte("]}")) {
		return r.Body, 0
	}
	own = append(append([]byte{}, body[:i]...), '}')
	return own, len(body) - 1 - i
}
