// New ticket with no workspace chosen (R248): at All workspaces, for a
// person who has used none here, the button's New ticket and c ask first
// which workspace the ticket goes in, the one used last chosen, else the
// first; Continue opens New ticket there.

import { useState } from 'react'
import { Button } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { Select, type Option } from '../ui/Select'

export function ChooseWorkspace({ options, start, onChoose, onClose }: { options: Option[]; start?: string; onChoose: (ws: string) => void; onClose: () => void }) {
  const [ws, setWs] = useState(start ?? '')
  return (
    <Dialog
      title="New ticket"
      onClose={onClose}
      initialFocus="select[name=workspace]"
      testid="choose-workspace"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="choose-workspace" variant="primary" disabled={!ws} data-testid="choose-workspace-go">
            Continue
          </Button>
        </>
      }
    >
      <form id="choose-workspace" noValidate onSubmit={(e) => (e.preventDefault(), ws && onChoose(ws))}>
        <Select label="Workspace" name="workspace" value={ws} onChange={(e) => setWs(e.target.value)} options={options} hint="The workspace the ticket goes in." data-testid="choose-workspace-ws" />
      </form>
    </Dialog>
  )
}
