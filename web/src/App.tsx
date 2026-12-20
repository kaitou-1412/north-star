import { useEffect, useState } from 'react'
import { api } from './api'
import { Layout } from './ui'
import Home from './pages/Home'
import Career from './pages/Career'
import Soon from './pages/Soon'
import Usage from './pages/Usage'

const routes: Record<string, string> = { '/': 'home', '/career': 'career', '/health': 'health', '/finances': 'finances', '/usage': 'usage' }

export default function App() {
  const [path, setPath] = useState(window.location.pathname)
  const [appName, setAppName] = useState('North Star')
  useEffect(() => {
    const onPop = () => setPath(window.location.pathname)
    window.addEventListener('popstate', onPop)
    api.meta().then((m) => setAppName(m.app_name)).catch(() => {})
    return () => window.removeEventListener('popstate', onPop)
  }, [])
  const active = routes[path] ?? 'home'
  return (
    <Layout active={active} appName={appName}>
      {active === 'home' && <Home />}
      {active === 'career' && <Career />}
      {active === 'health' && <Soon area="health" />}
      {active === 'finances' && <Soon area="finances" />}
      {active === 'usage' && <Usage />}
    </Layout>
  )
}
