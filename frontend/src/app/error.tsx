import { Check, ChevronDown, Copy, House, RotateCw } from "lucide-react";

import { useState } from "react";
import { Link } from "react-router";

import { AuraLogo } from "@/components/layout/aura-logo";
import { LogoToWarning } from "@/components/shared/logo-morph";
import { StatusPage } from "@/components/shared/status-page";
import { Button } from "@/components/ui/button";

import { BUILD_COMMIT_SHORT, BUILD_INFO } from "@/lib/build-info";
import { cn } from "@/lib/cn";
import { copyText } from "@/lib/copy-text";

import { useHomePage } from "@/hooks/home-page";

const ISSUES_URL = "https://github.com/mediux-team/aura/issues";

// What browsers say when a page's code couldn't be loaded, like after aura was updated
const LOAD_ERROR = /dynamically imported module|importing a module script failed|unable to preload/i;

export default function GlobalError({ error, reset }: { error: Error; reset: () => void }) {
  const homePage = useHomePage();
  const [showDetails, setShowDetails] = useState(false);
  const [copied, setCopied] = useState(false);

  const notLoaded = LOAD_ERROR.test(error.message);
  const stack = error.stack?.includes(error.message) ? error.stack : [error.message, error.stack].join("\n");
  const details = [
    `aura ${[BUILD_INFO.version, BUILD_COMMIT_SHORT].filter(Boolean).join(" ")}`,
    `Page: ${window.location.pathname}`,
    stack.trim(),
  ].join("\n");

  const copyDetails = async () => {
    try {
      await copyText(details);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // Open, so they can be selected by hand
      setShowDetails(true);
    }
  };

  return (
    <StatusPage
      color="#e5484d"
      posters={[
        <AuraLogo key="left" small className="size-10 opacity-20 grayscale sm:size-12" />,
        <LogoToWarning key="middle" className="size-[1em]" />,
        <AuraLogo key="right" small className="size-10 opacity-20 grayscale sm:size-12" />,
      ]}
      title={notLoaded ? "This page didn't load" : "Something went wrong"}
      description={
        notLoaded
          ? "aura may have been updated or restarted. Reload to get the latest version."
          : "This page ran into a problem. Reloading it often helps."
      }
      actions={
        <>
          <Button size="lg" className="cursor-pointer" onClick={reset}>
            <RotateCw />
            Reload
          </Button>
          <Button asChild variant="outline" size="lg">
            <Link to={homePage.href}>
              <House />
              Go to {homePage.label}
            </Link>
          </Button>
        </>
      }
    >
      <div className="mt-8 w-full max-w-xl overflow-hidden rounded-xl border bg-secondary/40 text-left">
        <div className="flex items-center gap-1 p-1.5">
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={showDetails}
            className="min-w-0 flex-1 cursor-pointer justify-start text-muted-foreground"
            onClick={() => setShowDetails((shown) => !shown)}
          >
            <ChevronDown className={cn("transition-transform duration-200", showDetails && "rotate-180")} />
            {showDetails ? "Hide details" : "Show details"}
          </Button>
          <Button variant="ghost" size="sm" className="cursor-pointer text-muted-foreground" onClick={copyDetails}>
            {copied ? <Check className="text-green-400" /> : <Copy />}
            {copied ? "Copied" : "Copy"}
          </Button>
        </div>
        {showDetails && (
          <pre className="max-h-64 overflow-auto border-t p-3 font-mono text-xs break-words whitespace-pre-wrap text-muted-foreground">
            {details}
          </pre>
        )}
      </div>

      <p className="mt-4 text-sm text-muted-foreground">
        Still happening? Copy the details and{" "}
        <a
          href={ISSUES_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="text-[var(--primary-dynamic)] hover:underline"
        >
          report it on GitHub
        </a>
        .
      </p>
    </StatusPage>
  );
}
