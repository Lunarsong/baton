// Said by an editor whose text was redacted while it was open
// (lib/redacted redactedUnder), beside its Save: what the person typed is
// theirs, and may hold the words that were taken out.
import { Alert } from '../ui/Alert'

export function RedactedUnder({ told }: { told: boolean }) {
  if (!told) return null
  return (
    <Alert tone="warning" role="alert" testid="redacted-under">
      Words here were redacted while you wrote. Your text is kept and may still hold them: take them out before you save.
    </Alert>
  )
}
