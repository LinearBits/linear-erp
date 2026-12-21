import { useEffect, useState } from 'react';

/** Browser full screen for the till, where the browser has it. */
export function useFullScreen() {
  const [active, setActive] = useState(
    () => typeof document !== 'undefined' && !!document.fullscreenElement,
  );
  useEffect(() => {
    const onChange = () => setActive(!!document.fullscreenElement);
    document.addEventListener('fullscreenchange', onChange);
    return () => document.removeEventListener('fullscreenchange', onChange);
  }, []);
  return {
    supported: typeof document !== 'undefined' && document.fullscreenEnabled === true,
    active,
    toggle: () => {
      const change = document.fullscreenElement
        ? document.exitFullscreen()
        : document.documentElement.requestFullscreen();
      // Refused (no user gesture, or a policy): the till simply stays as it is.
      void change.catch(() => undefined);
    },
  };
}
