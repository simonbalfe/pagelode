import { createContext, type MouseEvent, type ReactNode, useContext, useEffect, useState } from "react";

export const sections = ["scrapes", "accuracy"] as const;
export type Section = (typeof sections)[number];
export type SubView = "shards" | "batches" | "signals" | "runs";
export type Route = { section: Section; view?: SubView; signal?: string; run?: string };
type Navigate = (route: Route) => void;

function readRoute(): Route {
  const params = new URLSearchParams(window.location.search);
  const requested = params.get("section");
  const viewParam = params.get("view") as SubView | null;
  const signal = params.get("signal") ?? undefined;
  const run = params.get("run") ?? undefined;

  if (requested === "signals") return { section: "accuracy", view: "signals", signal, run };
  if (requested === "runs") return { section: "accuracy", view: "runs", run };
  if (requested === "batches") return { section: "scrapes", view: "batches" };
  if (requested === "shards") return { section: "scrapes", view: "shards" };
  if (requested === "accuracy") {
    return { section: "accuracy", view: viewParam === "runs" ? "runs" : "signals", signal, run };
  }
  return { section: "scrapes", view: viewParam === "batches" ? "batches" : "shards" };
}

function routeURL(route: Route): string {
  const params = new URLSearchParams({ section: route.section });
  if (route.view) params.set("view", route.view);
  if (route.signal) params.set("signal", route.signal);
  if (route.run) params.set("run", route.run);
  return `?${params}`;
}

export function useRoute(): [Route, Navigate] {
  const [route, setRoute] = useState(readRoute);
  useEffect(() => {
    const restore = () => setRoute(readRoute());
    window.addEventListener("popstate", restore);
    return () => window.removeEventListener("popstate", restore);
  }, []);
  const navigate = (next: Route) => {
    window.history.pushState(null, "", routeURL(next));
    setRoute(next);
  };
  return [route, navigate];
}

export const NavigateContext = createContext<Navigate>(() => {});

export function useNavigate(): Navigate {
  return useContext(NavigateContext);
}

export function RouteLink({ to, className, children }: { to: Route; className?: string; children: ReactNode }) {
  const navigate = useNavigate();
  const follow = (event: MouseEvent<HTMLAnchorElement>) => {
    event.stopPropagation();
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.button !== 0) return;
    event.preventDefault();
    navigate(to);
  };
  return (
    <a href={routeURL(to)} className={className} onClick={follow}>
      {children}
    </a>
  );
}
