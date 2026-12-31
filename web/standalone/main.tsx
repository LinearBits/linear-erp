import './styles/standalone.css';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { StandaloneRoot } from './StandaloneRoot';

const mount = document.getElementById('root');
if (mount) {
  createRoot(mount).render(
    <StrictMode>
      <StandaloneRoot />
    </StrictMode>,
  );
}
