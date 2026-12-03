package similar

import "baton/internal/core"

// Distinct writes not_duplicate_of's judgement as a distinct similar_pair
// row in the command, outside the hash (R429, R434): a is the ticket
// filed, b the ticket it names, with because when given, at the command's
// seq. Call it after the command's Emit.
func Distinct(c *core.Cmd, a, b, because string) error {
	var seq int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", c.WS).Scan(&seq); err != nil {
		return err
	}
	var bc any
	if because != "" {
		bc = because
	}
	return putPair(c, a, b, JudgedDistinct, bc, nil, seq)
}

func (Finder) Distinct(c *core.Cmd, a, b, because string) error { return Distinct(c, a, b, because) }
