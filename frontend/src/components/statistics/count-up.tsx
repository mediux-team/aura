import { useReducedMotion } from "motion/react";

import { useEffect, useRef, useState } from "react";

import { formatNumber } from "@/components/statistics/format";

const DURATION_MS = 900;

// CountUp counts up to a number when it shows, and from the old number to the new one when it changes
export function CountUp({ value, format = formatNumber }: { value: number; format?: (value: number) => string }) {
  const reduceMotion = useReducedMotion();
  const [shown, setShown] = useState(reduceMotion ? value : 0);
  const from = useRef(shown);

  useEffect(() => {
    if (reduceMotion) {
      from.current = value;
      setShown(value);
      return;
    }
    const start = from.current;
    const began = performance.now();
    let frame = requestAnimationFrame(function tick(now) {
      // A frame's time can be a moment before the count began
      const t = Math.min(Math.max((now - began) / DURATION_MS, 0), 1);
      // Fast at first, slowing to the number
      const current = start + (value - start) * (1 - Math.pow(1 - t, 3));
      from.current = current;
      setShown(current);
      if (t < 1) frame = requestAnimationFrame(tick);
    });
    return () => cancelAnimationFrame(frame);
  }, [value, reduceMotion]);

  return <>{format(Math.round(shown))}</>;
}
