// The engine's sign-in portal API (GET /app/_portal, /app/_portal/actors):
// the apps, who signs in to them, the roles and the people.

/** How the portal signs in as the person chosen. */
export type PortalMode = "test" | "actAs";

export interface PortalPage {
  mode: PortalMode;
  tenant: string;
  /** The tenants the test sign-in reaches; none when acting as someone. */
  tenants?: string[];
  apps: PortalApp[];
  /** The configurable roles of the actor types whose roles are data. */
  roles?: { type: string; roles: { id: string; name: string }[] }[];
}

export interface PortalApp {
  name: string;
  title?: string;
  language?: string;
  actors?: PortalActor[];
  /** The app's static roles: the identity provider gives them. */
  roles?: string[];
}

export interface PortalActor {
  type: string;
  title: string;
  /** The actor type of the session: the identity actor an ACL names. */
  signInAs: string;
  /** An identity: one may sign in as a new one, with no records yet. */
  new?: boolean;
  /** The roles are data: the people are filtered by them. */
  configurable?: boolean;
}

export interface Person {
  id: string;
  label?: string;
  detail?: string;
  state?: string;
  roles?: string[];
}

export interface PeoplePage {
  items: Person[];
  next: string | null;
}

export class PortalApi {
  constructor(
    readonly base: string,
    /** The caller's own Authorization: acting as someone needs it. */
    readonly authorization?: string,
  ) {}

  private async get<T>(path: string, q: Record<string, string | undefined>): Promise<T> {
    const params = new URLSearchParams();
    for (const [k, v] of Object.entries(q)) if (v) params.set(k, v);
    const qs = params.toString();
    const headers: Record<string, string> = {};
    if (this.authorization) headers.Authorization = this.authorization;
    const resp = await fetch(`${this.base}${path}${qs ? "?" + qs : ""}`, { headers });
    if (!resp.ok) throw new Error(`${resp.status} ${(await resp.text()).trim()}`);
    return (await resp.json()) as T;
  }

  page(tenant?: string): Promise<PortalPage> {
    return this.get("/app/_portal", { tenant });
  }

  people(q: { tenant: string; type: string; role?: string; text?: string; after?: string }): Promise<PeoplePage> {
    return this.get("/app/_portal/actors", { ...q, limit: "30" });
  }
}
