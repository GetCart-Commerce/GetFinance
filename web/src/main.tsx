import React from 'react';
import ReactDOM from 'react-dom/client';
import { registerSW } from 'virtual:pwa-register';
import App from './App';
import './index.css';

// Defer Workbox PWA Service Worker registration until after initial render so precaching never competes with first-load bandwidth
window.addEventListener('load', () => {
  registerSW({ immediate: true });
});

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
