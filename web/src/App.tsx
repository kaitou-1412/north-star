import { useEffect, useState } from 'react'
import { api } from './api'
import { Layout } from './ui'
import Home from './pages/Home'
import Career from './pages/Career'
import Prep from './pages/Prep'
import AI from './pages/AI'
import Soon from './pages/Soon'
import Usage from './pages/Usage'
import Projects, { ProjectPage } from './pages/Projects'
import AboutMe from './pages/AboutMe'

const routes: Record<string, string> = {
  '/': 'home', '/career': 'career', '/prep': 'prep', '/ai': 'ai', '/health': 'health', '/finances': 'finances', '/usage': 'usage',
  '/projects': 'projects', '/about': 'about',
}

export default function App() {
  const [path, setPath] = useState(window.location.pathname)
  const [appName, setAppName] = useState('North Star')
  const [aiSoon, setAiSoon] = useState(true)
  useEffect(() => {
    const onPop = () => setPath(window.location.pathname)
    window.addEventListener('popstate', onPop)
    api.meta().then((m) => setAppName(m.app_name)).catch(() => {})
    return () => window.removeEventListener('popstate', onPop)
  }, [])
  useEffect(() => {
    // The AI path shows Soon until its first course (or any item) is started.
    api.ai().then((a) => setAiSoon(!a.items.some((i) => i.status === 'learning' || (i.kind === 'course' && i.status !== 'planned')))).catch(() => {})
  }, [path])
  const projectKey = path.startsWith('/projects/') ? decodeURIComponent(path.slice('/projects/'.length)) : ''
  const active = projectKey ? 'projects' : routes[path] ?? 'home'
  return (
    <Layout active={active} appName={appName} aiSoon={aiSoon}>
      {active === 'home' && <Home />}
      {active === 'career' && <Career />}
      {active === 'prep' && <Prep />}
      {active === 'ai' && <AI />}
      {active === 'health' && <Soon area="health" />}
      {active === 'finances' && <Soon area="finances" />}
      {active === 'usage' && <Usage />}
      {active === 'projects' && (projectKey ? <ProjectPage key={projectKey} projectKey={projectKey} /> : <Projects />)}
      {active === 'about' && <AboutMe />}
    </Layout>
  )
}
