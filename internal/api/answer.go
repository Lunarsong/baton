package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// AnswerCommand is the command that sends body as the answer to the open
// question target on the ticket key; tag ends its idempotency key. read is
// the entry whose words of it the reader has, target or its correction, ""
// when that is not known or the server does not take it (TakesAsRead): the
// command names it in as_read (BAT-326). With no body, for the reader to
// write, the server refuses the command as it stands (422
// required_fields_missing).
func AnswerCommand(key, target, read, body, tag string) string {
	fields := map[string]any{"target": target}
	if read != "" {
		fields["as_read"] = read
	}
	return fmt.Sprintf("baton call entry.append key=%s --body '%s'", key, QuotedJSON(map[string]any{"type": EntryAnswer,
		"fields": fields, "body": body, "idempotency_key": key + ":answer:" + target + tag}))
}

// AnswerWith is how the open questions that a reply lists are answered, said
// once for them all in its answer_with: the operation, its type, its target,
// which a row has as id, and the entry whose words the row has.
func AnswerWith(id string) string {
	return "entry.append type=answer fields.target=<" + id + "> fields.as_read=<correction, else " + id + ">"
}

// TakesAsRead is whether the server whose answer_with says with takes
// as_read: one whose does not refuses each answer that names it.
func TakesAsRead(with string) bool { return strings.Contains(with, "fields.as_read") }

// ResultCommand is the command that sends the result the open waits named
// wait for, on the ticket key, and closes them with it (BAT-49). It has no
// body, for the reader to write, so the server refuses it as it stands, as
// AnswerCommand's.
func ResultCommand(key string, waits []string) string {
	return fmt.Sprintf("baton call entry.append key=%s --body '%s'", key, QuotedJSON(map[string]any{"type": EntryNote,
		"body": "", "satisfies": waits, "idempotency_key": key + ":result:" + strings.Join(waits, ":")}))
}

// CloseWaitCommand is the command that closes the open wait id, at version,
// on the ticket key, naming the entry that is its result.
func CloseWaitCommand(key, id string, version int64, entry string) string {
	return fmt.Sprintf("baton call wait.close key=%s id=%s --body '%s'", key, id,
		QuotedJSON(map[string]any{"expected_version": version, "reason": "Its result is entry " + entry}))
}

// loopReason is why a wait of a loop ends, for the commands below.
const loopReason = "It is part of a loop of tickets that wait on each other for ever"

// WithdrawWaitCommand is the command by which whoever added the open wait id
// on the ticket key withdraws it, to end a loop of waits (wait_loop).
func WithdrawWaitCommand(key, id string) string {
	return fmt.Sprintf("baton call wait.withdraw key=%s id=%s --body '%s'", key, id,
		QuotedJSON(map[string]any{"reason": loopReason, "idempotency_key": key + ":withdraw:" + id}))
}

// CancelWaitCommand is the command that cancels the open wait id, at
// version, on the ticket key, to end a loop of waits (wait_loop).
func CancelWaitCommand(key, id string, version int64) string {
	return fmt.Sprintf("baton call wait.cancel key=%s id=%s --body '%s'", key, id,
		QuotedJSON(map[string]any{"expected_version": version, "reason": loopReason}))
}

// QuotedJSON is v as one line of JSON to send in single quotes: an
// apostrophe goes as \u0027, which JSON reads as one and no shell quote
// ends at.
func QuotedJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.ReplaceAll(strings.TrimSpace(b.String()), "'", `\u0027`)
}

// ResumeCommand is the command by which an agent's session takes on, at
// version, the live claim on the ticket key that another session of its
// own connection holds.
func ResumeCommand(key, claim string, version int64) string {
	return fmt.Sprintf("baton call claim.takeover key=%s --body '%s'", key, QuotedJSON(map[string]any{"expected_claim_id": claim,
		"expected_claim_version": version, "resume": true, "reason": "Resumed by my next session.",
		"idempotency_key": fmt.Sprintf("%s:resume:%s:%d", key, claim, version)}))
}
