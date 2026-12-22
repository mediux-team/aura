import { useLayoutEffect, useRef } from "react";

import { cn } from "@/lib/cn";

// How the open or picked button is marked: a tab, a choice or a page link
const ACTIVE =
  ":scope > [data-state=active], :scope > [data-state=on], :scope > [aria-checked=true], :scope > [aria-current=page]";

// SlidingHighlight is the highlight behind the picked button in a row, and slides to the next one picked.
// Put it first in the row, which needs position: relative like its buttons. It places itself without rendering.
export function SlidingHighlight({ className }: { className?: string }) {
  const ref = useRef<HTMLSpanElement>(null);

  useLayoutEffect(() => {
    const highlight = ref.current;
    const row = highlight?.parentElement;
    if (!highlight || !row) return;

    let shown: HTMLElement | null = null;
    let place = "";
    const move = () => {
      const active = row.querySelector<HTMLElement>(ACTIVE);
      if (active !== shown) {
        if (shown) sizes.unobserve(shown);
        if (active) sizes.observe(active);
      }
      if (!active || active.offsetWidth === 0) {
        highlight.style.opacity = "0";
        shown = active;
        place = "";
        return;
      }

      const { offsetLeft, offsetTop, offsetWidth, offsetHeight } = active;
      const newPlace = `${offsetLeft} ${offsetTop} ${offsetWidth} ${offsetHeight}`;
      if (newPlace !== place) {
        // It only slides between buttons, and is just put in place when it first shows or the row changes size
        highlight.style.transitionDuration = place && active !== shown ? "" : "0s";
        highlight.style.transform = `translate(${offsetLeft}px, ${offsetTop}px)`;
        highlight.style.width = `${offsetWidth}px`;
        highlight.style.height = `${offsetHeight}px`;
      }
      highlight.style.opacity = "1";
      shown = active;
      place = newPlace;
    };

    const sizes = new ResizeObserver(move);
    const changes = new MutationObserver(move);
    sizes.observe(row);
    changes.observe(row, {
      subtree: true,
      childList: true,
      attributeFilter: ["data-state", "aria-checked", "aria-current"],
    });
    move();
    return () => {
      sizes.disconnect();
      changes.disconnect();
    };
  }, []);

  return (
    <span
      ref={ref}
      aria-hidden
      data-sliding
      className={cn(
        "pointer-events-none absolute top-0 left-0 opacity-0 transition-[transform,width,background-color,border-color] duration-300 ease-[cubic-bezier(0.2,0.8,0.2,1)] motion-reduce:transition-none",
        className
      )}
    />
  );
}
