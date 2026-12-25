import { BatchesView } from "./BatchesView";
import { useQuality } from "./quality/useQuality";
import { NavigateContext, type Route, RouteLink, type Section, sections, useRoute } from "./route";
import { RunsView } from "./runs/RunsView";
import { ShardsView } from "./shards/ShardsView";
import { SignalDetail } from "./signals/SignalDetail";
import { SignalsView } from "./signals/SignalsView";

const sectionLabel: Record<Section, string> = {
  scrapes: "Scrapes",
  accuracy: "Accuracy",
};

function SubNav({ children }: { children: React.ReactNode }) {
  return (
    <div style={{ display: "flex", gap: 8, padding: "10px 24px 0", borderBottom: "1px solid #e4e4e7" }}>
      {children}
    </div>
  );
}

function SubTab({ to, active, label }: { to: Route; active: boolean; label: string }) {
  return (
    <RouteLink
      to={to}
      className={active ? "active" : ""}
      {...({} as object)}
    >
      <span
        style={{
          display: "inline-block",
          padding: "6px 12px",
          fontWeight: active ? 700 : 500,
          color: active ? "#0b0b0b" : "#52525b",
          borderBottom: active ? "2px solid #0b0b0b" : "2px solid transparent",
        }}
      >
        {label}
      </span>
    </RouteLink>
  );
}

function ScrapesSection({ route }: { route: Route }) {
  const view = route.view === "batches" ? "batches" : "shards";
  return (
    <>
      <SubNav>
        <SubTab to={{ section: "scrapes", view: "shards" }} active={view === "shards"} label="Live Shards (1M+)" />
        <SubTab to={{ section: "scrapes", view: "batches" }} active={view === "batches"} label="Test Batches & Site Inspector" />
      </SubNav>
      {view === "batches" ? <BatchesView /> : <ShardsView />}
    </>
  );
}

function AccuracySection({ route }: { route: Route }) {
  const { quality, error } = useQuality();
  const view = route.view === "runs" ? "runs" : "signals";
  return (
    <>
      <SubNav>
        <SubTab to={{ section: "accuracy", view: "signals" }} active={view === "signals"} label="By Signal" />
        <SubTab to={{ section: "accuracy", view: "runs" }} active={view === "runs"} label="Audit Provenance" />
      </SubNav>
      {error ? (
        <div className="empty">Could not load: {error}</div>
      ) : !quality ? (
        <div className="empty">Loading</div>
      ) : view === "runs" ? (
        <RunsView key={route.run ?? ""} quality={quality} runId={route.run} />
      ) : route.signal ? (
        <SignalDetail key={route.signal} quality={quality} name={route.signal} runId={route.run} />
      ) : (
        <SignalsView quality={quality} />
      )}
    </>
  );
}

export function App() {
  const [route, navigate] = useRoute();

  return (
    <NavigateContext.Provider value={navigate}>
      <div className="app">
        <nav className="nav">
          <strong>QuickEnrich</strong>
          {sections.map((name) => (
            <RouteLink key={name} to={{ section: name }} className={name === route.section ? "active" : ""}>
              {sectionLabel[name]}
            </RouteLink>
          ))}
          <span className="detector">
            Detector <code>{__DETECTOR__.version}</code>
          </span>
          <a href="/logout">Log out</a>
        </nav>
        <div className="section">
          {route.section === "accuracy" ? <AccuracySection route={route} /> : <ScrapesSection route={route} />}
        </div>
      </div>
    </NavigateContext.Provider>
  );
}
