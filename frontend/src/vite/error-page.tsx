import GlobalError from "@/app/error";

import { isRouteErrorResponse, useRouteError } from "react-router";

const toError = (error: unknown) => {
  if (error instanceof Error) return error;
  if (isRouteErrorResponse(error)) return new Error(`${error.status} ${error.statusText}`.trim());
  return new Error(String(error ?? "Unknown error"));
};

// ErrorPage shows app/error.tsx when a page fails. Reload loads the page again.
export function ErrorPage() {
  const error = useRouteError();
  return <GlobalError error={toError(error)} reset={() => window.location.reload()} />;
}
