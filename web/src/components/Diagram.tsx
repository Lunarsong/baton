// A mermaid block in the house Markdown (BAT-148), drawn as a diagram by
// the lazy chunk DiagramView, which loads only when a page has one. Until
// it has loaded the block is the code block it always was; if it can't
// load or draw, the block stays text with a short note, never an error.
import { Component, lazy, Suspense, type ReactNode } from 'react'
import md from './Markdown.module.css'

const DiagramView = lazy(() => import('./DiagramView'))

class Fallback extends Component<{ children: ReactNode; source: string }, { failed: boolean }> {
  override state = { failed: false }
  static getDerivedStateFromError() {
    return { failed: true }
  }
  override render() {
    if (!this.state.failed) return this.props.children
    return (
      <div data-testid="diagram-as-text">
        <pre>
          <code>{this.props.source}</code>
        </pre>
        <p className={md.diagramNote} data-testid="diagram-note">
          Shown as text: the diagram could not be drawn
        </p>
      </div>
    )
  }
}

export function Diagram({ source }: { source: string }) {
  return (
    <Fallback source={source}>
      <Suspense
        fallback={
          <pre>
            <code>{source}</code>
          </pre>
        }
      >
        <DiagramView source={source} />
      </Suspense>
    </Fallback>
  )
}
