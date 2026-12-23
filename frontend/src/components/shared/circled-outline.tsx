import type { CSSProperties } from "react";

// The light's layers, as parts of the way around. The shorter ones are on top, so it's brightest at the front.
const LAYERS = [
  { length: 45, width: 2, opacity: 0.35 },
  { length: 28, width: 2, opacity: 0.6 },
  { length: 28, width: 7, opacity: 0.2 },
  { length: 12, width: 2, opacity: 1 },
];

// CircledOutline is a light that goes around the box it's in twice, then fades out, to point the box out.
// The box needs to be relative and rounded-2xl.
export function CircledOutline({ onDone }: { onDone: () => void }) {
  return (
    <svg
      aria-hidden
      className="circled-outline pointer-events-none absolute -inset-1 z-10 size-[calc(100%+0.5rem)] overflow-visible text-[var(--primary-dynamic)]"
      onAnimationEnd={(e) => {
        if (e.target === e.currentTarget) onDone();
      }}
    >
      {LAYERS.map(({ length, width, opacity }) => (
        <rect
          key={`${length}-${width}`}
          className="circled-line"
          width="100%"
          height="100%"
          rx={20}
          pathLength={100}
          fill="none"
          stroke="currentColor"
          strokeWidth={width}
          strokeOpacity={opacity}
          strokeDasharray={`${length} ${100 - length}`}
          style={{ "--from": `${length}px`, "--to": `${length - 200}px` } as CSSProperties}
        />
      ))}
    </svg>
  );
}
