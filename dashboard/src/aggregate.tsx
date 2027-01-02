import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { Analytics } from "./analytics";
import { Button } from "./ui";

const campaignSchema = z.object({
  code: z.string(),
  label: z.string(),
  source: z.string(),
  medium: z.string(),
  total: z.number(),
  first: z.string().nullable(),
  last: z.string().nullable(),
});
const reportSchema = z.object({
  origin: z.string().url(),
  pageviews: z.number(),
  timeline: z.array(z.object({ hour: z.string(), total: z.number() })),
  clicks: z.array(z.object({ label: z.string(), total: z.number() })),
  campaigns: z.array(campaignSchema),
});
type Site = { id: string; name: string; origins: string[] };
type CampaignDraft = { label: string; source: string; medium: string };

function urlFor(origin: string, code: string) {
  const url = new URL("/", origin);
  url.searchParams.set("ap_campaign", code);
  return url.toString();
}

function formatHour(value: string) {
  return new Date(value).toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "UTC",
  });
}

export function AnalyticsMode({ sites }: { sites: Site[] }) {
  const [days, setDays] = useState(7);
  const [draft, setDraft] = useState<CampaignDraft>({
    label: "",
    source: "linkedin",
    medium: "dm",
  });
  const [copyStatus, setCopyStatus] = useState("");
  const [link, setLink] = useState("");
  const client = useQueryClient();
  const report = useQuery({
    queryKey: ["aggregate", days],
    queryFn: async ({ signal }) => {
      const response = await fetch(
        "/api/v2/admin/aggregate?" +
          new URLSearchParams({ days: String(days) }),
        { signal },
      );
      if (response.status === 404) return null;
      if (response.status === 401) location.replace("/login");
      if (!response.ok) throw new Error("Report unavailable");
      return reportSchema.parse(await response.json());
    },
  });
  const create = useMutation({
    mutationFn: async (input: CampaignDraft) => {
      const response = await fetch("/api/v2/admin/campaigns", {
        method: "POST",
        mode: "same-origin",
        referrerPolicy: "same-origin",
        headers: {
          "Content-Type": "application/json",
          "X-AdminPort-Request": "1",
        },
        body: JSON.stringify(input),
      });
      if (response.status === 401) location.replace("/login");
      if (!response.ok) throw new Error("Link could not be created.");
      return z.object({ code: z.string() }).parse(await response.json()).code;
    },
    onSuccess: async (code) => {
      if (report.data) setLink(urlFor(report.data.origin, code));
      setCopyStatus("");
      await client.invalidateQueries({ queryKey: ["aggregate"] });
    },
  });

  async function copy(url: string) {
    setLink(url);
    try {
      await navigator.clipboard.writeText(url);
      setCopyStatus("Link copied.");
    } catch {
      setCopyStatus("Copy the link from the field below.");
    }
  }

  async function share(url: string) {
    setLink(url);
    if (navigator.share) {
      try {
        await navigator.share({ url });
        return;
      } catch (error) {
        if (error instanceof DOMException && error.name === "AbortError")
          return;
      }
    }
    await copy(url);
  }

  if (report.isPending)
    return (
      <main>
        <p role="status">Loading analytics…</p>
      </main>
    );
  if (report.isError)
    return (
      <main>
        <p role="alert">Could not load analytics.</p>
        <Button onClick={() => report.refetch()}>Retry</Button>
      </main>
    );
  if (report.data === null) return <Analytics sites={sites} />;
  const data = report.data;
  const maxViews = Math.max(1, ...data.timeline.map((point) => point.total));
  return (
    <main>
      <div className="flex flex-wrap items-end justify-between gap-4 mb-6">
        <div>
          <h1 className="text-4xl font-semibold">Portfolio analytics</h1>
          <p>{new URL(data.origin).hostname}</p>
        </div>
        <label>
          Time range
          <select
            value={days}
            onChange={(event) => setDays(Number(event.target.value))}
          >
            <option value={1}>Today (UTC)</option>
            <option value={7}>Last 7 days</option>
            <option value={30}>Last 30 days</option>
            <option value={90}>Last 90 days</option>
          </select>
        </label>
      </div>
      <div className="grid gap-4 md:grid-cols-2">
        <section className="panel p-4">
          <h2 className="font-semibold">Pageviews</h2>
          <p className="text-4xl my-2">{data.pageviews.toLocaleString()}</p>
          <p className="text-sm">
            Page loads, including repeat loads. All dates are in UTC.
          </p>
          {data.timeline.length === 0 && (
            <p className="mt-3">No pageviews in this period.</p>
          )}
          <ol className="mt-3 max-h-72 overflow-auto">
            {data.timeline.map(({ hour, total }) => (
              <li
                className="flex items-center justify-between gap-3 py-1"
                key={hour}
              >
                <span className="text-sm">
                  {days === 1 ? formatHour(hour) : hour.slice(0, 10)}
                </span>
                <meter
                  min={0}
                  max={maxViews}
                  value={total}
                  aria-label={String(total) + " pageviews"}
                />
                <span>{total.toLocaleString()}</span>
              </li>
            ))}
          </ol>
        </section>
        <section className="panel p-4">
          <h2 className="font-semibold">Top interactions</h2>
          {data.clicks.length === 0 && (
            <p className="mt-3">No project interactions in this period.</p>
          )}
          <ul className="divide-y divide-[var(--line)] mt-2">
            {data.clicks.map(({ label, total }) => (
              <li className="flex justify-between gap-3 py-2" key={label}>
                <span className="wrap-anywhere">
                  {label.replaceAll("-", " ")}
                </span>
                <span>{total.toLocaleString()}</span>
              </li>
            ))}
          </ul>
        </section>
      </div>
      <section className="panel p-4 mt-5">
        <div className="flex flex-wrap gap-3 justify-between items-center">
          <h2 className="text-xl font-semibold">Campaign links</h2>
          <Button
            variant="outline"
            type="button"
            disabled={create.isPending}
            onClick={() =>
              create.mutate({
                label: "LinkedIn outreach",
                source: "linkedin",
                medium: "dm",
              })
            }
          >
            Quick LinkedIn link
          </Button>
        </div>
        <p className="text-sm mt-2">
          The label stays private. Link requests can include previews or
          scanners.
        </p>
        <form
          className="grid gap-3 sm:grid-cols-3 mt-4"
          onSubmit={(event) => {
            event.preventDefault();
            create.mutate(draft);
          }}
        >
          <label>
            Private campaign label
            <input
              required
              maxLength={100}
              value={draft.label}
              onChange={(e) => setDraft({ ...draft, label: e.target.value })}
            />
          </label>
          <label>
            Source
            <input
              required
              pattern="[a-z][a-z0-9\-]*"
              maxLength={32}
              value={draft.source}
              onChange={(e) => setDraft({ ...draft, source: e.target.value })}
            />
          </label>
          <label>
            Medium
            <input
              required
              pattern="[a-z][a-z0-9\-]*"
              maxLength={32}
              value={draft.medium}
              onChange={(e) => setDraft({ ...draft, medium: e.target.value })}
            />
          </label>
          <Button type="submit" disabled={create.isPending}>
            Create campaign link
          </Button>
        </form>
        {create.isError && (
          <p role="alert">
            Could not create a campaign link. Check the fields and try again.
          </p>
        )}
        {link && (
          <div className="mt-4">
            <label>
              Shareable link
              <input readOnly value={link} onFocus={(e) => e.target.select()} />
            </label>
            <div className="flex gap-2 mt-2">
              <Button variant="outline" onClick={() => void copy(link)}>
                Copy link
              </Button>
              <Button variant="outline" onClick={() => void share(link)}>
                Share
              </Button>
            </div>
            <p role="status">{copyStatus}</p>
          </div>
        )}
        {data.campaigns.length === 0 && (
          <p className="mt-4">No campaign links yet.</p>
        )}
        <ul className="divide-y divide-[var(--line)] mt-4">
          {data.campaigns.map((campaign) => (
            <li
              key={campaign.code}
              className="flex flex-wrap justify-between items-center gap-2 py-3"
            >
              <div>
                <p className="font-semibold">{campaign.label}</p>
                <p className="text-sm">
                  {campaign.source} · {campaign.medium} ·{" "}
                  {campaign.total.toLocaleString()} requests
                </p>
                {campaign.first && campaign.last && (
                  <p className="text-sm">
                    First {formatHour(campaign.first)} · Last{" "}
                    {formatHour(campaign.last)}
                  </p>
                )}
              </div>
              <Button
                variant="outline"
                onClick={() => void share(urlFor(data.origin, campaign.code))}
              >
                Share link
              </Button>
            </li>
          ))}
        </ul>
      </section>
    </main>
  );
}
