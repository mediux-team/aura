import { AnimatePresence, m, useReducedMotion } from "motion/react";

import type React from "react";

const EASE = [0.2, 0.8, 0.2, 1] as const;

// MovingCards slides the cards to their new places when the list changes, and fades them in and out as they come
// and go. A card only measures itself when its place changes, so updates like download progress cost nothing.
// The grid it's in needs position: relative, and its own appear animation turned off.
export function MovingCards<T>({
  items,
  getKey,
  children,
}: {
  items: T[];
  getKey: (item: T) => string | number;
  children: (item: T) => React.ReactNode;
}) {
  const reduceMotion = useReducedMotion();

  return (
    <AnimatePresence mode="popLayout">
      {items.map((item, index) => (
        <m.div
          key={getKey(item)}
          layout={reduceMotion ? false : "position"}
          layoutDependency={index}
          initial={reduceMotion ? false : { opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          exit={reduceMotion ? undefined : { opacity: 0, scale: 0.95, transition: { duration: 0.15 } }}
          transition={{
            layout: { duration: 0.35, ease: EASE },
            // The cards appear one after another, like the other grids
            opacity: { duration: 0.32, ease: EASE, delay: Math.min(index, 11) * 0.035 },
            y: { duration: 0.32, ease: EASE, delay: Math.min(index, 11) * 0.035 },
          }}
        >
          {children(item)}
        </m.div>
      ))}
    </AnimatePresence>
  );
}
