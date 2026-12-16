import { ITEM_CARD_GRID } from "@/components/shared/item-card";
import { ResponsiveGrid } from "@/components/shared/responsive-grid";
import { Skeleton } from "@/components/ui/skeleton";

import { cn } from "@/lib/cn";

// Placeholders shaped like a page's content, shown while it loads in place of a spinner

// ItemCardSkeletonGrid is shaped like the Saved Items and Download Queue cards, rows on a phone
export function ItemCardSkeletonGrid({ count = 12, className }: { count?: number; className?: string }) {
  return (
    <div className={className} aria-busy="true" aria-label="Loading">
      <ResponsiveGrid size="regular" className={ITEM_CARD_GRID}>
        {Array.from({ length: count }, (_, i) => (
          <div
            key={i}
            className="flex min-w-0 gap-3.5 border-b border-border px-1 py-3.5 sm:-m-1.5 sm:flex-col sm:gap-2 sm:border-0 sm:p-1.5"
          >
            <Skeleton className="aspect-[2/3] w-[112px] shrink-0 rounded-xl sm:w-full" />
            <div className="flex min-w-0 flex-1 flex-col gap-2 sm:px-0.5">
              <Skeleton className="h-4 w-4/5" />
              <Skeleton className="h-3 w-1/2" />
              <Skeleton className="h-3 w-2/3" />
            </div>
          </div>
        ))}
      </ResponsiveGrid>
    </div>
  );
}

// SetCardSkeletons are shaped like the set cards on an item's page: the title, creator and counts over a row of posters.
// The message says what's loading.
export function SetCardSkeletons({ count = 3, message }: { count?: number; message?: string }) {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label={message ?? "Loading"}>
      {message && <p className="text-sm text-muted-foreground">{message}</p>}
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="rounded-2xl border border-border bg-secondary/40 p-3 sm:p-5">
          <div className="mb-4 flex items-start justify-between gap-3">
            <div className="flex min-w-0 flex-1 flex-col gap-2">
              <Skeleton className="h-5 w-48 max-w-full" />
              <div className="flex items-center gap-2">
                <Skeleton className="size-5 rounded-full" />
                <Skeleton className="h-3.5 w-28" />
                <Skeleton className="h-3.5 w-36 max-sm:hidden" />
              </div>
              <Skeleton className="h-3.5 w-64 max-w-full" />
            </div>
            <Skeleton className="h-8 w-28 shrink-0 rounded-md" />
          </div>
          <div className="grid grid-cols-3 gap-2 sm:grid-cols-4 lg:grid-cols-6">
            {Array.from({ length: 6 }, (_, j) => (
              <Skeleton
                key={j}
                className={cn("aspect-[2/3] w-full rounded-lg", j >= 3 && "max-sm:hidden", j >= 4 && "max-lg:hidden")}
              />
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}

// StatisticsSkeleton is shaped like the Statistics page: the four tiles, then cards of rows and charts
export function StatisticsSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-busy="true" aria-label="Loading">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i} className="flex flex-col gap-2 rounded-lg border bg-card p-3 sm:p-4">
            <Skeleton className="h-3 w-20" />
            <Skeleton className="h-7 w-24" />
            <Skeleton className="h-3 w-32 max-w-full" />
          </div>
        ))}
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        {Array.from({ length: 2 }, (_, i) => (
          <div key={i} className="flex flex-col gap-4 rounded-xl border bg-card p-4 sm:p-6">
            <Skeleton className="h-5 w-32" />
            <Skeleton className="h-3.5 w-64 max-w-full" />
            {Array.from({ length: 5 }, (_, j) => (
              <div key={j} className="flex flex-col gap-1.5">
                <div className="flex justify-between gap-2">
                  <Skeleton className="h-3.5 w-24" />
                  <Skeleton className="h-3.5 w-20" />
                </div>
                <Skeleton className="h-2 w-full rounded-full" />
              </div>
            ))}
          </div>
        ))}
      </div>
      <Skeleton className="h-64 w-full rounded-xl" />
    </div>
  );
}

// JobCardsSkeleton is shaped like the Jobs page's cards: the name and on/off switch, the schedule, then the last and next run
export function JobCardsSkeleton({ count = 6 }: { count?: number }) {
  return (
    <div className="grid gap-3 md:grid-cols-2" aria-busy="true" aria-label="Loading">
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="flex flex-col gap-3 rounded-xl border border-border/60 bg-card/40 p-4">
          <div className="flex items-start justify-between gap-3">
            <div className="flex min-w-0 flex-1 flex-col gap-2">
              <div className="flex items-center gap-2">
                <Skeleton className="size-2.5 rounded-full" />
                <Skeleton className="h-4 w-48 max-w-full" />
              </div>
              <Skeleton className="h-3.5 w-full max-w-sm" />
            </div>
            <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
          </div>
          <div className="flex flex-col gap-1.5">
            <Skeleton className="h-9 w-44 rounded-md" />
            <Skeleton className="h-3 w-40" />
          </div>
          <div className="flex items-center gap-4 border-t border-border/60 pt-3">
            <div className="flex flex-1 flex-col gap-1.5">
              <Skeleton className="h-3 w-36" />
              <Skeleton className="h-3 w-28" />
            </div>
            <Skeleton className="h-8 w-20 rounded-md" />
          </div>
        </div>
      ))}
    </div>
  );
}

// SettingsSkeleton is shaped like the Settings page: the section list on the left, the section's cards on the right
export function SettingsSkeleton() {
  return (
    <div aria-busy="true" aria-label="Loading">
      <Skeleton className="mb-6 h-9 w-36" />
      <div className="md:grid md:grid-cols-[13rem_minmax(0,1fr)] md:gap-8">
        {/* The section list */}
        <div className="hidden space-y-5 md:block">
          {[4, 3, 3].map((items, i) => (
            <div key={i} className="space-y-1.5">
              <Skeleton className="mx-3 mb-2 h-3 w-20" />
              {Array.from({ length: items }, (_, j) => (
                <Skeleton key={j} className="h-8 w-full rounded-md" />
              ))}
            </div>
          ))}
        </div>

        <div className="min-w-0">
          {/* The section picker on a phone */}
          <Skeleton className="mb-3 h-10 w-full rounded-md md:hidden" />
          <div className="mb-5 space-y-2">
            <Skeleton className="hidden h-6 w-40 md:block" />
            <Skeleton className="h-4 w-80 max-w-full" />
          </div>
          <div className="space-y-4">
            {[3, 2].map((rows, i) => (
              <div key={i} className="rounded-xl border border-primary/25 bg-card">
                <div className="flex items-start gap-3 border-b border-border/60 px-4 py-3.5 sm:px-5">
                  <Skeleton className="size-8 shrink-0 rounded-lg" />
                  <div className="flex min-w-0 flex-1 flex-col gap-2">
                    <Skeleton className="h-4 w-40" />
                    <Skeleton className="h-3 w-64 max-w-full" />
                  </div>
                  <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
                </div>
                {Array.from({ length: rows }, (_, j) => (
                  <div
                    key={j}
                    className="flex items-center justify-between gap-3 border-b border-border/60 px-4 py-3.5 last:border-b-0 sm:px-5"
                  >
                    <div className="flex min-w-0 flex-1 flex-col gap-2">
                      <Skeleton className="h-3.5 w-32" />
                      <Skeleton className="h-3 w-56 max-w-full" />
                    </div>
                    <Skeleton className="h-9 w-40 shrink-0 rounded-md max-sm:w-24" />
                  </div>
                ))}
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
