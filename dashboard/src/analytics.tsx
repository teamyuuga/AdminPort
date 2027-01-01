import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";
import { Journeys } from "./journeys";
import { Diagnostics } from "./diagnostics";

const reportSchema = z.object({
  totals: z.object({
    sessions: z.number(),
    recognized: z.number(),
    returning: z.number(),
    unidentified: z.number(),
    page_views: z.number(),
    interactions: z.number(),
  }),
  includes_archived_counts: z.boolean(),
  breakdowns: z.array(
    z.object({ dimension: z.string(), label: z.string(), count: z.number() }),
  ),
});

const totals = {
  sessions: "Sessions",
  recognized: "Recognized browsers",
  returning: "Returning sessions",
  unidentified: "Unidentified sessions",
  page_views: "Page views",
  interactions: "Interactions",
} as const;

const dimensions = {
  referrer: "Referrers",
  campaign: "Campaigns",
  country: "Countries",
  device: "Devices",
  browser: "Browsers",
  interaction: "Project engagement",
} as const;

function utcDay(offset = 0) {
  return new Date(Date.now() + offset * 86_400_000).toISOString().slice(0, 10);
}

export function Analytics({
  sites,
}: {
  sites: { name: string; id: string; origins: string[] }[];
}) {
  const [choice, setChoice] = useState("");
  const [from, setFrom] = useState(utcDay(-29));
  const [through, setThrough] = useState(utcDay());
  const selectedSite = sites.find((item) => item.id === choice) || sites[0];
  const site = selectedSite?.id;
  const span = Date.parse(through) - Date.parse(from);
  const valid = span >= 0 && span < 90 * 86_400_000;
  const until = valid
    ? new Date(Date.parse(through) + 86_400_000).toISOString().slice(0, 10)
    : "";
  const query = new URLSearchParams({ site: site || "", from, until });
  const url = "/api/v1/admin/analytics?" + query;
  const report = useQuery({
    queryKey: ["analytics", site, from, until],
    enabled: Boolean(site && valid),
    queryFn: async ({ signal }) => {
      const response = await fetch(url, { mode: "same-origin", signal });
      if (response.status === 401) location.replace("/login");
      if (!response.ok) throw new Error("Report unavailable");
      return reportSchema.parse(await response.json());
    },
  });
  const data = report.data;

  return (
    <main>
      <h1 className="text-4xl font-semibold tracking-tight mb-2">Analytics</h1>
      {!site ? (
        <p className="mt-4">
          Add a{" "}
          <a href="/dashboard/sites" className="underline">
            site
          </a>{" "}
          to see its visitor reports.
        </p>
      ) : (
        <>
          <p>Traffic and engagement for one site. Dates are in UTC.</p>
          <div className="grid gap-3 sm:grid-cols-3 mt-6 mb-6">
            <label>
              Site
              <select value={site} onChange={(e) => setChoice(e.target.value)}>
                {sites.map((item) => (
                  <option key={item.id} value={item.id}>
                    {item.name}
                  </option>
                ))}
              </select>
            </label>
            <label>
              From
              <input
                type="date"
                value={from}
                onChange={(e) => setFrom(e.target.value)}
              />
            </label>
            <label>
              Through
              <input
                type="date"
                value={through}
                onChange={(e) => setThrough(e.target.value)}
              />
            </label>
          </div>
          {!valid ? (
            <p role="alert">Choose a date range of up to 90 days.</p>
          ) : report.isPending ? (
            <p role="status">Loading report…</p>
          ) : report.isError ? (
            <p role="alert">
              The report could not load.{" "}
              <button onClick={() => report.refetch()}>Try again</button>
            </p>
          ) : (
            data && (
              <>
                <a className="underline" href={url + "&format=csv"}>
                  Download report CSV
                </a>
                <dl className="grid gap-3 grid-cols-2 md:grid-cols-3 my-5">
                  {(Object.keys(totals) as Array<keyof typeof totals>).map(
                    (key) => (
                      <div className="panel p-4" key={key}>
                        <dt>{totals[key]}</dt>
                        <dd className="text-3xl">
                          {data.totals[key].toLocaleString()}
                        </dd>
                      </div>
                    ),
                  )}
                </dl>
                <p className="text-sm">
                  Recognized browsers count only consented identities still
                  available within the selected period.
                </p>
                {data.includes_archived_counts && (
                  <p className="text-sm">Totals include archived counts. Breakdowns and recognized browsers use retained records.</p>
                )}
                <div className="grid gap-4 sm:grid-cols-2 mt-6">
                  {Object.entries(dimensions).map(([dimension, title]) => {
                    const rows = data.breakdowns.filter(
                      (row) => row.dimension === dimension,
                    );
                    return (
                      <section key={dimension} className="panel p-4">
                        <h2 className="font-semibold mb-2">{title}</h2>
                        {rows.length ? (
                          <ul className="divide-y divide-[var(--line)]">
                            {rows.map(({ label, count }) => (
                              <li
                                className="flex justify-between gap-3 py-2 wrap-anywhere"
                                key={label}
                              >
                                <span>{label}</span>
                                <span>{count.toLocaleString()}</span>
                              </li>
                            ))}
                          </ul>
                        ) : (
                          <p>No data for this date range.</p>
                        )}
                      </section>
                    );
                  })}
                </div>
              </>
            )
          )}
          {valid && (
            <Diagnostics key={site} site={site} from={from} until={until} />
          )}
          {selectedSite?.origins[0] && (
            <Journeys key={site} site={site} origin={selectedSite.origins[0]} />
          )}
        </>
      )}
    </main>
  );
}
