import type { Site } from "../../types";

const flags: [string, (s: Site) => boolean | null][] = [
  ["is_live", (s) => s.is_live],
  ["is_parked_domain", (s) => s.is_parked_domain],
  ["has_js_rendering", (s) => s.has_js_rendering],
  ["has_antibot_software", (s) => s.has_antibot_software],
  ["has_cloudflare", (s) => s.has_cloudflare],
];

export function PhaseOneFlags({ sites }: { sites: Site[] }) {
  return (
    <section>
      <h2>Phase 1 flags</h2>
      <table>
        <thead>
          <tr>
            <th>Flag</th>
            <th className="num">Yes</th>
            <th className="num">No</th>
            <th className="num">Unknown</th>
          </tr>
        </thead>
        <tbody>
          {flags.map(([name, get]) => (
            <tr key={name}>
              <td>{name}</td>
              <td className="num">{sites.filter((s) => get(s) === true).length}</td>
              <td className="num">{sites.filter((s) => get(s) === false).length}</td>
              <td className="num">{sites.filter((s) => get(s) === null || get(s) === undefined).length}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
