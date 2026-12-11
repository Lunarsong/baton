// A value a proposal changes: what it is now struck, what it becomes
// underlined, word by word as a document's review marks them.
import { docDiff } from '../../lib/docDiff'
import { DocDiff } from '../docs/DocDiff'

export function Change({ was, now }: { was: string; now: string }) {
  return <DocDiff blocks={docDiff(was, now)} side="both" />
}
