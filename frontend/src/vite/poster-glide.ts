import { pickEarly } from "@/helper/early-colors";

import type { createBrowserRouter } from "react-router";

import { posterKey, splitPosterKey } from "@/lib/poster-key";
import { useCollectionStore } from "@/lib/stores/global-store-collection-store";
import { useMediaStore } from "@/lib/stores/global-store-media-store";

// The poster of a card glides to its place on the item's page, and back to the card when you leave.
// A copy of the poster moves over the page, so nothing waits for it and the page is never held up.

const GLIDE = 380;
const SHORTEST_GLIDE = 200; // What's left of the glide when the page moves its poster
const EASE = "cubic-bezier(0.2, 0.8, 0.2, 1)";
// How long the copy waits for the poster on the new page before it fades out. An item's page always shows one.
const WAIT_ON_PAGE = 300;
const WAIT_ON_LIST = 120;
const FADE = 140;
const LONGEST_FRAME = 34; // A slow phone can take a while to draw the new page, which doesn't count as waiting
const SAME_PLACE = 8; // How far a card can be from where it was, it moves a little under the mouse
const HOVER = 60; // How long the pointer rests on a poster before its colours are picked, so passing over does nothing
const LOAD_WITHIN = 3000; // How long the copy stays while the new page's poster loads

// Where the posters have their key, set by AssetImage on cards and by PosterReveal on the item's page
const CARD = "data-poster";
const PAGE = "data-page-poster";
const artwork = (poster: HTMLElement) => poster.querySelector<HTMLImageElement>("img[data-artwork]");

const isMediaPage = (path: string) => path.startsWith("/media-item") && !path.startsWith("/media-items");
const isCollectionPage = (path: string) => path.startsWith("/collection-item");

// Whether most of the poster is on the screen
const onScreen = (poster: Element) => {
  const { top, bottom, left, right, width, height } = poster.getBoundingClientRect();
  if (!width || !height) return false;
  const shownHeight = Math.min(bottom, window.innerHeight) - Math.max(top, 0);
  const shownWidth = Math.min(right, window.innerWidth) - Math.max(left, 0);
  return shownHeight > height / 2 && shownWidth > width / 2;
};

// The item's poster on the screen, the one closest to what was clicked when there are more
const findPoster = (attribute: string, key: string, near?: { x: number; y: number }) => {
  const distance = (poster: Element) => {
    const { left, top, width, height } = poster.getBoundingClientRect();
    return near ? Math.hypot(left + width / 2 - near.x, top + height / 2 - near.y) : 0;
  };
  return [...document.querySelectorAll<HTMLElement>(`[${attribute}="${CSS.escape(key)}"]`)]
    .filter(onScreen)
    .sort((a, b) => distance(a) - distance(b))[0];
};

// How round the poster's corners look, from the frame that cuts its image off
const cornerOf = (poster: HTMLElement) => {
  for (let frame = artwork(poster)?.parentElement; frame; frame = frame.parentElement) {
    const { overflow, borderTopLeftRadius } = getComputedStyle(frame);
    const corner = parseFloat(borderTopLeftRadius);
    if (overflow !== "visible" && corner) return corner;
    if (frame === poster) break;
  }
  return 0;
};

// Copies the poster as it is now, or nothing when its image hasn't loaded
const copyPoster = (poster: HTMLElement) => {
  const image = artwork(poster);
  if (!image?.complete || !image.naturalWidth) return null;
  const canvas = document.createElement("canvas");
  canvas.width = image.naturalWidth;
  canvas.height = image.naturalHeight;
  canvas.getContext("2d")?.drawImage(image, 0, 0);
  return { canvas, from: poster.getBoundingClientRect(), corner: cornerOf(poster) };
};

// Hides the new page's poster under the copy. Its own transitions are off, so it changes at once.
const hide = (poster: HTMLElement) => {
  poster.style.transition = "none";
  poster.style.opacity = "0";
};
const show = (poster: HTMLElement) => {
  poster.style.opacity = "";
  void poster.offsetHeight;
  poster.style.transition = "";
};

// Ends the glide that's running
let stopGlide: (() => void) | undefined;

// isGliding is whether a poster is on its way, or waits for the page's own to load
export const isGliding = () => !!stopGlide;

// Done once the poster has landed
let gliding: Promise<void> | undefined;

// afterGlide waits for what a page loads, and for the poster to land. Drawing a lot at once makes the glide stutter.
export async function afterGlide<T>(loading: Promise<T>): Promise<T> {
  const loaded = await loading;
  await gliding;
  return loaded;
}

const glide = (
  { canvas, from, corner }: { canvas: HTMLCanvasElement; from: DOMRect; corner: number },
  waitFor: number,
  find: () => HTMLElement | undefined,
  // Where the card was, so the copy can leave before the list has loaded
  lastPlace?: DOMRect
) => {
  stopGlide?.();
  let landed = () => {};
  gliding = new Promise((resolve) => (landed = resolve));

  const copy = document.createElement("div");
  copy.setAttribute("aria-hidden", "true");
  copy.style.cssText =
    "position:fixed;z-index:40;overflow:hidden;pointer-events:none;transform-origin:0 0;box-shadow:0 16px 40px rgb(0 0 0 / 0.45)";
  copy.style.borderRadius = `${corner}px`;
  canvas.style.cssText = "display:block;width:100%;height:100%;object-fit:cover";
  copy.append(canvas);
  const place = (left: number, top: number, { width, height }: DOMRect) => {
    copy.style.left = `${left}px`;
    copy.style.top = `${top}px`;
    copy.style.width = `${width}px`;
    copy.style.height = `${height}px`;
  };
  let position: DOMRect | undefined;
  // Over the new page's poster it's placed on the page itself, so it scrolls along
  const placeOver = (rect: DOMRect) => {
    position = new DOMRect(rect.left + window.scrollX, rect.top + window.scrollY, rect.width, rect.height);
    copy.style.position = "absolute";
    place(position.left, position.top, rect);
  };

  let motion: Animation | undefined;
  let rounding: Animation | undefined;
  // The copy is already at its new place, and starts moved back to where it was
  const moveFrom = (was: DOMRect, to: DOMRect, duration = GLIDE) => {
    motion?.cancel();
    rounding?.cancel();
    const scaleX = was.width / to.width;
    const scaleY = was.height / to.height;
    motion = copy.animate(
      [
        { transform: `translate(${was.left - to.left}px, ${was.top - to.top}px) scale(${scaleX}, ${scaleY})` },
        { transform: "none" },
      ],
      { duration, easing: EASE }
    );
    // The scale changes the corners too. On its own, so the move stays smooth.
    rounding = copy.animate(
      [{ borderRadius: `${corner / scaleX}px / ${corner / scaleY}px` }, { borderRadius: `${corner}px` }],
      { duration, easing: EASE }
    );
  };

  place(from.left, from.top, from);
  document.body.append(copy);
  if (lastPlace) {
    place(lastPlace.left, lastPlace.top, lastPlace);
    moveFrom(from, lastPlace);
  }

  let target: HTMLElement | undefined;
  let waited = 0;
  let image: HTMLImageElement | null = null;
  const listeners = new AbortController();
  let observer: MutationObserver | undefined;
  let resize: ResizeObserver | undefined;
  let timeout: ReturnType<typeof setTimeout> | undefined;
  let foundAt = 0;
  let lastFrame = performance.now();
  let frame = 0;

  const stop = () => {
    if (stopGlide !== stop) return;
    cancelAnimationFrame(frame);
    clearTimeout(timeout);
    observer?.disconnect();
    resize?.disconnect();
    listeners.abort();
    if (target && target.style.opacity === "0") show(target);
    copy.remove();
    landed();
    stopGlide = undefined;
  };
  stopGlide = stop;

  // Keep the copy in its original layer until the browser has painted the poster underneath.
  const land = (poster: HTMLElement, img: HTMLImageElement) => {
    landed();
    let handingOff = false;
    const checkImage = () => {
      if (!img.isConnected || (img.complete && !img.naturalWidth)) {
        stop();
        return;
      }
      if (handingOff || !img.complete || getComputedStyle(img).opacity !== "1") return;
      handingOff = true;
      const reveal = () => {
        if (stopGlide !== stop) return;
        frame = requestAnimationFrame(() => {
          if (poster.isConnected) {
            placeOver(poster.getBoundingClientRect());
            show(poster);
          }
          frame = requestAnimationFrame(stop);
        });
      };
      void img.decode().then(reveal, reveal);
    };

    for (const event of ["load", "transitionend", "transitioncancel"]) {
      img.addEventListener(event, checkImage, { signal: listeners.signal });
    }
    // A cached image or reduced motion can skip the transition.
    observer = new MutationObserver(checkImage);
    observer.observe(poster, { childList: true, subtree: true, attributes: true, attributeFilter: ["class"] });
    timeout = setTimeout(stop, Math.max(0, LOAD_WITHIN - (performance.now() - foundAt)));
    checkImage();
    if (handingOff || stopGlide !== stop) return;

    // The header can still change size while the image loads.
    const moving = poster.closest<HTMLElement>('[data-smooth="move"]');
    const align = () => {
      if (handingOff || stopGlide !== stop) return;
      if (!poster.isConnected) {
        stop();
        return;
      }
      placeOver(poster.getBoundingClientRect());
      if (
        moving
          ?.getAnimations()
          .some((animation) => animation.id === "smooth-layout" && animation.playState === "running")
      ) {
        frame = requestAnimationFrame(align);
      }
    };
    resize = new ResizeObserver(() => {
      if (handingOff) return;
      cancelAnimationFrame(frame);
      align();
    });
    resize.observe(moving?.parentElement ?? poster);
  };

  const step = () => {
    const now = performance.now();

    if (!target) {
      target = find();
      if (!target) {
        if (motion?.playState !== "running") waited += Math.min(now - lastFrame, LONGEST_FRAME);
        lastFrame = now;
        if (waited < waitFor) frame = requestAnimationFrame(step);
        else copy.animate([{ opacity: 1 }, { opacity: 0 }], { duration: FADE, fill: "forwards" }).onfinish = stop;
        return;
      }

      image = artwork(target);
      if (!image || (image.complete && !image.naturalWidth)) {
        stop();
        return;
      }
      image.addEventListener("error", stop, { signal: listeners.signal });

      // The card is in place straight away, instead of appearing with the others
      for (let parent = target.parentElement; parent; parent = parent.parentElement) {
        for (const animation of parent.getAnimations()) {
          if (animation instanceof CSSAnimation && animation.animationName === "appear-in-turn") animation.finish();
        }
      }
      hide(target);
      const to = target.getBoundingClientRect();
      const was = copy.getBoundingClientRect();
      corner = cornerOf(target);
      copy.style.borderRadius = `${corner}px`;
      placeOver(to);
      foundAt = now;
      // Already on its way there, unless the card has moved
      const moved = !lastPlace || Math.hypot(to.left - lastPlace.left, to.top - lastPlace.top) > SAME_PLACE;
      if (moved) moveFrom(was, to);
    } else if (!target.isConnected || !image?.isConnected) {
      stop();
      return;
    } else if (position && motion?.playState === "running") {
      // Only retarget a moving copy when the layout actually changed.
      const to = target.getBoundingClientRect();
      const left = to.left + window.scrollX;
      const top = to.top + window.scrollY;
      if (!to.width || !to.height) {
        stop();
        return;
      }
      if (
        Math.abs(top - position.top) > 1 ||
        Math.abs(left - position.left) > 1 ||
        Math.abs(to.width - position.width) > 1 ||
        Math.abs(to.height - position.height) > 1
      ) {
        const was = copy.getBoundingClientRect();
        placeOver(to);
        moveFrom(was, to, Math.max(GLIDE - (now - foundAt), SHORTEST_GLIDE));
      }
    }
    if (motion?.playState === "finished" && image) {
      land(target, image);
      return;
    }
    frame = requestAnimationFrame(step);
  };
  step();
};

// pickColorsOnHover picks the colours of an item's page when the pointer rests on its poster, or a finger presses it
export function pickColorsOnHover() {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let last: HTMLElement | null = null;
  window.addEventListener(
    "pointerover",
    ({ target }) => {
      const card = target instanceof Element ? target.closest<HTMLElement>(`[${CARD}]`) : null;
      if (card === last) return;
      last = card;
      clearTimeout(timer);
      if (!card) return;
      timer = setTimeout(() => {
        const [type, ratingKey] = splitPosterKey(card.getAttribute(CARD) ?? "");
        pickEarly(type, ratingKey, artwork(card));
      }, HOVER);
    },
    { passive: true }
  );
}

// glidePosters watches the pages you open and leave, and starts the glide before the next page shows
export function glidePosters(router: ReturnType<typeof createBrowserRouter>) {
  let current = router.state.location;
  let clicked: { x: number; y: number } | undefined;
  // The card opened last, and the page it was on
  let lastCard: { key: string; page: string; place: DOMRect } | undefined;
  // Swiping back on a phone already moves the page
  let swiped = false;

  window.addEventListener("click", (event) => (clicked = { x: event.clientX, y: event.clientY }), { capture: true });
  window.addEventListener("popstate", (event) => (swiped = event.hasUAVisualTransition), { capture: true });

  router.subscribe(({ location, historyAction }) => {
    if (location.key === current.key) return;
    const left = current.pathname;
    const leftKey = current.key;
    current = location;
    stopGlide?.();
    const wasSwiped = historyAction === "POP" && swiped;
    swiped = false;

    // Opening an item or collection, from its poster on this page
    const type = isMediaPage(location.pathname)
      ? "item"
      : isCollectionPage(location.pathname)
        ? "collection"
        : undefined;
    const ratingKey =
      type === "item"
        ? useMediaStore.getState().mediaItem?.rating_key
        : useCollectionStore.getState().collectionItem?.rating_key;
    const opened = type && posterKey(type, ratingKey);
    const card = opened && findPoster(CARD, opened, clicked);
    // When the pointer didn't rest on the poster
    if (type && card) pickEarly(type, ratingKey, artwork(card));
    if (wasSwiped || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

    const cardCopy = card && copyPoster(card);
    if (cardCopy) {
      lastCard = { key: opened, page: leftKey, place: cardCopy.from };
      glide(cardCopy, WAIT_ON_PAGE, () => findPoster(PAGE, opened));
      return;
    }

    // Leaving one, back to its poster on the page before
    if (!isMediaPage(left) && !isCollectionPage(left)) return;
    const poster = [...document.querySelectorAll<HTMLElement>(`[${PAGE}]`)].find(onScreen);
    const key = poster?.getAttribute(PAGE);
    const posterCopy = poster && copyPoster(poster);
    if (!key || !posterCopy) return;
    const sameCard = historyAction === "POP" && lastCard?.key === key && lastCard.page === location.key;
    glide(posterCopy, WAIT_ON_LIST, () => findPoster(CARD, key), sameCard ? lastCard?.place : undefined);
  });
}
