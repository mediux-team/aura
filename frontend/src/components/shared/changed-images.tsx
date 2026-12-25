import { type ChangedImageCompare, changedImageURL, changedImagesText } from "@/helper/changed-images";
import { formatImageTypeLabel } from "@/helper/format-image-type";
import { makePlural } from "@/helper/make_plural";
import { subscribeToDownloadQueue } from "@/services/downloads/queue-stream";
import { Check, Columns2, Replace, RotateCcw } from "lucide-react";

import { useEffect, useRef, useState } from "react";

import { CompareTile, imageAspect } from "@/components/shared/compare-images";
import type { ItemCardIcon } from "@/components/shared/item-card";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";

import { cn } from "@/lib/cn";

import type { ChangedImage, ChangedImagesAction } from "@/types/media-and-posters/changed-image";
import { imageSpot } from "@/types/media-and-posters/standalone";

// changedImagesIcon is the card's icon for images that changed on a media server
export const changedImagesIcon = (changed: ChangedImage[] = []): ItemCardIcon[] =>
  changed.length > 0 ? [{ key: "changed", icon: Replace, tone: "amber", label: `${changedImagesText(changed)}.` }] : [];

// ChangedImagesMenuItems are what an item's menu has for its changed images
export function ChangedImagesMenuItems({
  onCompare,
  onAction,
}: {
  onCompare: () => void;
  onAction: (action: ChangedImagesAction) => void;
}) {
  return (
    <>
      <DropdownMenuItem className="cursor-pointer" onClick={onCompare}>
        <Columns2 className="ml-2 text-amber-300" />
        Compare Changed Images
      </DropdownMenuItem>
      <DropdownMenuItem className="cursor-pointer" onClick={() => onAction("apply_again")}>
        <RotateCcw className="ml-2 text-green-400" />
        Apply Again
      </DropdownMenuItem>
      <DropdownMenuItem className="cursor-pointer" onClick={() => onAction("keep_current")}>
        <Check className="ml-2" />
        Keep Current Image
      </DropdownMenuItem>
    </>
  );
}

// ChangedImagesDialog shows each changed image on its media server beside the one saved in aura
export function ChangedImagesDialog({
  item,
  images,
  onClose,
  onAction,
}: {
  item: { title: string; tmdb_id: string; library_title: string; edition?: string };
  images: ChangedImageCompare[];
  onClose: () => void;
  onAction: (action: ChangedImagesAction) => void;
}) {
  // The current images are loaded again each time the window opens
  const [cacheBust] = useState(() => Date.now());
  // The media servers of each changed image
  const spots = new Map<string, ChangedImageCompare[]>();
  for (const image of images) {
    const spot = imageSpot(image.changed);
    spots.set(spot, [...(spots.get(spot) ?? []), image]);
  }
  const act = (action: ChangedImagesAction) => {
    onAction(action);
    onClose();
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="flex max-h-[90dvh] w-[calc(100vw-1rem)] flex-col gap-4 p-4 sm:max-w-3xl sm:p-6">
        <DialogHeader className="pr-8 text-left">
          <DialogTitle className="leading-snug">{item.title}</DialogTitle>
          <DialogDescription>
            {[item.library_title, item.edition].filter(Boolean).join(" · ")}. These images aren't the ones aura applied.
          </DialogDescription>
        </DialogHeader>

        <div className="-mx-1 flex min-h-0 flex-col gap-5 overflow-y-auto px-1">
          {[...spots].map(([spot, compares]) => {
            const { changed } = compares[0];
            const label = formatImageTypeLabel({ ...changed, image_type: changed.type });
            const tall = ["poster", "square"].includes(imageAspect(changed.type));
            return (
              <section key={spot} className="flex flex-col gap-2">
                <h3 className="text-sm font-semibold">{label}</h3>
                <div className={cn("grid gap-x-6 gap-y-4", tall && "sm:grid-cols-2")}>
                  {compares.map(({ changed, saved, creator }) =>
                    saved ? (
                      <CompareTile
                        key={changed.server_id}
                        image={saved}
                        currentSrc={changedImageURL(item, changed, cacheBust)}
                        title={`${item.title} · ${label}`}
                        creator={creator}
                        libraryTitle={item.library_title}
                        serverType={changed.server_type}
                        nowLabel={`On ${changed.server_name} now`}
                        newLabel="Saved in aura"
                        on
                      />
                    ) : (
                      <p key={changed.server_id} className="text-sm text-muted-foreground">
                        Changed on {changed.server_name}
                      </p>
                    )
                  )}
                </div>
              </section>
            );
          })}
        </div>

        <p className="text-xs leading-relaxed text-muted-foreground">
          Apply Again puts the saved {makePlural(spots.size, "image")} back on every media server that has this title.
          Keep Current {makePlural(spots.size, "Image")} changes nothing there, and a later download can still replace{" "}
          {spots.size === 1 ? "it" : "them"}.
        </p>
        <DialogFooter className="gap-2">
          <Button variant="outline" className="cursor-pointer" onClick={() => act("keep_current")}>
            <Check />
            Keep Current {makePlural(spots.size, "Image")}
          </Button>
          <Button className="cursor-pointer" onClick={() => act("apply_again")}>
            <RotateCcw />
            Apply Again
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

// useAppliedAgain calls onApplied once Apply Again downloads have finished, a few at a time
export const useAppliedAgain = (onApplied: () => void) => {
  const latest = useRef(onApplied);
  useEffect(() => {
    latest.current = onApplied;
  });
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const unsubscribe = subscribeToDownloadQueue({
      onJobFinished: (job) => {
        if (job.source !== "apply_again") return;
        clearTimeout(timer);
        timer = setTimeout(() => latest.current(), 1000);
      },
    });
    return () => {
      clearTimeout(timer);
      unsubscribe();
    };
  }, []);
};
