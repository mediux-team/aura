import { Fragment } from "react";

import { cn } from "@/lib/cn";

// DotList is items with a dot between them, like "Poster • Backdrop". Each item stays on one line, and a line
// that wraps doesn't start with a dot: every dot sits before its item, and the first on each line is cut off.
export function DotList({
  items,
  dot = "•",
  phoneBreakBefore,
  className,
  dotClassName,
}: {
  items: { key: string; label: React.ReactNode }[];
  dot?: string;
  phoneBreakBefore?: number; // The item that starts a new line on a phone
  className?: string;
  dotClassName?: string;
}) {
  if (items.length === 0) return null;
  return (
    <div className={cn("overflow-hidden", className)}>
      <div className="-ml-[1.25em] flex flex-wrap">
        {items.map((item, index) => (
          <Fragment key={item.key}>
            {index > 0 && index === phoneBreakBefore && <span className="basis-full sm:hidden" aria-hidden="true" />}
            <span className="whitespace-nowrap">
              <span aria-hidden="true" className={cn("inline-block w-[1.25em] text-center", dotClassName)}>
                {dot}
              </span>
              {item.label}
            </span>
          </Fragment>
        ))}
      </div>
    </div>
  );
}
