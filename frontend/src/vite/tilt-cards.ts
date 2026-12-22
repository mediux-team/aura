import { isGliding } from "@/vite/poster-glide";

// The card under the pointer tilts with it. Cards marked data-tilt do this, except inside data-flat.
// It's drawn on every frame, as a CSS transition trails behind the pointer.

const MOST_TILT = 9; // Degrees, at the edge of a poster
const LEAST_TILT = 4; // For a wide image, where the same angle looks like more
const SMALLEST = 64; // Smaller thumbnails stay flat
// How fast the card catches up, in milliseconds. Low is instant, just enough to not snap when the pointer enters.
const FOLLOW = 14;
const SETTLE = 70;

interface Tilt {
  card: HTMLElement;
  rect: DOMRect; // Where the card is when it's flat, so its edges don't slip away from the pointer
  most: number;
  // Where the pointer is on the card, from -1 to 1, and where the card has got to
  toX: number;
  toY: number;
  x: number;
  y: number;
  moved?: boolean; // The page scrolled, so rect is out of date
}

const tilts = new Map<HTMLElement, Tilt>();
let current: Tilt | undefined;
let frame = 0;
let lastFrame = 0;
let lastX = -1;
let lastY = -1;

const lieFlat = ({ card }: Tilt) => {
  card.style.transform = "";
  delete card.dataset.tilting;
  tilts.delete(card);
};

const draw = (now: number) => {
  const passed = Math.max(0, Math.min(now - lastFrame, 50));
  lastFrame = now;
  for (const tilt of tilts.values()) {
    const held = tilt === current;
    const step = 1 - Math.exp(-passed / (held ? FOLLOW : SETTLE));
    tilt.x += (tilt.toX - tilt.x) * step;
    tilt.y += (tilt.toY - tilt.y) * step;
    if (!tilt.card.isConnected || (!held && Math.abs(tilt.x) + Math.abs(tilt.y) < 0.01)) {
      lieFlat(tilt);
      continue;
    }

    tilt.card.style.transform = `perspective(700px) rotateX(${-tilt.y * tilt.most}deg) rotateY(${tilt.x * tilt.most}deg)`;
  }
  // It stops when the card has caught up, until the pointer moves again
  const resting =
    tilts.size === 0 ||
    (tilts.size === 1 && !!current && Math.abs(current.toX - current.x) + Math.abs(current.toY - current.y) < 0.002);
  frame = resting ? 0 : requestAnimationFrame(draw);
};

const startDrawing = () => {
  if (frame) return;
  lastFrame = performance.now();
  frame = requestAnimationFrame(draw);
};

const release = () => {
  if (!current) return;
  current.toX = 0;
  current.toY = 0;
  current = undefined;
  startDrawing();
};

const hold = (card: HTMLElement) => {
  const last = tilts.get(card);
  if (last?.moved) lieFlat(last);
  current = tilts.get(card);
  if (current) return;
  const rect = card.getBoundingClientRect();
  if (rect.width < SMALLEST) return;
  current = {
    card,
    rect,
    most: Math.min(MOST_TILT, Math.max(LEAST_TILT, 1800 / rect.width)),
    toX: 0,
    toY: 0,
    x: 0,
    y: 0,
  };
  card.dataset.tilting = "";
  tilts.set(card, current);
};

const isOver = ({ left, right, top, bottom }: DOMRect, x: number, y: number) =>
  x >= left && x <= right && y >= top && y <= bottom;

// tiltCards starts watching the mouse. A touch has no hover, so it does nothing there.
export function tiltCards() {
  const reduceMotion = window.matchMedia("(prefers-reduced-motion: reduce)");

  window.addEventListener(
    "pointermove",
    ({ target, clientX, clientY, pointerType }) => {
      if (pointerType !== "mouse" || (clientX === lastX && clientY === lastY)) return;
      lastX = clientX;
      lastY = clientY;

      if (current) {
        const { card, rect } = current;
        const inCard = card.isConnected && target instanceof Node && card.parentElement?.contains(target);
        if (!inCard || !isOver(rect, clientX, clientY)) release();
      }
      if (!current) {
        if (reduceMotion.matches || isGliding()) return;
        const card = target instanceof Element ? target.closest<HTMLElement>("[data-tilt]") : null;
        if (card && !card.closest("[data-flat]")) hold(card);
      }
      if (!current) return;

      const { left, top, width, height } = current.rect;
      current.toX = Math.min(1, Math.max(-1, ((clientX - left) / width) * 2 - 1));
      current.toY = Math.min(1, Math.max(-1, ((clientY - top) / height) * 2 - 1));
      startDrawing();
    },
    { passive: true }
  );

  // The card moves away from under the pointer, so where it was is no longer right
  const scrolled = () => {
    release();
    for (const tilt of tilts.values()) tilt.moved = true;
  };
  window.addEventListener("scroll", scrolled, { passive: true, capture: true });
  document.documentElement.addEventListener("pointerleave", release);
}
