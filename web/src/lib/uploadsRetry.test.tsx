// @vitest-environment jsdom
// Try again on an upload sends its first idempotency key: an upload stored
// after a proxy gave up on the answer is then answered, not attached twice.
// Each file has a key of its own.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { expect, it, vi } from 'vitest'
import { ApiError, toProblem } from '../api/client'
import { uploadAttachment } from '../api/upload'
import { canRetry, useUploads, type Uploads } from './uploads'

vi.mock('../api/upload', () => ({ uploadAttachment: vi.fn() }))
const upload = vi.mocked(uploadAttachment)

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

it('sends the same idempotency key when an upload is tried again', async () => {
  const late = toProblem('<html>A timeout occurred</html>', new Response(null, { status: 524 }))
  expect(canRetry(late)).toBe(true)
  upload.mockRejectedValue(new ApiError(late))
  let ups!: Uploads
  function Harness() {
    ups = useUploads('PA-9')
    return null
  }
  const root = createRoot(document.createElement('div'))
  act(() => root.render(<Harness />))
  const log = () => new File(['a build log\n'], 'build.log', { type: 'text/plain' })
  const add = async () => {
    let key: string | undefined
    await act(async () => {
      key = await ups.add(log(), { source: 'pick' })
    })
    return key!
  }
  const first = await add()
  await act(async () => ups.retry(first))
  await add()
  const keys = upload.mock.calls.map(([r]) => r.idempotencyKey)
  expect(keys).toHaveLength(3)
  expect(keys[0]).toMatch(/^web:[0-9A-Z]{26}$/)
  expect(keys[1]).toBe(keys[0])
  expect(keys[2]).not.toBe(keys[0])
  act(() => root.unmount())
})
