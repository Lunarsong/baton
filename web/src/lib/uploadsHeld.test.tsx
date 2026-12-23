// @vitest-environment jsdom
// The pictures of an answer that waits out its undo window stay as its card
// goes (BAT-217): the Send still has them, and the card that takes its words
// up again has them too. A form left unsent withdraws its own.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { useUploads, type Upload } from './uploads'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
afterEach(() => void vi.restoreAllMocks())
const stored = { key: 'up1', ticket: 'PA-1', name: 'a.png', size: 1, type: 'image/png', state: 'stored', progress: 1, alt: 'A', picture: true, ack: { id: 'at_1' } } as unknown as Upload

function form(keep: boolean) {
  const post = vi.spyOn(api, 'POST').mockResolvedValue({ data: {}, response: new Response() } as never)
  let up!: ReturnType<typeof useUploads>
  function Form({ keep: k }: { keep: boolean }) {
    up = useUploads('PA-1', { start: [stored], keep: k })
    return null
  }
  const root = createRoot(document.createElement('div'))
  const draw = (k: boolean) => act(async () => root.render(<Form keep={k} />))
  return { post, up: () => up.uploads, draw, open: () => draw(keep), leave: () => act(async () => root.unmount()) }
}

it('a held Send’s pictures are not withdrawn as its card goes', async () => {
  const f = form(true)
  await f.open()
  expect(f.up()).toEqual([stored])
  await f.leave()
  expect(f.post).not.toHaveBeenCalled()
})

it('undone on its card and left unsent, they are withdrawn', async () => {
  const f = form(true)
  await f.open()
  await f.draw(false)
  await f.leave()
  expect(f.post).toHaveBeenCalledTimes(1)
})
