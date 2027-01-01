import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { z } from "zod";
import { Button } from "./ui";

const session = z.object({
  id: z.string(),
  started_at: z.string(),
  kind: z.string(),
  device: z.string(),
});
const details = z.object({
  events: z.array(
    z.object({
      at: z.string(),
      name: z.string(),
      path: z.string(),
      label: z.string().optional(),
    }),
  ),
  related: z.array(session),
  more: z.boolean(),
});
const device = z.object({
  id: z.string(),
  kind: z.string(),
  claimed: z.boolean(),
});
const trafficTypes = {
  external: "External visitors",
  owner: "Owner",
  internal: "Testers",
  bot: "Bots",
  suspicious: "Suspicious",
};

async function api(path: string, method = "GET", data?: object) {
  const res = await fetch("/api/v1/admin/" + path, {
    method,
    mode: "same-origin",
    referrerPolicy: "same-origin",
    headers: { "Content-Type": "application/json", "X-AdminPort-Request": "1" },
    body: data ? JSON.stringify(data) : undefined,
  });
  if (res.status === 401) location.replace("/login");
  if (!res.ok) throw new Error("The request could not be completed.");
  return res.status === 204 ? null : res.json();
}

export function Journeys({ site, origin }: { site: string; origin: string }) {
  const [filter, setFilter] = useState("external");
  const [selected, setSelected] = useState("");
  const [invite, setInvite] = useState("");
  const client = useQueryClient();
  const journeyPath =
    "journeys?" + new URLSearchParams({ site, traffic: filter });
  const trafficPath = "traffic?site=" + site;
  const list = useQuery({
    queryKey: ["journeys", site, filter],
    queryFn: async () => session.array().parse(await api(journeyPath)),
  });
  const detail = useQuery({
    queryKey: ["journey", site, filter, selected],
    queryFn: async () =>
      details.parse(await api(journeyPath + "&session=" + selected)),
    enabled: Boolean(selected),
  });
  const registrations = useQuery({
    queryKey: ["traffic", site],
    queryFn: async () => device.array().parse(await api(trafficPath)),
  });
  const add = useMutation({
    mutationFn: async (kind: string) =>
      z
        .object({ invite: z.string() })
        .parse(await api(trafficPath, "POST", { kind })),
    onSuccess: (data) => {
      const url = new URL("/", origin);
      url.hash = new URLSearchParams({
        adminport_device: data.invite,
      }).toString();
      setInvite(url.toString());
      return client.invalidateQueries({ queryKey: ["traffic", site] });
    },
  });
  const revoke = useMutation({
    mutationFn: (id: string) => api(trafficPath + "&id=" + id, "DELETE"),
    onSuccess: () => {
      setInvite("");
      return client.invalidateQueries({ queryKey: ["traffic", site] });
    },
  });
  const reclassify = useMutation({
    mutationFn: async (traffic: string) =>
      z
        .object({ changed: z.number() })
        .parse(
          await api(journeyPath + "&session=" + selected, "PATCH", { traffic }),
        ),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ["journeys", site] });
      void client.invalidateQueries({ queryKey: ["analytics", site] });
      void client.invalidateQueries({ queryKey: ["journey", site] });
    },
  });
  const renderSession = (item: z.infer<typeof session>) => (
    <li key={item.id} className="py-2">
      <button
        className="underline text-left"
        aria-pressed={selected === item.id}
        onClick={() => setSelected(item.id)}
      >
        {new Date(item.started_at).toLocaleString()} · {item.device} ·{" "}
        {item.kind}
      </button>
    </li>
  );
  return (
    <section className="my-6">
      <h2 className="text-2xl font-semibold mb-3">Recent journeys</h2>
      <label>
        Traffic filter
        <select
          value={filter}
          onChange={(event) => {
            setFilter(event.target.value);
            setSelected("");
          }}
        >
          {Object.entries(trafficTypes).map(([key, value]) => (
            <option key={key} value={key}>
              {value}
            </option>
          ))}
        </select>
      </label>
      {list.isError && <p role="alert">Could not load journeys.</p>}
      {list.data?.length === 0 && (
        <p className="mt-2">No sessions for this filter.</p>
      )}
      {list.data?.length ? (
        <ul className="divide-y divide-[var(--line)]">
          {list.data.map(renderSession)}
        </ul>
      ) : null}
      {detail.isError && (
        <p role="alert">Could not load the session timeline.</p>
      )}
      {detail.data && (
        <section className="panel p-4 my-4">
          <h3 className="font-semibold">Session timeline</h3>
          <ol>
            {detail.data.events.map((event, index) => (
              <li key={index}>
                {new Date(event.at).toLocaleTimeString()} ·{" "}
                {event.label || event.name} · {event.path}
              </li>
            ))}
          </ol>
          {detail.data.more && <p>Showing the first 100 events.</p>}
          {["external", "owner", "internal"].includes(filter) && (
            <details className="mt-3">
              <summary>Reclassify linked history</summary>
              <p>
                Applies only while the visitor's consented identity remains
                linked.
              </p>
              <div className="flex flex-wrap gap-2 mt-2">
                {(["external", "owner", "internal"] as const).map((traffic) => (
                  <Button
                    key={traffic}
                    variant="outline"
                    disabled={reclassify.isPending}
                    onClick={() => reclassify.mutate(traffic)}
                  >
                    {trafficTypes[traffic]}
                  </Button>
                ))}
              </div>
              {reclassify.data && (
                <p role="status">{reclassify.data.changed} sessions updated.</p>
              )}
              {reclassify.isError && (
                <p role="alert">Could not reclassify the session.</p>
              )}
            </details>
          )}
          {detail.data.related.length ? (
            <>
              <h4 className="mt-3 font-semibold">Related consented sessions</h4>
              <ul>{detail.data.related.map(renderSession)}</ul>
            </>
          ) : null}
        </section>
      )}
      <details className="panel p-4 mt-4">
        <summary>Exclude your devices and testers</summary>
        <p className="my-3">
          Send a one-use link to the person registering their browser.
        </p>
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => add.mutate("owner")} disabled={add.isPending}>
            Create owner link
          </Button>
          <Button
            onClick={() => add.mutate("internal")}
            disabled={add.isPending}
          >
            Create tester link
          </Button>
        </div>
        {invite && (
          <label>
            Registration link
            <input
              readOnly
              value={invite}
              onFocus={(event) => event.target.select()}
            />
          </label>
        )}
        {(add.isError || revoke.isError || registrations.isError) && (
          <p role="alert">Could not update device exclusions.</p>
        )}
        <ul className="divide-y divide-[var(--line)]">
          {registrations.data?.map((item) => (
            <li
              className="flex items-center justify-between py-2 gap-2"
              key={item.id}
            >
              <span>
                {item.kind === "owner" ? "Owner" : "Tester"} ·{" "}
                {item.claimed ? "Registered" : "Invite pending"}
              </span>
              <Button
                variant="outline"
                onClick={() => revoke.mutate(item.id)}
                disabled={revoke.isPending}
              >
                Revoke
              </Button>
            </li>
          ))}
        </ul>
      </details>
    </section>
  );
}
