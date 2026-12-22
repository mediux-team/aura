import { type RefObject, useLayoutEffect, useRef } from "react";

const SLIDE = 420;
const SLIDE_ID = "smooth-layout";
const FADE = 350;
const EASE = "cubic-bezier(0.2, 0.8, 0.2, 1)";

// Each part, and each child of a row of parts. A part marked "move" only slides.
const PARTS = "[data-smooth], [data-smooth-row] > *";

// useSmoothLayout slides the parts of a header to their new places when some are added or change, and fades new ones in.
// The header needs position: relative, as the parts are measured from it.
export function useSmoothLayout(headerRef: RefObject<HTMLElement | null>) {
  const places = useRef(new Map<HTMLElement, { left: number; top: number }>());
  const width = useRef(0);

  useLayoutEffect(() => {
    const header = headerRef.current;
    if (!header) return;
    // Another window size moves everything at once
    const resized = width.current !== header.offsetWidth;
    width.current = header.offsetWidth;
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

    const last = places.current;
    places.current = new Map();
    for (const part of header.querySelectorAll<HTMLElement>(PARTS)) {
      // Not shown, like the title under a logo
      if (!part.offsetParent || part.offsetHeight <= 1) continue;
      // Only holding space for what's still loading, which fades in when it's there
      if (part.closest("[data-waiting]")) continue;
      const place = { left: part.offsetLeft, top: part.offsetTop };
      places.current.set(part, place);
      if (still) continue;

      // A part in another part moves along with it
      const outer = part.parentElement?.closest<HTMLElement>(PARTS);
      const inside = !!outer && places.current.has(outer);
      const from = last.get(part);
      if (!from) {
        if (part.dataset.smooth !== "move" && !(inside && !last.has(outer))) {
          part.animate([{ opacity: 0 }, { opacity: 1 }], { duration: FADE, easing: "ease-out" });
        }
        continue;
      }
      const x = from.left - place.left;
      const y = from.top - place.top;
      if (resized || inside || (!x && !y)) continue;
      // Added to a slide that's still going, so it doesn't jump. Alone it runs apart from the page's other work.
      const sliding = part.getAnimations().some((animation) => animation.id === SLIDE_ID);
      const slide = part.animate([{ transform: `translate(${x}px, ${y}px)` }, { transform: "translate(0, 0)" }], {
        duration: SLIDE,
        easing: EASE,
        composite: sliding ? "add" : "replace",
      });
      slide.id = SLIDE_ID;
    }
  });
}
