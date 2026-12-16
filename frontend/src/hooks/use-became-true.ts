import { useState } from "react";

// useBecameTrue is true once the value turns true while shown, and false when it was true from the start.
// A new key, like moving to another item, starts again.
export function useBecameTrue(value: boolean, key?: string) {
  const [previous, setPrevious] = useState({ value, key });
  const [became, setBecame] = useState(false);
  if (key !== previous.key) {
    setPrevious({ value, key });
    setBecame(false);
  } else if (value !== previous.value) {
    setPrevious({ value, key });
    setBecame(value);
  }
  return became;
}

// The pop a badge gives when it turns on
export const POP_IN_CLASS =
  "animate-in fade-in zoom-in-50 duration-500 ease-[cubic-bezier(0.34,1.56,0.64,1)] motion-reduce:animate-none";
