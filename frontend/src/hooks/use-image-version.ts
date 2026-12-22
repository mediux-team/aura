import { useCallback, useEffect, useRef, useState } from "react";

// Set on the body while a window or menu covers the page
const COVERED_ATTRIBUTE = "data-scroll-locked";

// useImageVersion is a number for a page's image addresses, and a function that changes it so the images load again.
// It waits until no window covers the page, so you see the new images appear.
export function useImageVersion(): [number, () => void] {
  const [version, setVersion] = useState(Date.now);
  const waiting = useRef<MutationObserver | null>(null);

  const loadNewImages = useCallback(() => {
    if (waiting.current) return;
    if (!document.body.hasAttribute(COVERED_ATTRIBUTE)) {
      setVersion(Date.now());
      return;
    }
    waiting.current = new MutationObserver(() => {
      if (document.body.hasAttribute(COVERED_ATTRIBUTE)) return;
      waiting.current?.disconnect();
      waiting.current = null;
      setVersion(Date.now());
    });
    waiting.current.observe(document.body, { attributeFilter: [COVERED_ATTRIBUTE] });
  }, []);

  useEffect(
    () => () => {
      waiting.current?.disconnect();
      waiting.current = null;
    },
    []
  );

  return [version, loadNewImages];
}
