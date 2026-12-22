import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import './index.css'

async function start() {
  // "npm run mock" shows the interface in a normal browser with invented data.
  if (import.meta.env.MODE === 'mock') (await import('./mock/install')).install()
  const root = document.getElementById('root')
  if (!root) throw new Error('no root element')
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}

void start()
