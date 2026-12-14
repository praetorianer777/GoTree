import { QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router'
import '@fontsource-variable/inter'
import '@fontsource-variable/fraunces'
import { App } from './App'
import './i18n'
import './index.css'
import { createQueryClient } from './lib/queryClient'
import { startServiceWorker } from './lib/swUpdate'

const queryClient = createQueryClient()

// A new version waits until the user chooses to reload; see UpdateNotice.
startServiceWorker()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
)
