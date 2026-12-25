import type { Page } from "../../types";

type Props = { page: Page; open: boolean; markdown: string; toggle: () => void };

export function PageRow({ page, open, markdown, toggle }: Props) {
  const types = [page.page_type, ...(page.page_types ?? []).filter((t) => t !== page.page_type)];
  const url = page.final_url || page.requested_url;

  return (
    <>
      <tr className={open ? "selected" : ""} onClick={toggle}>
        <td>{types.join(", ")}</td>
        <td className="url">
          <a href={url} target="_blank" rel="noreferrer" onClick={(e) => e.stopPropagation()}>
            {url}
          </a>
        </td>
        <td>{page.fetch_method}</td>
        <td className="num">{page.http_status ?? ""}</td>
        <td className="num">{page.word_count}</td>
        <td className="num">{page.fetch_ms}</td>
        <td>{page.error ? <span className="error">{page.error}</span> : page.title}</td>
      </tr>
      {open && (
        <tr>
          <td colSpan={7}>
            <pre className="raw">{markdown}</pre>
          </td>
        </tr>
      )}
    </>
  );
}
