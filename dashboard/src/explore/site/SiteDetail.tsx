import type { Data, Site } from "../../types";
import { AttributesTab } from "./AttributesTab";
import { LinksTab } from "./LinksTab";
import { PagesTab } from "./PagesTab";
import { SiteHead } from "./SiteHead";
import { SiteTabs } from "./SiteTabs";
import type { Tab } from "./tabs";
import { useSiteDetail } from "./useSiteDetail";
import { useSiteLinks } from "./useSiteLinks";

type Props = { data: Data; site: Site; tab: Tab; setTab: (tab: Tab) => void };

export function SiteDetail({ data, site, tab, setTab }: Props) {
  const { detail, error: detailError } = useSiteDetail(site.company_id);
  const { links, error: linksError } = useSiteLinks(site.company_id);
  const attributes = data.attributes.find((row) => row.company_id === site.company_id);
  const loading = <div className="muted">Loading</div>;
  const savedNote = (
    <div className="muted">
      Pages and links are not kept for saved batches. They are in R2 under <code>batches/{data.batch.id}/</code>.
    </div>
  );

  return (
    <div>
      <SiteHead site={site} />
      <SiteTabs tab={tab} setTab={setTab} pageCount={detail?.pages.length ?? null} linkCount={links?.length ?? null} />

      {detailError && tab !== "links" && <div className="error">{detailError}</div>}
      {tab === "attributes" && (detail ? <AttributesTab row={attributes} evidence={detail.evidence} /> : !detailError && loading)}
      {tab === "pages" && (data.batch.saved ? savedNote : detail ? <PagesTab pages={detail.pages} /> : !detailError && loading)}
      {tab === "links" && (data.batch.saved ? savedNote : linksError ? <div className="error">{linksError}</div> : links ? <LinksTab links={links} /> : loading)}
      {tab === "site" && (detail ? <pre className="raw">{JSON.stringify(detail.site, null, 2)}</pre> : !detailError && loading)}
    </div>
  );
}
