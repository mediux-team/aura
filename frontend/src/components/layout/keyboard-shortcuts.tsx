import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router";

import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";

import { cn } from "@/lib/cn";

// How long after g the second key can be pressed
const GO_TO_WAIT_MS = 1500;

// The pages g then a key goes to
const GO_TO: { key: string; label: string; href: string }[] = [
  { key: "d", label: "Dashboard", href: "/dashboard" },
  { key: "m", label: "Media Items", href: "/media-items" },
  { key: "s", label: "Saved Items", href: "/saved-items" },
  { key: "c", label: "Collections", href: "/collections" },
  { key: "q", label: "Download Queue", href: "/download-queue" },
  { key: "t", label: "Statistics", href: "/statistics" },
  { key: "j", label: "Jobs", href: "/jobs" },
  { key: "l", label: "Logs", href: "/logs" },
  { key: ",", label: "Settings", href: "/settings" },
];

const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.userAgent);

// The shortcuts other parts of aura already have, listed with these
const OTHER_SHORTCUTS: { keys: string[]; label: string }[] = [
  { keys: ["/"], label: "Search" },
  { keys: [isMac ? "⌘" : "Ctrl", "K"], label: "Search, even while typing" },
  { keys: ["←", "→"], label: "Previous or next item, on an item's page" },
  { keys: ["←", "→"], label: "Previous or next image, in the image viewer" },
  { keys: ["Esc"], label: "Close a window" },
  { keys: ["?"], label: "Show these shortcuts" },
];

// A key, like on a keyboard
function Key({ children }: { children: React.ReactNode }) {
  return (
    <kbd className="inline-flex h-6 min-w-6 items-center justify-center rounded-md border border-border bg-muted px-1.5 font-mono text-xs font-medium text-foreground shadow-[0_1px_0_var(--border)]">
      {children}
    </kbd>
  );
}

// Typing in a field, so the key is text and not a shortcut
const isTyping = (target: EventTarget | null) =>
  target instanceof Element && !!target.closest("input, textarea, select, [contenteditable='true']");

// KeyboardShortcuts goes to a page with g then a key, and lists every shortcut with ?
export function KeyboardShortcuts() {
  const navigate = useNavigate();
  const [listOpen, setListOpen] = useState(false);
  const [waitingForKey, setWaitingForKey] = useState(false);
  const waitTimer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const waiting = useRef(false);

  useEffect(() => {
    const stopWaiting = () => {
      clearTimeout(waitTimer.current);
      waiting.current = false;
      setWaitingForKey(false);
    };

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.repeat || isTyping(e.target)) return;

      // The second key after g
      if (waiting.current) {
        if (e.key === "Shift") return;
        const page = GO_TO.find((item) => item.key === e.key.toLowerCase());
        stopWaiting();
        if (page) {
          e.preventDefault();
          navigate(page.href);
        }
        return;
      }

      // ? opens the list, or closes it, unless another window is open
      if (e.key === "?") {
        if (document.querySelector("[role='dialog']:not([data-shortcuts-list])")) return;
        e.preventDefault();
        setListOpen((open) => !open);
        return;
      }

      // g waits for the page's key, unless a window or menu is open
      if (e.key === "g" && !e.shiftKey && !document.querySelector("[role='dialog'], [role='menu'], [role='listbox']")) {
        e.preventDefault();
        waiting.current = true;
        setWaitingForKey(true);
        clearTimeout(waitTimer.current);
        waitTimer.current = setTimeout(stopWaiting, GO_TO_WAIT_MS);
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      clearTimeout(waitTimer.current);
    };
  }, [navigate]);

  return (
    <>
      {/* The keys g can be followed by, while it waits */}
      <div
        aria-live="polite"
        className={cn(
          "pointer-events-none fixed bottom-6 left-1/2 z-50 -translate-x-1/2 transition-all duration-150",
          waitingForKey ? "translate-y-0 opacity-100" : "translate-y-2 opacity-0"
        )}
      >
        {waitingForKey && (
          <div className="flex items-center gap-3 rounded-xl border border-border bg-popover/95 px-3 py-2 text-xs text-muted-foreground shadow-lg backdrop-blur">
            <span className="font-medium whitespace-nowrap text-foreground">Go to</span>
            {GO_TO.map((item) => (
              <span key={item.key} className="flex items-center gap-1 whitespace-nowrap max-sm:hidden">
                <Key>{item.key}</Key>
                {item.label}
              </span>
            ))}
          </div>
        )}
      </div>

      <Dialog open={listOpen} onOpenChange={setListOpen}>
        <DialogContent className="sm:max-w-lg" data-shortcuts-list>
          <DialogHeader>
            <DialogTitle>Keyboard Shortcuts</DialogTitle>
            <DialogDescription>They work anywhere in aura, except while typing in a field.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-5 sm:grid-cols-2">
            <section>
              <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">Go to</h3>
              <ul className="space-y-1.5 text-sm">
                {GO_TO.map((item) => (
                  <li key={item.key} className="flex items-center justify-between gap-3">
                    {item.label}
                    <span className="flex items-center gap-1 text-xs text-muted-foreground">
                      <Key>g</Key>
                      then
                      <Key>{item.key}</Key>
                    </span>
                  </li>
                ))}
              </ul>
            </section>
            <section>
              <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted-foreground">Other</h3>
              <ul className="space-y-2.5 text-sm">
                {OTHER_SHORTCUTS.map((item) => (
                  <li key={item.label} className="flex items-start justify-between gap-3">
                    <span className="min-w-0">{item.label}</span>
                    <span className="flex shrink-0 items-center gap-1">
                      {item.keys.map((key) => (
                        <Key key={key}>{key}</Key>
                      ))}
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
