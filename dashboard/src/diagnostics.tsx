import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

const schema = z.object({
  cells: z.array(z.object({ x: z.number(), y: z.number(), count: z.number() })),
  metrics: z.array(
    z.object({ metric: z.string(), samples: z.number(), mean: z.number() }),
  ),
});
const kinds = {
  click: "Clicks",
  "dead-click": "Clicks outside interactive elements",
  "repeat-click": "Repeated clicks",
  scroll: "Scroll depth",
  attention: "Time active",
};

export function Diagnostics({
  site,
  from,
  until,
}: {
  site: string;
  from: string;
  until: string;
}) {
  const [open, setOpen] = useState(false);
  const [kind, setKind] = useState("click");
  const [layout, setLayout] = useState("wide");
  const [inputs, setInputs] = useState({ path: "/", zone: "projects" });
  const [selection, setSelection] = useState(inputs);
  const query = new URLSearchParams({
    site,
    from,
    until,
    kind,
    layout,
    ...selection,
  });
  const report = useQuery({
    queryKey: ["diagnostics", site, from, until, kind, layout, selection],
    enabled: open,
    queryFn: async () => {
      const res = await fetch("/api/v1/admin/observations?" + query, {
        mode: "same-origin",
      });
      if (res.status === 401) location.replace("/login");
      if (!res.ok) throw new Error("Diagnostics unavailable");
      return schema.parse(await res.json());
    },
  });
  const cells = report.data?.cells ?? [];
  const histogram = kind === "scroll" || kind === "attention";
  const max = Math.max(1, ...cells.map((cell) => cell.count));
  return (
    <details
      className="panel p-4 mt-4"
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary>Heatmaps and performance</summary>
      <form
        className="grid gap-3 sm:grid-cols-2 mt-4"
        onSubmit={(event) => {
          event.preventDefault();
          setSelection(inputs);
        }}
      >
        <label>
          Route label
          <input
            required
            value={inputs.path}
            onChange={(event) =>
              setInputs({ ...inputs, path: event.target.value })
            }
          />
        </label>
        <label>
          Zone label
          <input
            required
            value={inputs.zone}
            onChange={(event) =>
              setInputs({ ...inputs, zone: event.target.value })
            }
          />
        </label>
        <label>
          Observation
          <select
            value={kind}
            onChange={(event) => {
              const value = event.target.value;
              setKind(value);
              if (value === "scroll" || value === "attention") {
                setInputs({ ...inputs, zone: "page" });
                setSelection({ ...selection, zone: "page" });
              }
            }}
          >
            {Object.entries(kinds).map(([key, value]) => (
              <option key={key} value={key}>
                {value}
              </option>
            ))}
          </select>
        </label>
        <label>
          Layout
          <select
            value={layout}
            onChange={(event) => setLayout(event.target.value)}
          >
            <option value="wide">Wide</option>
            <option value="compact">Compact</option>
          </select>
        </label>
        <button className="underline text-left" type="submit">
          Apply route and zone
        </button>
      </form>
      {report.isError && (
        <p role="alert">
          Diagnostics could not load. Check the route and zone labels.
        </p>
      )}
      {open && report.isPending && <p role="status">Loading diagnostics…</p>}
      {report.data && (
        <>
          {cells.length === 0 ? (
            <p className="mt-3">No cells with at least five samples.</p>
          ) : histogram ? (
            <ul className="mt-4">
              {cells.map((cell) => (
                <li key={cell.y}>
                  {kind === "scroll"
                    ? `Depth band ${cell.y + 1} of 12`
                    : `${(cell.y + 1) * 5} active seconds`}{" "}
                  · {cell.count} samples
                </li>
              ))}
            </ul>
          ) : (
            <table
              className="heatmap mt-4"
              aria-label="Normalized click counts"
            >
              <tbody>
                {Array.from({ length: 12 }, (_, y) => (
                  <tr key={y}>
                    {Array.from({ length: 12 }, (_, x) => {
                      const count =
                        cells.find((cell) => cell.x === x && cell.y === y)
                          ?.count || 0;
                      const level = count ? Math.ceil((count / max) * 5) : 0;
                      return (
                        <td
                          className="heatmap-cell"
                          data-level={level}
                          key={x}
                          aria-label={`Column ${x + 1}, row ${y + 1}: ${count || "suppressed"}`}
                        >
                          {count || "·"}
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <h3 className="font-semibold mt-5">Sampled performance and errors</h3>
          {report.data.metrics.length === 0 && (
            <p>No diagnostic samples in this date range.</p>
          )}
          <ul>
            {report.data.metrics.map((metric) => (
              <li key={metric.metric}>
                {metric.metric.replaceAll("-", " ")} · {metric.samples} samples
                {metric.mean > 0 ? ` · ${metric.mean} ms average` : ""}
              </li>
            ))}
          </ul>
        </>
      )}
    </details>
  );
}
