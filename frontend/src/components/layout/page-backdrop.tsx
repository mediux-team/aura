import { AnimatePresence, m, useIsPresent, useReducedMotion } from "motion/react";

import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { afterGlide } from "@/vite/poster-glide";

import { cn } from "@/lib/cn";
import { type GlowColors, usePageBackdropStore } from "@/lib/stores/global-store-page-backdrop";

const FADE_SECONDS = 0.6;

// The theme's own glow, over the default --background. Its colours are fixed, so a page's colours can fade in over it.
const DEFAULT_GLOW: GlowColors = {
  background: "color-mix(in oklab, oklch(0.65 0.22 290) 18%, black)",
  left: "oklch(0.16 0.02 270)",
  bottom: "oklch(0.16 0.02 270)",
  darkMuted: "oklch(0.25 0.02 270)",
};

// Fades the image out towards the left and bottom
const IMAGE_MASK: React.CSSProperties = {
  maskImage: "url(/gradient.svg)",
  WebkitMaskImage: "url(/gradient.svg)",
  maskSize: "100% 100%",
  WebkitMaskSize: "100% 100%",
  maskRepeat: "no-repeat",
  WebkitMaskRepeat: "no-repeat",
  maskPosition: "center",
  WebkitMaskPosition: "center",
};

// PageBackdrop is the backdrop and glow behind a page. A new one fades in over the last one. It stays between pages.
export function PageBackdrop() {
  const backdropURL = usePageBackdropStore((state) => state.backdropURL);
  const pageGlow = usePageBackdropStore((state) => state.glow);
  const glow = backdropURL === null ? null : (pageGlow ?? DEFAULT_GLOW);
  const duration = useReducedMotion() ? 0 : FADE_SECONDS;

  // Keep the last image mounted while its replacement loads.
  const [shown, setShown] = useState<string | null>(null);
  if (backdropURL === null && shown !== null) setShown(null);
  const images = backdropURL === null ? [] : [backdropURL];
  if (backdropURL !== null && shown !== null && shown !== backdropURL) images.unshift(shown);

  // The last glow stays until the new one covers it, and fades out when there's no new one
  const glowVariants = {
    exit: (replaced: boolean) =>
      replaced
        ? { opacity: 0, transition: { delay: duration, duration: 0 } }
        : { opacity: 0, transition: { duration: duration } },
  };

  return (
    <div className="pointer-events-none fixed inset-0 -z-20 h-full w-screen overflow-hidden" aria-hidden>
      <AnimatePresence custom={!!glow}>
        {glow && (
          <m.div
            key={`${glow.left} ${glow.darkMuted} ${glow.background}`}
            className="absolute inset-0"
            custom={!!glow}
            variants={glowVariants}
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            exit="exit"
            transition={{ duration, ease: "easeOut" }}
            style={{ background: glow.background }}
          >
            <div
              className="absolute inset-0 opacity-50"
              style={{
                background: `
                  radial-gradient(ellipse at 30% 30%, ${glow.left} 0%, transparent 60%),
                  radial-gradient(ellipse at bottom right, ${glow.bottom} 0%, transparent 60%),
                  radial-gradient(ellipse at center, ${glow.darkMuted} 0%, transparent 80%),
                  ${glow.background}
                `,
              }}
            />
          </m.div>
        )}
      </AnimatePresence>

      <AnimatePresence>
        {images.map((url) => (
          <BackdropImage key={url} url={url} duration={duration} onReady={url === backdropURL ? setShown : undefined} />
        ))}
      </AnimatePresence>
    </div>
  );
}

// The backdrop image, which fades in once it loads. A blurred copy fades in over it further down the page.
function BackdropImage({ url, duration, onReady }: { url: string; duration: number; onReady?: (url: string) => void }) {
  const [status, setStatus] = useState<"loading" | "loaded" | "failed">(url ? "loading" : "failed");
  const [scrolled, setScrolled] = useState(() => window.scrollY > 300);
  const blurredRef = useRef<HTMLCanvasElement>(null);
  const present = useIsPresent();

  // A late load from a page we're leaving must not replace the current image.
  useLayoutEffect(() => {
    if (present && status !== "loading") onReady?.(url);
  }, [present, status, onReady, url]);

  useEffect(() => {
    const handleScroll = () => setScrolled(window.scrollY > 300);
    window.addEventListener("scroll", handleScroll, { passive: true });
    return () => window.removeEventListener("scroll", handleScroll);
  }, []);

  return (
    <m.div
      className="absolute top-15 right-0 aspect-[16/9] w-full lg:w-[70vw]"
      initial={{ opacity: 0 }}
      animate={{ opacity: status === "loading" ? 0 : 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration, ease: "easeOut" }}
      style={IMAGE_MASK}
    >
      {status === "failed" ? (
        <div className="absolute inset-0 animate-pulse bg-gradient-to-r from-[color-mix(in_oklab,var(--primary-dynamic)_60%,black)] to-transparent" />
      ) : (
        <>
          <img
            src={url}
            alt=""
            decoding="async"
            className="absolute inset-0 size-full object-cover object-right-top"
            onLoad={(event) => {
              const image = event.currentTarget;
              void afterGlide(Promise.resolve()).then(() => {
                if (blurredRef.current) drawBlurred(image, blurredRef.current);
              });
              setStatus("loaded");
            }}
            onError={() => setStatus("failed")}
          />
          <canvas
            ref={blurredRef}
            className={cn(
              "absolute inset-0 size-full object-cover object-right-top transition-opacity duration-500 motion-reduce:transition-none",
              scrolled ? "opacity-100" : "opacity-0"
            )}
          />
        </>
      )}
    </m.div>
  );
}

// drawBlurred draws a small, blurred copy of the image once, as blurring the page's image while scrolling is slow
function drawBlurred(image: HTMLImageElement, canvas: HTMLCanvasElement) {
  const width = 160;
  const height = Math.max(1, Math.round((width * image.naturalHeight) / image.naturalWidth) || 90);
  let source: CanvasImageSource = image;

  // Each pass spreads the last one sideways, then up and down
  const passes = [
    [0, 0],
    [1, 0],
    [0, 1],
    [1, 0],
    [0, 1],
  ];
  passes.forEach(([x, y], index) => {
    const step = index === passes.length - 1 ? canvas : document.createElement("canvas");
    step.width = width;
    step.height = height;
    const context = step.getContext("2d");
    if (!context) return;
    context.imageSmoothingQuality = "high";
    // The average of the copies, each moved a little
    (x || y ? [0, -1, 1, -2, 2] : [0]).forEach((offset, copy) => {
      context.globalAlpha = 1 / (copy + 1);
      context.drawImage(source, offset * x, offset * y, width, height);
    });
    source = step;
  });
}
