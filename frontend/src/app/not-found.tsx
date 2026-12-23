import { ArrowLeft, House } from "lucide-react";

import { Link, useLocation, useNavigate } from "react-router";

import { LogoToZero } from "@/components/shared/logo-morph";
import { StatusPage } from "@/components/shared/status-page";
import { Button } from "@/components/ui/button";

import { useHomePage } from "@/hooks/home-page";

export default function Custom404() {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const homePage = useHomePage();
  // The router counts the pages opened in this tab
  const canGoBack = (window.history.state?.idx ?? 0) > 0;

  return (
    <StatusPage
      color="#f5a524"
      posters={["4", <LogoToZero key="zero" className="size-[1em]" />, "4"]}
      title="Page not found"
      description={
        <>
          There's nothing at <span className="font-medium break-all text-foreground">{pathname}</span>. The link may be
          wrong, or the page has moved.
        </>
      }
      actions={
        <>
          <Button asChild size="lg">
            <Link to={homePage.href}>
              <House />
              Go to {homePage.label}
            </Link>
          </Button>
          {canGoBack && (
            <Button variant="outline" size="lg" className="cursor-pointer" onClick={() => navigate(-1)}>
              <ArrowLeft />
              Go Back
            </Button>
          )}
        </>
      }
    />
  );
}
