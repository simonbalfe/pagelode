import { Flag } from "../../shared/Flag";
import type { Link } from "../../types";

export function LinkRow({ link }: { link: Link }) {
  return (
    <tr>
      <td className="url">{link.url_normalized}</td>
      <td>{link.anchor_text}</td>
      <td>{link.region}</td>
      <td>
        <Flag value={link.is_internal} />
      </td>
      <td>{(link.matched_page_types ?? []).join(", ")}</td>
      <td>
        <Flag value={link.selected_for_crawl} />
      </td>
      <td className="num">{link.seen_on_pages}</td>
    </tr>
  );
}
