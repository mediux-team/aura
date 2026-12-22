import { useReducedMotion } from "motion/react";

import { useEffect, useRef, useState } from "react";

import { AssetImage } from "@/components/shared/asset-image";

import { cn } from "@/lib/cn";

// The new poster has faded in under the wipe by then
const WAIT = 250;
const WIPE = 650;
const VISIBLE = 0.4;
const EASE = "cubic-bezier(0.4, 0, 0.2, 1)";

interface PosterRevealProps {
  url: string; // The poster's address, without its version
  version: number; // The poster is loaded again when it changes, see useImageVersion
  className?: string;
  posterKey?: string; // Its item, so the poster glides from and to the item's card
}

// PosterReveal is a poster that wipes in over the last one when a download changed it.
// Another address, like another season's poster, just shows.
export function PosterReveal({ url, version, className, posterKey }: PosterRevealProps) {
  const reduceMotion = useReducedMotion();
  // The poster on the page, and the new one over it until it's revealed
  const [posters, setPosters] = useState([{ url, version }]);
  const [shown, incoming] = posters;
  if (shown.url !== url) setPosters([{ url, version }]);
  else if (!incoming && shown.version !== version) setPosters([shown, { url, version }]);

  const [loaded, setLoaded] = useState<typeof incoming>();
  const ready = !!incoming && loaded === incoming;

  const rootRef = useRef<HTMLDivElement>(null);
  const shownRef = useRef<HTMLDivElement>(null);
  const incomingRef = useRef<HTMLDivElement>(null);
  const lineRef = useRef<HTMLDivElement>(null);
  const ringRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const root = rootRef.current;
    const layer = incomingRef.current;
    if (!ready || !root || !layer) return;

    const finish = () => setPosters([incoming]);
    if (reduceMotion || looksSame(shownRef.current?.querySelector("img"), layer.querySelector("img"))) {
      finish();
      return;
    }

    // It waits until you can see the poster
    let animations: (Animation | undefined)[] = [];
    const inView = new IntersectionObserver(
      ([entry]) => {
        if (!entry.isIntersecting || entry.intersectionRatio < VISIBLE) return;
        inView.disconnect();
        const wipe = layer.animate([{ clipPath: "inset(0 0 100% 0)" }, { clipPath: "inset(0 0 0 0)" }], {
          delay: WAIT,
          duration: WIPE,
          easing: EASE,
          fill: "both",
        });
        wipe.onfinish = finish;
        animations = [
          wipe,
          lineRef.current?.animate(
            [
              { transform: "translateY(-100%)", opacity: 1 },
              { opacity: 1, offset: 0.85 },
              { transform: "translateY(0)", opacity: 0 },
            ],
            { delay: WAIT, duration: WIPE, easing: EASE }
          ),
          ringRef.current?.animate(
            [
              { opacity: 0, transform: "scale(1)" },
              { opacity: 0.9, transform: "scale(1.01)", offset: 0.25 },
              { opacity: 0, transform: "scale(1.06)" },
            ],
            { delay: WAIT + WIPE * 0.75, duration: 700, easing: "ease-out" }
          ),
        ];
      },
      { threshold: VISIBLE }
    );
    inView.observe(root);
    return () => {
      inView.disconnect();
      // The ring fades after the new poster has replaced the last one
      animations.slice(0, 2).forEach((animation) => animation?.cancel());
    };
  }, [ready, incoming, reduceMotion]);

  return (
    <div ref={rootRef} className="relative" data-page-poster={posterKey}>
      {posters.map((poster) => {
        const isNew = poster === incoming;
        return (
          <div
            key={`${poster.url}|${poster.version}`}
            ref={isNew ? incomingRef : shownRef}
            className={cn(isNew && "absolute inset-0")}
            style={isNew ? { clipPath: "inset(0 0 100% 0)" } : undefined}
            onLoadCapture={isNew ? () => setLoaded(poster) : undefined}
            onErrorCapture={isNew ? () => setPosters([poster]) : undefined}
          >
            <AssetImage
              image={`${poster.url}&cb=${poster.version}`}
              imageType="url"
              className={cn("h-auto w-full select-none", className)}
              priority
            />
          </div>
        );
      })}

      {/* The line at the edge of the wipe, it moves with a layer as tall as the poster */}
      <div className="pointer-events-none absolute inset-0 overflow-hidden rounded-md" aria-hidden>
        <div ref={lineRef} className="absolute inset-0 border-b-2 border-white opacity-0" />
      </div>
      <div
        ref={ringRef}
        className="pointer-events-none absolute inset-0 rounded-md border-2 border-primary-dynamic opacity-0 shadow-[0_0_28px_2px_var(--primary-dynamic)]"
        aria-hidden
      />
    </div>
  );
}

// looksSame compares small copies of two images, as a download can leave the poster as it was
function looksSame(a?: HTMLImageElement | null, b?: HTMLImageElement | null) {
  if (!a?.naturalWidth || !b?.naturalWidth) return true;
  const pixels = [a, b].map((image) => {
    const canvas = document.createElement("canvas");
    canvas.width = 32;
    canvas.height = 48;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    context?.drawImage(image, 0, 0, canvas.width, canvas.height);
    return context?.getImageData(0, 0, canvas.width, canvas.height).data ?? new Uint8ClampedArray();
  });
  const difference = pixels[0].reduce((sum, value, i) => sum + Math.abs(value - pixels[1][i]), 0);
  return difference / pixels[0].length < 1;
}
