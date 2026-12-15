import { formatShortDateAndTime } from "@/helper/format-date-last-updates";
import { CalendarPlus, CalendarSync } from "lucide-react";

import { cn } from "@/lib/cn";

// MediUX's empty date
export const NO_DATE = "0001-01-01T00:00:00Z";

// Where the full date shows: from the sm or lg size up, or never
const SIZES = {
  sm: { short: "sm:hidden", full: "max-sm:hidden" },
  lg: { short: "lg:hidden", full: "max-lg:hidden" },
  never: { short: "", full: "hidden" },
};

// SetDate is when a set was created or updated, like "Updated 12/31/2026 at 1:00 PM". Where space is short it's an
// icon and the date, so it stays on one line, with the label for screen readers and on hover.
export function SetDate({
  label,
  date,
  fullFrom = "sm",
  className,
}: {
  label: "Created" | "Updated";
  date: string;
  fullFrom?: keyof typeof SIZES;
  className?: string;
}) {
  const full = formatShortDateAndTime(date, " at ");
  if (!date || date === NO_DATE || !full) return null;
  const Icon = label === "Created" ? CalendarPlus : CalendarSync;
  return (
    <span title={`${label} ${full}`} className={cn("whitespace-nowrap", className)}>
      <span className={cn("inline-flex items-center gap-1", SIZES[fullFrom].short)}>
        <Icon className="size-3.5 shrink-0" aria-hidden="true" />
        <span className="sr-only">{label}</span>
        {formatShortDateAndTime(date)}
      </span>
      <span className={SIZES[fullFrom].full}>
        {label} {full}
      </span>
    </span>
  );
}
