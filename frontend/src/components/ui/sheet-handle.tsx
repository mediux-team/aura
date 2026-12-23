import { useEffect, useRef } from "react";

import { cn } from "@/lib/cn";

// A menu or popover as a sheet. globals.css puts it at the bottom, as Radix puts it next to its button.
export const menuSheetClass =
  "bg-popover text-popover-foreground data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom z-[150] max-h-[85dvh] w-full min-w-0 max-w-none overflow-x-hidden overflow-y-auto rounded-t-2xl border-t shadow-2xl outline-hidden duration-200";

const START = 6; // How far a finger moves before the sheet follows it
const FAR_ENOUGH = 0.35; // How much of the sheet's height closes it
const FAST_ENOUGH = 0.5; // Or how fast, in pixels per millisecond
const SETTLE = "translate 260ms cubic-bezier(0.2, 0.8, 0.2, 1)";

// canSwipe is whether swiping down from here moves the sheet. A list that's scrolled down scrolls back up first,
// and sliders and drag handles keep their own touches.
function canSwipe(target: EventTarget | null, sheet: HTMLElement) {
  let element = target instanceof Element ? target : null;
  while (element && element !== sheet) {
    if (element.scrollTop > 0 || getComputedStyle(element).touchAction === "none") return false;
    element = element.parentElement;
  }
  return sheet.scrollTop <= 0;
}

// SheetHandle is the bar at the top of a sheet that opens from the bottom of a phone's screen.
// It goes right inside the sheet, and swiping the sheet down closes it.
export function SheetHandle({ onClose, className }: { onClose: () => void; className?: string }) {
  const handleRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  useEffect(() => {
    onCloseRef.current = onClose;
  });

  useEffect(() => {
    const handle = handleRef.current;
    const sheet = handle?.parentElement;
    if (!handle || !sheet) return;

    let press: { x: number; y: number; from: number; swiping: boolean } | undefined;
    let moves: { y: number; time: number }[] = [];
    let offset = 0;
    let frame = 0;

    const place = (y: number, transition: string) => {
      offset = y;
      sheet.style.transition = transition;
      sheet.style.translate = `0 ${y}px`;
    };
    const settle = () => {
      const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      place(0, still ? "none" : SETTLE);
    };

    const down = (x: number, y: number) => {
      cancelAnimationFrame(frame);
      // A sheet that's still settling is picked up where it is
      const from = parseFloat(getComputedStyle(sheet).translate.split(" ")[1]) || 0;
      press = { x, y, from, swiping: false };
      moves = [];
    };
    // Returns whether the move is for the sheet, not for scrolling
    const move = (x: number, y: number) => {
      if (!press) return false;
      if (!press.swiping) {
        const far = y - press.y;
        if (far < 0 || far < Math.abs(x - press.x)) {
          press = undefined;
          if (offset > 0) settle();
          return false;
        }
        if (far < START) return true;
        // From here on, so it doesn't jump
        press.swiping = true;
        press.y = y;
      }
      const now = performance.now();
      moves = [...moves.filter(({ time }) => now - time < 80), { y, time: now }];
      place(Math.max(0, press.from + y - press.y), "none");
      return true;
    };
    const up = (cancelled = false) => {
      const swiped = press?.swiping;
      press = undefined;
      if (!swiped) {
        if (offset > 0) settle();
        return;
      }
      const recent = moves.filter(({ time }) => performance.now() - time < 80);
      const first = recent[0];
      const last = recent[recent.length - 1];
      const speed = first && last.time > first.time ? (last.y - first.y) / (last.time - first.time) : 0;
      // Not when it's clearly on its way back
      const far = offset > sheet.offsetHeight * FAR_ENOUGH && speed > -0.1;
      if (cancelled || !(far || speed > FAST_ENOUGH)) {
        settle();
        return;
      }
      onCloseRef.current();
      // Back up when it stays open
      frame = requestAnimationFrame(() => {
        frame = requestAnimationFrame(() => {
          if (sheet.dataset.state === "open") settle();
        });
      });
    };

    const touchStart = (event: TouchEvent) => {
      if (event.touches.length > 1) up(true);
      else if (canSwipe(event.target, sheet)) down(event.touches[0].clientX, event.touches[0].clientY);
    };
    const touchMove = (event: TouchEvent) => {
      const touch = event.touches[0];
      if (move(touch.clientX, touch.clientY) && event.cancelable) event.preventDefault();
    };
    const touchEnd = () => up();
    const touchCancel = () => up(true);

    // With a mouse in a small window, by the handle
    const mouseMove = (event: MouseEvent) => move(event.clientX, event.clientY);
    const mouseUp = () => {
      window.removeEventListener("mousemove", mouseMove);
      up();
    };
    const mouseDown = (event: MouseEvent) => {
      if (event.button !== 0) return;
      down(event.clientX, event.clientY);
      window.addEventListener("mousemove", mouseMove);
      window.addEventListener("mouseup", mouseUp, { once: true });
    };

    sheet.addEventListener("touchstart", touchStart, { passive: true });
    sheet.addEventListener("touchmove", touchMove, { passive: false });
    sheet.addEventListener("touchend", touchEnd);
    sheet.addEventListener("touchcancel", touchCancel);
    handle.addEventListener("mousedown", mouseDown);
    return () => {
      cancelAnimationFrame(frame);
      sheet.removeEventListener("touchstart", touchStart);
      sheet.removeEventListener("touchmove", touchMove);
      sheet.removeEventListener("touchend", touchEnd);
      sheet.removeEventListener("touchcancel", touchCancel);
      handle.removeEventListener("mousedown", mouseDown);
      window.removeEventListener("mousemove", mouseMove);
      window.removeEventListener("mouseup", mouseUp);
      sheet.style.transition = "";
      sheet.style.translate = "";
    };
  }, []);

  return (
    <div
      ref={handleRef}
      aria-hidden="true"
      className={cn("flex shrink-0 cursor-grab justify-center pt-3 pb-2 select-none", className)}
    >
      <span className="h-1 w-10 rounded-full bg-muted-foreground/40" />
    </div>
  );
}
