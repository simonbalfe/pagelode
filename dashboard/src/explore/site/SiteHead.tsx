import { Flag } from "../../shared/Flag";
import type { Site } from "../../types";

export function SiteHead({ site }: { site: Site }) {
  return (
    <div className="site-head">
      <h1>{site.website}</h1>
      {site.final_url && (
        <a href={site.final_url} target="_blank" rel="noreferrer">
          {site.final_url}
        </a>
      )}
      <div className="flags">
        <span className={`status-${site.crawl_status}`}>{site.crawl_status}</span>
        <span>
          live <Flag value={site.is_live} />
        </span>
        <span>
          parked <Flag value={site.is_parked_domain} />
        </span>
        <span>
          js <Flag value={site.has_js_rendering} />
        </span>
        <span>
          antibot <Flag value={site.has_antibot_software} /> {site.antibot_vendor}
        </span>
        <span>
          cloudflare <Flag value={site.has_cloudflare} />
        </span>
        {site.redirect_type && <span>redirect {site.redirect_type}</span>}
        {site.site_language && <span>lang {site.site_language}</span>}
      </div>
      {site.last_error && <div className="error">{site.last_error}</div>}
    </div>
  );
}
