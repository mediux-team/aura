import { cn } from "@/lib/cn";

import { useImageTheme } from "@/hooks/use-image-theme";

const posterClass =
  "flex aspect-[2/3] w-24 items-center justify-center rounded-xl border bg-secondary text-5xl font-bold shadow-2xl shadow-black/50 animate-in fade-in-0 duration-500 ease-out motion-reduce:animate-none sm:w-32 sm:text-6xl";

const middleClass =
  "border-[color-mix(in_oklab,var(--primary-dynamic)_45%,var(--border))] bg-[color-mix(in_oklab,var(--primary-dynamic)_22%,var(--background))] text-[var(--primary-dynamic)]";

// StatusPage is a whole page that says what went wrong, under three empty posters that fan out as it opens
export function StatusPage({
  color,
  posters,
  title,
  description,
  actions,
  children,
}: {
  color: string; // The page's main color as hex, the background and buttons follow it
  posters: [React.ReactNode, React.ReactNode, React.ReactNode]; // What's on each poster
  title: string;
  description: React.ReactNode;
  actions: React.ReactNode;
  children?: React.ReactNode;
}) {
  useImageTheme([], color);
  const [left, middle, right] = posters;
  return (
    <div className="flex min-h-[calc(100dvh-var(--navbar-height)-6rem)] flex-col items-center justify-center px-4 py-10 text-center">
      <div aria-hidden="true" className="flex justify-center text-muted-foreground/50 select-none">
        <div className={cn(posterClass, "-mr-6 translate-y-3 -rotate-8 slide-in-from-right-16")}>{left}</div>
        <div className={cn(posterClass, "z-10 zoom-in-95", middleClass)}>{middle}</div>
        <div className={cn(posterClass, "-ml-6 translate-y-3 rotate-8 slide-in-from-left-16")}>{right}</div>
      </div>

      <h1 className="mt-10 text-2xl font-semibold sm:text-3xl">{title}</h1>
      <div className="mt-2 max-w-md text-muted-foreground">{description}</div>
      <div className="mt-6 flex w-full max-w-xl flex-col justify-center gap-2 sm:w-auto sm:flex-row">{actions}</div>
      {children}
    </div>
  );
}
