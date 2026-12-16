import * as React from "react";
import { useRef, useState } from "react";

import { DialogClose, DialogContent, DialogOverlay, DialogPortal } from "@/components/ui/dialog";

import { cn } from "@/lib/cn";

import { useMediaQuery } from "@/hooks/use-media-query";

// The header, the area for progress and errors, and the footer, which stay put while the middle scrolls
export const windowHeaderClass =
  "shrink-0 gap-1 border-b border-border px-4 py-3 pr-12 text-left max-sm:pt-1 sm:px-6 sm:py-4";
export const windowStatusClass = "flex shrink-0 flex-col gap-2 border-t border-border px-4 py-3 empty:hidden sm:px-6";
export const windowFooterClass =
  "shrink-0 flex-row flex-wrap items-center gap-2 border-t border-border px-4 py-3 max-sm:pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:flex-nowrap sm:justify-between sm:gap-3 sm:px-6 sm:py-4";

// DownloadWindow is a download window tinted by the item's color. On a phone it's a sheet from the bottom.
export function DownloadWindow({ className, children }: { className?: string; children: React.ReactNode }) {
  return (
    <DialogPortal>
      <DialogOverlay />
      <WindowContent className={className}>{children}</WindowContent>
    </DialogPortal>
  );
}

// Only mounted while open, so a drag starts over each time. The ref and props come from the portal, which watches the closing animation.
function WindowContent({ className, children, ...props }: React.ComponentProps<typeof DialogContent>) {
  const phone = useMediaQuery("(max-width: 639px)");
  // How far the sheet is dragged down by its handle
  const [dragY, setDragY] = useState<number | null>(null);
  const dragStartRef = useRef(0);
  const closeRef = useRef<HTMLButtonElement>(null);

  return (
    // Tinted by the item's color, much darker. Mixed in oklab so the hue is the item's, not one between it and the base
    <DialogContent
      {...props}
      className={cn(
        "z-50 flex max-h-[90dvh] w-[calc(100vw-1rem)] flex-col gap-0 overflow-hidden border-[color-mix(in_oklab,var(--primary-dynamic)_20%,var(--border))] bg-[color-mix(in_oklab,var(--primary-dynamic)_9%,oklch(0.12_0.005_270))] p-0 sm:max-w-[640px] [&>*]:min-w-0",
        className,
        phone &&
          "top-auto bottom-0 left-0 max-h-[92dvh] w-full max-w-none translate-x-0 translate-y-0 rounded-[1rem_1rem_0_0] duration-300 data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom data-[state=closed]:zoom-out-100! data-[state=open]:zoom-in-100!",
        phone && dragY === null && "transition-[translate]"
      )}
      style={phone && dragY !== null ? { translate: `0 ${dragY}px` } : undefined}
    >
      {/* Drag the handle down to close the sheet */}
      {phone && (
        <div
          aria-hidden="true"
          className="flex shrink-0 cursor-grab touch-none justify-center pt-3 pb-2 select-none"
          onPointerDown={(e) => {
            e.currentTarget.setPointerCapture(e.pointerId);
            dragStartRef.current = e.clientY;
            setDragY(0);
          }}
          onPointerMove={(e) => {
            if (dragY !== null) setDragY(Math.max(0, e.clientY - dragStartRef.current));
          }}
          onPointerUp={() => {
            if ((dragY ?? 0) > 100) closeRef.current?.click();
            else setDragY(null);
          }}
          onPointerCancel={() => setDragY(null)}
        >
          <span className="h-1 w-10 rounded-full bg-muted-foreground/40" />
        </div>
      )}
      <DialogClose ref={closeRef} className="hidden" />
      {children}
    </DialogContent>
  );
}
