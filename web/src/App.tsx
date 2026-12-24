import { useEffect, useState } from 'react'
import { api } from './api'
import { Layout } from './ui'
import Home from './pages/Home'
import Career from './pages/Career'
import AI from './pages/AI'
import Soon from './pages/Soon'
import Usage from './pages/Usage'
import Projects, { ProjectPage } from './pages/Projects'

const routes: Record<string, string> = {
  '/': 'home', '/career': 'career', '/ai': 'ai', '/health': 'health', '/finances': 'finances', '/usage': 'usage',
  '/projects': 'projects',
}

export default function App() {
  const [path, setPath] = useState(window.location.pathname)
  const [appName, setAppName] = useState('North Star')
  useEffect(() => {
    const onPop = () => setPath(window.location.pathname)
    window.addEventListener('popstate', onPop)
    api.meta().then((m) => setAppName(m.app_name)).catch(() => {})
    return () => window.removeEventListener('popstate', onPop)
  }, [])
  const projectKey = path.startsWith('/projects/') ? decodeURIComponent(path.slice('/projects/'.length)) : ''
  const active = projectKey ? 'projects' : routes[path] ?? 'home'
  return (
    <Layout active={active} appName={appName}>
      {active === 'home' && <Home />}
      {active === 'career' && <Career />}
      {active === 'ai' && <AI />}
      {active === 'health' && <Soon area="health" />}
      {active === 'finances' && <Soon area="finances" />}
      {active === 'usage' && <Usage />}
      {active === 'projects' && (projectKey ? <ProjectPage key={projectKey} projectKey={projectKey} /> : <Projects />)}
    </Layout>
  )
}
