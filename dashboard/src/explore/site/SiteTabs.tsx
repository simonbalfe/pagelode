import { type Tab, tabs } from "./tabs";

type Props = { tab: Tab; setTab: (tab: Tab) => void; pageCount: number | null; linkCount: number | null };

export function SiteTabs({ tab, setTab, pageCount, linkCount }: Props) {
  return (
    <nav className="tabs">
      {tabs.map((name) => (
        <button key={name} type="button" className={tab === name ? "active" : ""} onClick={() => setTab(name)}>
          {name}
          {name === "pages" && pageCount !== null && ` (${pageCount})`}
          {name === "links" && linkCount !== null && ` (${linkCount})`}
        </button>
      ))}
    </nav>
  );
}
