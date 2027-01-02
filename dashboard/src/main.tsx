import "../../web/theme.js";
import { useState, useRef, useLayoutEffect } from "react";
import { createRoot } from "react-dom/client";
import {
  QueryClient,
  QueryClientProvider,
  useQuery,
  useMutation,
} from "@tanstack/react-query";
import {
  useReactTable,
  getCoreRowModel,
  type ColumnDef,
} from "@tanstack/react-table";
import { Plus, Globe2, Search, ArrowUpRight, X, Trash2 } from "lucide-react";
import { z } from "zod";
import { Button } from "./ui";
import { AnalyticsMode } from "./aggregate";
import "./style.css";

const modes = {
  disabled: "Disabled",
  session: "Session only",
  consent: "With consent",
  external: "External consent",
};
const schema = z.object({
  id: z.string(),
  name: z.string(),
  origins: z.array(z.string()),
  tracking_mode: z.enum(["disabled", "session", "consent", "external"]),
  event_days: z.number(),
  visitor_days: z.number(),
  session_days: z.number(),
});
type Site = z.infer<typeof schema>;
const client = new QueryClient({
  defaultOptions: { queries: { retry: false } },
});
const url = "/api/v1/admin/sites";
const errors: Record<string, string> = {
  invalid_origins:
    "Enter 1–20 different HTTPS origins, one per line, without paths or wildcards.",
  invalid_retention:
    "Check the day limits. Sessions must last at least as long as events.",
  invalid_name: "Use a site name of 1–120 characters.",
  site_not_found: "This site no longer exists. Refresh the list.",
};
async function api(path = "", method = "GET", body?: unknown) {
  const res = await fetch(url + path, {
    method,
    mode: "same-origin",
    referrerPolicy: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json", "X-AdminPort-Request": "1" },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (res.status === 401) location.replace("/login");
  if (res.status === 204) return;
  const data = await res.json();
  if (!res.ok)
    throw Error(
      errors[data.error] ??
        "Could not complete the request. Refresh and try again.",
    );
  return data;
}
type Editor = { site?: Site; remove?: boolean };
function EditorPanel({ editor, close }: { editor: Editor; close: () => void }) {
  const { site, remove } = editor;
  const save = useMutation({
    mutationFn: (form: FormData) => {
      if (remove && site) return api("/" + site.id, "DELETE");
      return api(site ? "/" + site.id : "", site ? "PUT" : "POST", {
        name: form.get("name"),
        origins: String(form.get("origins")).trim().split(/\r?\n/),
        tracking_mode: form.get("mode") ?? "disabled",
        visitor_days: Number(form.get("visitor_days")),
        event_days: Number(form.get("event_days")),
        session_days: Number(form.get("session_days")),
      });
    },
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["sites"] });
      close();
    },
  });
  const dialog = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const element = dialog.current!;
    element.showModal();
    return () => element.close();
  }, []);
  return (
    <dialog
      ref={dialog}
      aria-labelledby="editor-title"
      aria-describedby="editor-description"
      onCancel={(e) => {
        e.preventDefault();
        if (!save.isPending) close();
      }}
      className="panel m-auto w-[min(92vw,32rem)] max-h-[90dvh] overflow-auto p-6 shadow-xl backdrop:bg-black/55 text-inherit"
    >
      <div className="flex justify-between items-center">
        <h2 id="editor-title" className="text-2xl font-semibold">
          {remove ? "Delete site?" : site ? "Site settings" : "Add site"}
        </h2>
        <button onClick={close} disabled={save.isPending} aria-label="Close">
          <X size={20} />
        </button>
      </div>
      <p id="editor-description" className="mt-2 mb-5">
        {remove
          ? "Deleting " +
            site?.name +
            " permanently removes its settings and associated analytics."
          : site
            ? "Set the policy for this site. The tracker is not available yet."
            : "Tracking starts disabled. Add the exact website origins you own."}
      </p>
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(new FormData(e.currentTarget));
        }}
      >
        {!remove && (
          <>
            <label>
              Site name
              <input
                name="name"
                required
                maxLength={120}
                defaultValue={site?.name}
                placeholder="My portfolio"
              />
            </label>
            <label>
              HTTPS origins · one per line
              <textarea
                name="origins"
                required
                rows={3}
                defaultValue={site?.origins.join("\n")}
                placeholder="https://example.com"
              />
            </label>
            {site && (
              <label>
                Tracking policy
                <select name="mode" defaultValue={site.tracking_mode}>
                  {Object.entries(modes).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <fieldset>
              <legend>Retention in days</legend>
              <div className="grid grid-cols-3 gap-3 mt-2">
                {(["visitor_days", "event_days", "session_days"] as const).map(
                  (k, i) => (
                    <label key={k}>
                      {["Visitors", "Events", "Sessions"][i]}
                      <input
                        required
                        type="number"
                        min={1}
                        max={i === 2 ? 730 : 365}
                        name={k}
                        defaultValue={site?.[k] ?? [180, 180, 365][i]}
                      />
                    </label>
                  ),
                )}
              </div>
            </fieldset>
            {site && <p className="text-xs break-all">Site ID · {site.id}</p>}
          </>
        )}
        {save.error && <div role="alert">{save.error.message}</div>}
        <div className="flex gap-2 justify-end">
          <Button
            variant="outline"
            type="button"
            disabled={save.isPending}
            onClick={close}
          >
            Cancel
          </Button>
          <Button
            variant={remove ? "danger" : "default"}
            disabled={save.isPending}
          >
            {save.isPending
              ? "Saving…"
              : remove
                ? "Delete permanently"
                : site
                  ? "Save changes"
                  : "Add site"}
          </Button>
        </div>
      </form>
    </dialog>
  );
}
const columns: ColumnDef<Site>[] = [
  { accessorKey: "name" },
  { accessorKey: "origins" },
];
function App() {
  const [editor, setEditor] = useState<Editor | null>(null);
  const [filter, search] = useState("");
  const sites = useQuery({
    queryKey: ["sites"],
    queryFn: async () => schema.array().parse(await api()),
  });
  const table = useReactTable({
    data: sites.data ?? [],
    columns,
    getCoreRowModel: getCoreRowModel(),
  });
  if (location.pathname === "/dashboard/analytics") {
    if (sites.isPending) return <main role="status">Loading sites…</main>;
    if (sites.isError)
      return (
        <main role="alert">Could not load sites. Refresh to try again.</main>
      );
    return <AnalyticsMode sites={sites.data} />;
  }
  const rows = table
    .getRowModel()
    .rows.filter(({ original: s }) =>
      [s.name, ...s.origins]
        .join(" ")
        .toLowerCase()
        .includes(filter.trim().toLowerCase()),
    );
  return (
    <main>
      <div className="flex flex-wrap justify-between gap-4 items-center mb-8">
        <div>
          <h1 className="text-4xl font-semibold tracking-tight mb-2">Sites</h1>
          <p>Manage website origins and privacy settings.</p>
        </div>
        <Button onClick={() => setEditor({})}>
          <Plus size={18} />
          Add site
        </Button>
      </div>
      {sites.isPending ? (
        <p role="status">Loading sites…</p>
      ) : sites.isError ? (
        <div role="alert">
          Could not load sites.{" "}
          <button onClick={() => sites.refetch()}>Try again</button>
        </div>
      ) : !sites.data?.length ? (
        <section className="panel flex items-center flex-col text-center px-5 py-16 gap-3">
          <Globe2 className="icon" size={52} strokeWidth={1.4} />
          <h2 className="text-xl font-semibold">Add your first website</h2>
          <p>
            Start with a name and an HTTPS origin.
            <br />
            Tracking stays off until you change the policy.
          </p>
          <Button
            className="mt-3"
            variant="outline"
            onClick={() => setEditor({})}
          >
            Add website <ArrowUpRight size={16} />
          </Button>
        </section>
      ) : (
        <>
          <label className="relative block mb-4">
            <Search size={18} className="absolute left-3 top-3" />
            <input
              className="pl-10"
              type="search"
              aria-label="Search sites"
              placeholder="Search by name or origin"
              value={filter}
              onChange={(e) => search(e.target.value)}
            />
          </label>
          <section className="panel divide-y divide-[var(--line)]">
            {!rows.length && <p className="p-6">No matching sites.</p>}
            {rows.map(({ original: s }) => (
              <article
                key={s.id}
                className="flex gap-4 p-5 items-center flex-wrap"
              >
                <Globe2 size={24} className="icon" />
                <div className="flex-1 min-w-36 wrap-anywhere">
                  <h2 className="font-semibold">{s.name}</h2>
                  {s.origins.map((o) => (
                    <p className="text-sm" key={o}>
                      {o}
                    </p>
                  ))}
                </div>
                <span className="badge">{modes[s.tracking_mode]}</span>
                <Button
                  variant="outline"
                  onClick={() => setEditor({ site: s })}
                >
                  Edit
                </Button>
                <button
                  className="p-2"
                  aria-label={"Delete " + s.name}
                  onClick={() => setEditor({ site: s, remove: true })}
                >
                  <Trash2 size={17} />
                </button>
              </article>
            ))}
          </section>
        </>
      )}
      {editor && <EditorPanel editor={editor} close={() => setEditor(null)} />}
    </main>
  );
}
createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={client}>
    <App />
  </QueryClientProvider>,
);
