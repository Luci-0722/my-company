import React from 'react';
import { createRoot } from 'react-dom/client';
import App from './App';
import { OfficialHomepage } from './components/OfficialHomepage';
import './styles.css';

function Root() {
  const [hash, setHash] = React.useState(() => window.location.hash);

  React.useEffect(() => {
    const handleHashChange = () => setHash(window.location.hash);
    window.addEventListener('hashchange', handleHashChange);
    return () => window.removeEventListener('hashchange', handleHashChange);
  }, []);

  if (hash === '#/my-company') {
    return <OfficialHomepage />;
  }

  return <App />;
}

createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <Root />
  </React.StrictMode>,
);
