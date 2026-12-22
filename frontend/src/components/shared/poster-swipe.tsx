import { useReducedMotion } from "motion/react";

import { type PointerEvent, useEffect, useLayoutEffect, useRef, useState } from "react";

import { PosterReveal } from "@/components/shared/poster-reveal";

import { cn } from "@/lib/cn";

const GAP = 12; // Between two posters while they move
const START = 6; // How far the pointer moves before it's a swipe
const FAR_ENOUGH = 0.3; // How much of the poster's width shows the next one
const FAST_ENOUGH = 0.35; // Or how fast, in pixels per millisecond
const SPRING = 0.016; // How fast the posters settle, higher is faster
const LOAD_AFTER = 1000; // The posters next to the first one load after the page has

interface PosterSwipeProps {
  urls: string[]; // The posters' addresses, without their version
  version: number; // See PosterReveal
  posterKey?: string;
  className?: string;
}

// PosterSwipe shows one of an item's posters. Swiping moves it along with the next one, a double click goes back to the first.
export function PosterSwipe({ urls, version, posterKey, className }: PosterSwipeProps) {
  const reduceMotion = useReducedMotion();
  const count = urls.length;
  const wrap = (index: number) => (index + count) % count;

  // The last poster stays next to the new one until they've settled
  const [shown, setShown] = useState<{ index: number; last?: { index: number; side: -1 | 1 } }>({ index: 0 });
  const current = shown.index < count ? shown.index : 0;
  const left = shown.last?.side === -1 ? wrap(shown.last.index) : wrap(current - 1);
  const right = shown.last?.side === 1 ? wrap(shown.last.index) : wrap(current + 1);

  const [loadOthers, setLoadOthers] = useState(false);
  useEffect(() => {
    if (count < 2 || loadOthers) return;
    const timer = setTimeout(() => setLoadOthers(true), LOAD_AFTER);
    return () => clearTimeout(timer);
  }, [count, loadOthers]);
  const layers = loadOthers ? [...new Set([current, left, right])].sort((a, b) => a - b) : [current];

  const rootRef = useRef<HTMLDivElement>(null);
  const layerRefs = useRef(new Map<number, HTMLDivElement>());
  const offset = useRef(0); // How far the current poster is from its place
  const frame = useRef(0);
  const press = useRef<{ id: number; x: number; y: number; from: number; swiping: boolean } | undefined>(undefined);
  const moves = useRef<{ x: number; time: number }[]>([]);

  const step = () => (rootRef.current?.offsetWidth ?? 0) + GAP;

  // Puts the posters next to each other, or only shows the current one when it's in its place
  const place = () => {
    const root = rootRef.current;
    if (!root) return;
    const moving = offset.current !== 0 || !!press.current?.swiping;
    root.toggleAttribute("data-swiping", moving);
    for (const [index, layer] of layerRefs.current) {
      // With two posters the other one is on both sides
      const side = index === current ? 0 : index === left && (index !== right || offset.current > 0) ? -1 : 1;
      layer.style.transform = moving ? `translateX(${offset.current + side * step()}px)` : "";
      layer.style.visibility = index === current || (moving && side * offset.current < 0) ? "visible" : "hidden";
    }
  };
  // The latest place, as the current poster can change while they settle
  const placeRef = useRef(place);
  useLayoutEffect(() => {
    placeRef.current = place;
    place();
  });
  useEffect(() => () => cancelAnimationFrame(frame.current), []);

  // Moves the current poster to its place, at the speed it was let go with
  const settle = (speed = 0) => {
    cancelAnimationFrame(frame.current);
    const from = offset.current;
    const done = () => {
      offset.current = 0;
      placeRef.current();
      setShown(({ index }) => ({ index }));
    };
    if (reduceMotion || !from) {
      done();
      return;
    }
    // Any faster and it would go past its place
    const most = SPRING * Math.abs(from);
    const push = Math.min(most, Math.max(-most, speed)) + SPRING * from;
    const start = performance.now();
    const move = () => {
      const time = performance.now() - start;
      offset.current = (from + push * time) * Math.exp(-SPRING * time);
      if (Math.abs(offset.current) < 0.5) {
        done();
        return;
      }
      placeRef.current();
      frame.current = requestAnimationFrame(move);
    };
    frame.current = requestAnimationFrame(move);
  };
  // Makes another poster the current one, without moving anything yet
  const show = (index: number, side: -1 | 1) => {
    offset.current += side * step();
    setShown({ index, last: { index: current, side: side === 1 ? -1 : 1 } });
  };

  const handleDown = (event: PointerEvent) => {
    if (count < 2 || event.button !== 0 || !event.isPrimary) return;
    setLoadOthers(true);
    press.current = { id: event.pointerId, x: event.clientX, y: event.clientY, from: 0, swiping: false };
    moves.current = [];
  };

  const handleMove = (event: PointerEvent) => {
    const pressed = press.current;
    if (!pressed || pressed.id !== event.pointerId) return;
    if (!pressed.swiping) {
      const x = Math.abs(event.clientX - pressed.x);
      if (x < START || x < Math.abs(event.clientY - pressed.y)) return;
      // From here on, so it doesn't jump. Posters that are still settling are picked up where they are.
      cancelAnimationFrame(frame.current);
      pressed.swiping = true;
      pressed.x = event.clientX;
      pressed.from = offset.current;
      rootRef.current?.setPointerCapture(event.pointerId);
    }
    const most = step();
    offset.current = Math.min(most, Math.max(-most, pressed.from + event.clientX - pressed.x));
    const now = performance.now();
    moves.current = [...moves.current.filter(({ time }) => now - time < 80), { x: event.clientX, time: now }];
    place();
  };

  const handleUp = (event: PointerEvent) => {
    const pressed = press.current;
    if (!pressed || pressed.id !== event.pointerId) return;
    press.current = undefined;
    if (!pressed.swiping) return;

    const recent = moves.current.filter(({ time }) => performance.now() - time < 80);
    const first = recent[0];
    const last = recent[recent.length - 1];
    const speed = first && last.time > first.time ? (last.x - first.x) / (last.time - first.time) : 0;
    const x = offset.current;
    const cancelled = event.type === "pointercancel";
    // Not when it's clearly on its way back
    const far = Math.abs(x) > step() * FAR_ENOUGH && speed * Math.sign(x) > -0.1;
    const fast = Math.abs(speed) > FAST_ENOUGH && speed * x > 0;
    if (!cancelled && (far || fast)) {
      if (x < 0) show(right, 1);
      else show(left, -1);
    }
    settle(cancelled ? 0 : speed);
  };

  const handleDoubleClick = () => {
    if (current === 0) return;
    show(0, -1);
    settle();
  };

  return (
    <div
      ref={rootRef}
      className={cn(
        "relative select-none data-swiping:overflow-hidden data-swiping:rounded-md data-swiping:shadow-2xl data-swiping:shadow-black/50",
        // Up and down still scrolls the page
        count > 1 && "touch-pan-y"
      )}
      onPointerDown={handleDown}
      onPointerMove={handleMove}
      onPointerUp={handleUp}
      onPointerCancel={handleUp}
      onDoubleClick={handleDoubleClick}
    >
      {layers.map((index) => (
        <div
          key={urls[index]}
          ref={(layer) => {
            if (!layer) return;
            layerRefs.current.set(index, layer);
            return () => {
              layerRefs.current.delete(index);
            };
          }}
          className={cn(index !== current && "absolute inset-0")}
          aria-hidden={index !== current}
        >
          <PosterReveal
            url={urls[index]}
            version={version}
            posterKey={index === current ? posterKey : undefined}
            className={className}
          />
        </div>
      ))}
    </div>
  );
}
