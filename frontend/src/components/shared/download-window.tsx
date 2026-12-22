import { formatDownloadSize } from "@/helper/format-download-size";
import { User } from "lucide-react";

import * as React from "react";
import { useRef, useState } from "react";
import { Link } from "react-router";

import { FavoriteRankBadge } from "@/components/shared/favorite-rank-badge";
import { SegmentedControl } from "@/components/shared/filter-panel";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
} from "@/components/ui/dialog";

import { cn } from "@/lib/cn";

import { useMediaQuery } from "@/hooks/use-media-query";

// The header, the area for progress and errors, and the footer, which stay put while the middle scrolls
const windowHeaderClass = "shrink-0 gap-1 border-b border-border px-4 py-3 pr-12 text-left max-sm:pt-1 sm:px-6 sm:py-4";
export const windowStatusClass = "flex shrink-0 flex-col gap-2 border-t border-border px-4 py-3 empty:hidden sm:px-6";
export const windowFooterClass =
  "shrink-0 flex-row flex-wrap items-center gap-2 border-t border-border px-4 py-3 max-sm:pb-[max(0.75rem,env(safe-area-inset-bottom))] sm:flex-nowrap sm:justify-between sm:gap-3 sm:px-6 sm:py-4";

// On a wide screen the window has room for the images beside the options
const wideWindowClass =
  "max-h-[min(880px,90dvh)] sm:max-w-[1200px] 2xl:max-h-[min(1040px,90dvh)] 2xl:max-w-[1480px] 3xl:max-h-[min(1200px,90dvh)] 3xl:max-w-[1760px] 4xl:max-h-[min(1400px,90dvh)] 4xl:max-w-[2240px]";

export type WindowView = "options" | "images";

// DownloadWindow is a download window tinted by the item's color. On a phone it's a sheet from the bottom.
export function DownloadWindow({ children }: { children: React.ReactNode }) {
  const { wide } = useWindowSize();
  return (
    <DialogPortal>
      <DialogOverlay />
      <WindowContent className={wide ? wideWindowClass : undefined}>{children}</WindowContent>
    </DialogPortal>
  );
}

// useWindowSize is whether the images fit beside the options, and whether the window is a sheet on a phone
export function useWindowSize() {
  const wide = useMediaQuery("(min-width: 1024px)");
  const phone = useMediaQuery("(max-width: 639px)");
  return { wide, phone };
}

// DownloadWindowHeader is what downloads and who made it. Below a wide screen, it switches between the options and the images.
export function DownloadWindowHeader({
  title,
  onTitleClick,
  creator,
  link,
  view,
  onViewChange,
  imageCount,
}: {
  title: string;
  onTitleClick?: () => void;
  creator: string;
  link?: { label: string; href: string }; // The set on MediUX
  view: WindowView;
  onViewChange?: (view: WindowView) => void; // Not set when there's nothing to switch between
  imageCount: number;
}) {
  const { wide } = useWindowSize();
  return (
    <DialogHeader className={windowHeaderClass}>
      <DialogTitle onClick={onTitleClick} className="text-lg [overflow-wrap:anywhere]">
        {title}
      </DialogTitle>
      <DialogDescription asChild>
        <div className="flex min-w-0 items-center gap-1.5 text-[13px] text-muted-foreground">
          <Avatar className="h-[18px] w-[18px] shrink-0 rounded-full">
            <AvatarImage src={`/api/images/mediux/avatar?username=${creator}`} />
            <AvatarFallback>
              <User className="h-3 w-3" />
            </AvatarFallback>
          </Avatar>
          <Link to={`/creator/${creator}`} className="truncate text-foreground/90 hover:underline">
            {creator}
          </Link>
          <FavoriteRankBadge username={creator} />
          {link && (
            <>
              <span aria-hidden="true">·</span>
              <Link
                to={link.href}
                target="_blank"
                rel="noopener noreferrer"
                className="shrink-0 hover:text-[var(--primary-dynamic)]"
              >
                {link.label}
              </Link>
            </>
          )}
        </div>
      </DialogDescription>
      {!wide && onViewChange && (
        <SegmentedControl
          ariaLabel="Show"
          className="mt-2 -mr-8 sm:-mr-6"
          value={view}
          onChange={onViewChange}
          options={[
            { value: "options", label: "Options" },
            { value: "images", label: `Images${imageCount > 0 ? ` (${imageCount})` : ""}` },
          ]}
        />
      )}
    </DialogHeader>
  );
}

// DownloadWindowBody has what downloads on the left and the options on the right on a wide screen. Otherwise one of them.
export function DownloadWindowBody({
  view,
  preview,
  manyItems = false,
  children,
}: {
  view: WindowView;
  preview: React.ReactNode;
  manyItems?: boolean; // The options need the room, not the images
  children: React.ReactNode; // The options
}) {
  const { wide } = useWindowSize();
  return (
    <div
      className={
        !wide
          ? "flex min-h-0 flex-1 flex-col"
          : cn(
              "grid min-h-0 flex-1",
              manyItems
                ? "grid-cols-[300px_minmax(0,1fr)] xl:grid-cols-[360px_minmax(0,1fr)] 2xl:grid-cols-[440px_minmax(0,1fr)] 3xl:grid-cols-[520px_minmax(0,1fr)] 4xl:grid-cols-[640px_minmax(0,1fr)]"
                : "grid-cols-[minmax(0,1fr)_480px] xl:grid-cols-[minmax(0,1fr)_560px] 2xl:grid-cols-[minmax(0,1fr)_640px] 3xl:grid-cols-[minmax(0,1fr)_720px] 4xl:grid-cols-[minmax(0,1fr)_860px]"
            )
      }
    >
      {(wide || view === "images") && (
        <aside
          className={
            wide ? "min-h-0 overflow-y-auto border-r border-border p-5" : "min-h-0 flex-1 overflow-y-auto p-4 sm:p-6"
          }
        >
          {preview}
        </aside>
      )}
      <div
        className={cn(
          "flex min-h-0 flex-col gap-3 overflow-y-auto",
          wide ? "p-5" : "flex-1 p-4 sm:p-6",
          !wide && view === "images" && "hidden"
        )}
      >
        {children}
      </div>
    </div>
  );
}

// DownloadWindowCount is how many images download and their size, on two lines on a phone
export function DownloadWindowCount({ images, size, note }: { images: number; size: number; note?: string }) {
  return (
    <span className="flex min-w-0 flex-col text-xs leading-snug text-muted-foreground tabular-nums sm:flex-row sm:gap-1.5 sm:text-sm">
      <span>
        {images} {images === 1 ? "image" : "images"}
      </span>
      <span aria-hidden="true" className="hidden sm:inline">
        ·
      </span>
      <span>~{formatDownloadSize(size)}</span>
      {note && (
        <>
          <span aria-hidden="true" className="hidden sm:inline">
            ·
          </span>
          <span>{note}</span>
        </>
      )}
    </span>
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
