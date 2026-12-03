import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import './theme.css'

// public/boot.js has set this browser's last look on <html> before the
// first paint; auth.session then applies the account's (session.tsx).

const root = document.getElementById('root')
if (!root) throw new Error('Baton: the page has no #root element')
createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
