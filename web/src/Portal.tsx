// The sign-in portal (plan 0035, §3): for development, tests, demos and
// support. A person chooses an app, an actor type, a role and then a
// person from a list; the portal hands the choice to the runtime, which
// signs in with the test scheme or acts as the person chosen.
import { useEffect, useMemo, useState } from "react";
import { PortalApi, type PeoplePage, type PortalActor, type PortalApp, type PortalMode, type PortalPage, type Person } from "./api";
import "./portal.css";

/** What the person chose: the runtime signs in with it. */
export interface PortalChoice {
  app: string;
  tenant: string;
  mode: PortalMode;
  /**
   * The person: the app's actor type, the session's actor type (the
   * identity actor), the id and who it is; none — a role alone.
   */
  actor?: { type: string; signInAs: string; id: string; label: string };
  /** Static roles added to the session (the identity provider's). */
  roles: string[];
  /** Open the app in a new tab: two people side by side. */
  newTab: boolean;
}

export interface PortalProps {
  /** The engine address; the same origin by default. */
  base?: string;
  /** The app of the address: chosen in advance. */
  app?: string;
  /** The caller's own Authorization: acting as someone needs it. */
  authorization?: string;
  /** The tenant to start in: a demo tenant on a production server. */
  tenant?: string;
  onSignIn(choice: PortalChoice): void;
  /**
   * Sign in to the app chosen with one's own account at the identity
   * provider (the engine keeps sessions); none — not offered.
   */
  onAccount?(app: string): void;
}

/** A role step value: a static role is added, a configurable one filters. */
type RolePick = { kind: "static"; name: string } | { kind: "data"; id: string; name: string } | null;

const roleOnly = "@role";
const recentKey = "reasonr.portal.recent";

export function Portal({ base = "", app: preset, authorization, tenant: start, onSignIn, onAccount }: PortalProps) {
  const api = useMemo(() => new PortalApi(base, authorization), [base, authorization]);
  const [tenant, setTenant] = useState<string | undefined>(start);
  const [page, setPage] = useState<PortalPage | null>(null);
  const [problem, setProblem] = useState("");
  const [appName, setApp] = useState<string | undefined>(preset);
  const [who, setWho] = useState<string | undefined>();
  const [role, setRole] = useState<RolePick>(null);

  useEffect(() => {
    api.page(tenant).then(setPage, (e) => setProblem(String(e instanceof Error ? e.message : e)));
  }, [api, tenant]);

  const found = page?.apps.find((a) => a.name === appName);
  // Acting as someone gives the person no roles and no one new: only people.
  const acting = page?.mode === "actAs";
  const app = found && acting ? { ...found, roles: [], actors: found.actors?.filter((a) => !a.new) } : found;
  const actors = app?.actors ?? [];
  const actor = actors.find((a) => a.type === who);
  // The first actor type of a chosen app is chosen too: usually the only one that matters.
  useEffect(() => {
    if (app && !who) setWho(app.actors?.[0]?.type ?? (app.roles?.length ? roleOnly : undefined));
  }, [app, who]);

  if (problem) return <div className="rr-portal" data-rr="portal"><p className="rr-portal-problem" data-rr="portal:problem">{problem}</p></div>;
  if (!page) return <div className="rr-portal" data-rr="portal">…</div>;

  const choose = (c: Omit<PortalChoice, "tenant" | "mode">) => {
    const full = { ...c, tenant: page.tenant, mode: page.mode };
    remember(full);
    onSignIn(full);
  };
  const pickApp = (name: string) => {
    setApp(name);
    setWho(undefined);
    setRole(null);
  };
  const pickWho = (t: string) => {
    setWho(t);
    setRole(null);
  };
  const staticRoles = role?.kind === "static" ? [role.name] : [];
  const dataRoles = page.roles?.find((r) => r.type === who)?.roles ?? [];

  return (
    <div className="rr-portal" data-rr="portal">
      <header className="rr-portal-head">
        <h1>Sign in</h1>
        <span className="rr-portal-mode">{page.mode === "test" ? "test sign-in" : "acting as someone"}</span>
        {onAccount && (
          <button type="button" className="rr-portal-secondary rr-portal-account" data-rr="portal:account" disabled={!appName}
            title={appName ? undefined : "Choose an app first"} onClick={() => appName && onAccount(appName)}>
            Sign in with an account
          </button>
        )}
        {page.tenants && page.tenants.length > 1 && (
          <label className="rr-portal-tenant">
            Tenant{" "}
            <select data-rr="portal:tenant" value={page.tenant} onChange={(e) => setTenant(e.target.value)}>
              {page.tenants.map((t) => <option key={t} value={t}>{t}</option>)}
            </select>
          </label>
        )}
      </header>
      <Recent tenant={page.tenant} apps={page.apps} onPick={(c) => onSignIn({ ...c, newTab: false })} />
      <div className="rr-portal-steps">
        <Step title="App">
          {page.apps.map((a) => (
            <Choice key={a.name} rr={"portal:app:" + a.name} on={a.name === appName} onClick={() => pickApp(a.name)}
              title={a.title || a.name} note={a.title && a.title !== a.name ? a.name : undefined} />
          ))}
        </Step>
        {app && (
          <Step title="Who">
            {actors.map((a) => (
              <Choice key={a.type} rr={"portal:actor:" + a.type} on={a.type === who} onClick={() => pickWho(a.type)}
                title={a.new ? `${a.title} (identity)` : a.title} note={a.signInAs !== a.type ? `${a.type}, signs in as ${a.signInAs}` : a.type} />
            ))}
            {!!app.roles?.length && (
              <Choice rr="portal:actor:@role" on={who === roleOnly} onClick={() => pickWho(roleOnly)} title="Only a role" note="no actor" />
            )}
          </Step>
        )}
        {app && who && (who === roleOnly || app.roles?.length || dataRoles.length > 0) && (
          <Step title="Role">
            {who !== roleOnly && <Choice rr="portal:role:" on={role === null} onClick={() => setRole(null)} title="Any" />}
            {(app.roles ?? []).map((r) => (
              <Choice key={r} rr={"portal:role:" + r} on={role?.kind === "static" && role.name === r}
                onClick={() => setRole({ kind: "static", name: r })} title={r} note="from the identity provider" />
            ))}
            {who !== roleOnly && dataRoles.map((r) => (
              <Choice key={r.id} rr={"portal:role:" + r.name} on={role?.kind === "data" && role.id === r.id}
                onClick={() => setRole({ kind: "data", id: r.id, name: r.name })} title={r.name} note="given in the app" />
            ))}
          </Step>
        )}
        {app && who === roleOnly && role?.kind === "static" && (
          <Step title="Sign in">
            <SignInButtons onSignIn={(newTab) => choose({ app: app.name, roles: [role.name], newTab })} label={`as ${role.name}`} />
          </Step>
        )}
        {app && actor && (
          <People key={`${page.tenant}/${app.name}/${actor.type}/${role?.kind === "data" ? role.id : ""}`} api={api} tenant={page.tenant} actor={actor}
            role={role?.kind === "data" ? role.id : undefined}
            onPick={(p, newTab) => choose({ app: app.name, roles: staticRoles, newTab,
              actor: { type: actor.type, signInAs: actor.signInAs, id: p.id, label: p.label || p.id.slice(0, 8) } })} />
        )}
      </div>
    </div>
  );
}

function Step({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="rr-portal-step">
      <h2>{title}</h2>
      <div className="rr-portal-list">{children}</div>
    </section>
  );
}

function Choice({ rr, on, onClick, title, note }: { rr: string; on: boolean; onClick(): void; title: string; note?: string }) {
  return (
    <button type="button" className={"rr-portal-choice" + (on ? " rr-portal-on" : "")} data-rr={rr} aria-pressed={on} onClick={onClick}>
      <span className="rr-portal-title">{title}</span>
      {note && <span className="rr-portal-note">{note}</span>}
    </button>
  );
}

function SignInButtons({ onSignIn, label }: { onSignIn(newTab: boolean): void; label: string }) {
  return (
    <div className="rr-portal-signin">
      <button type="button" className="rr-portal-primary" data-rr="portal:signin" onClick={() => onSignIn(false)}>Sign in {label}</button>
      <button type="button" className="rr-portal-secondary" data-rr="portal:newtab" onClick={() => onSignIn(true)}>In a new tab</button>
    </div>
  );
}

/** The people of an actor type: search, the role filter, a page at a time. */
function People({ api, tenant, actor, role, onPick }: {
  api: PortalApi; tenant: string; actor: PortalActor; role?: string; onPick(p: Person, newTab: boolean): void;
}) {
  const [text, setText] = useState("");
  const [items, setItems] = useState<Person[]>([]);
  const [next, setNext] = useState<string | null>(null);
  const [problem, setProblem] = useState("");
  useEffect(() => {
    let live = true;
    const t = setTimeout(() => {
      api.people({ tenant, type: actor.type, role, text }).then((p: PeoplePage) => {
        if (live) (setItems(p.items), setNext(p.next), setProblem(""));
      }, (e) => live && setProblem(String(e instanceof Error ? e.message : e)));
    }, text ? 200 : 0);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [api, tenant, actor.type, role, text]);
  const more = () =>
    next && api.people({ tenant, type: actor.type, role, text, after: next }).then((p) => (setItems((old) => [...old, ...p.items]), setNext(p.next)));
  return (
    <section className="rr-portal-step rr-portal-people">
      <h2>{actor.title}</h2>
      <input className="rr-portal-search" data-rr="portal:search" placeholder="Name, phone, email or id" value={text}
        onChange={(e) => setText(e.target.value)} autoFocus />
      {actor.new && (
        <div className="rr-portal-person rr-portal-new">
          <button type="button" className="rr-portal-pick" data-rr="portal:new" onClick={() => onPick({ id: crypto.randomUUID(), label: "New user" }, false)}>
            <span className="rr-portal-title">A new user</span>
            <span className="rr-portal-note">signs in for the first time</span>
          </button>
        </div>
      )}
      {problem && <p className="rr-portal-problem">{problem}</p>}
      <div className="rr-portal-list">
        {items.map((p) => (
          <div key={p.id} className="rr-portal-person" data-rr={"portal:person:" + p.id}>
            <button type="button" className="rr-portal-pick" onClick={() => onPick(p, false)}>
              <span className="rr-portal-title">{p.label || p.id.slice(0, 8)}</span>
              <span className="rr-portal-note">
                {[p.detail, p.roles?.join(", "), p.id.slice(0, 8)].filter(Boolean).join(" · ")}
              </span>
            </button>
            {p.state && <span className="rr-portal-state">{p.state}</span>}
            <button type="button" className="rr-portal-tab" title="Open in a new tab" aria-label="Open in a new tab" onClick={() => onPick(p, true)}>↗</button>
          </div>
        ))}
        {items.length === 0 && !actor.new && !problem && <p className="rr-portal-empty">No one yet</p>}
      </div>
      {next && <button type="button" className="rr-portal-secondary" data-rr="portal:more" onClick={() => void more()}>More</button>}
    </section>
  );
}

type Remembered = Omit<PortalChoice, "newTab">;

function recent(): Remembered[] {
  try {
    return JSON.parse(localStorage.getItem(recentKey) ?? "[]") as Remembered[];
  } catch {
    return [];
  }
}

function remember(c: PortalChoice) {
  try {
    const { newTab: _, ...r } = c;
    const same = (x: Remembered) => x.app === r.app && x.tenant === r.tenant && x.actor?.id === r.actor?.id && x.roles.join() === r.roles.join();
    localStorage.setItem(recentKey, JSON.stringify([r, ...recent().filter((x) => !same(x))].slice(0, 8)));
  } catch {
    /* no storage — no recent sign-ins */
  }
}

/** The people signed in as lately in this browser, in this tenant. */
function Recent({ tenant, apps, onPick }: { tenant: string; apps: PortalApp[]; onPick(c: Remembered): void }) {
  const list = recent().filter((r) => r.tenant === tenant && apps.some((a) => a.name === r.app));
  if (!list.length) return null;
  return (
    <section className="rr-portal-recent" data-rr="portal:recent">
      <h2>Recent</h2>
      <div className="rr-portal-chips">
        {list.map((r, i) => (
          <button key={i} type="button" className="rr-portal-chip" onClick={() => onPick(r)}>
            {r.actor ? r.actor.label : r.roles.join(", ")} <span className="rr-portal-note">{r.app}{r.actor && r.roles.length ? " · " + r.roles.join(", ") : ""}</span>
          </button>
        ))}
      </div>
    </section>
  );
}
