# Plan 0035: progress

| | |
|---|---|
| **Plan** | [0035-identity.md](0035-identity.md) |
| **Branch** | `identity` in reasonr-auth, reasonr-engine, reasonr-web, reasonr-compiler |

## P1. The sign-in portal — done 2026-12-08

| Repository | What |
|---|---|
| reasonr-engine | `GET /app/_portal` and `GET /app/_portal/actors` in the app API (`appapi/portal.go`). Apps and their actor types, each with the identity actor it signs in as (the ACL's `actor Rider = Auth.User`, from `TypeInfo.Callers`). Static roles; the tenant's configurable roles (a role type is one with a `set<Permission>` field; the actor's roles field is a set of its ids). People: label, detail, state of the first machine, roles; filters by role and text; pages. Access: test mode and demo tenants for anyone (the test scheme counts as no credentials), otherwise a caller the impersonator allows (`ports.Impersonator.May`). `/app/_login` says `portal` and the demo tenants. The main store reads through `appapi.Options.Reader` (the `ingress.ui` wiring passes `Deps.State`). Tests: `TestPortal`, `TestPortalAccess` on `testdata/portal` |
| reasonr-auth | `web/`: npm `@tycheg/reasonr-auth-web` 0.7.3, the `Portal` component with its own styles (light and dark, phone width). App → who → role → person; a role alone; a new user of an identity type; the recent sign-ins in `localStorage`; a new tab; tenants; in acting mode, people only. 10 tests (vitest). `make check` runs them; CI sets up Node |
| reasonr-web | `App` takes `portal` and shows it at `/ui/` and for an app without a session (test mode, demo tenants, a caller who acts as others). `signInAs` turns a choice into a test session (the identity actor, static roles, the tenant), or acting as the person; in this tab or a new one. `openSignedIn` hands a session to a new tab: the session handed over wins over a copied sessionStorage, and the copy's acting goes. The built-in bundle and the `reasonr-ui` entry pass the portal; React is deduplicated. 8 runtime tests |
| reasonr-compiler | RFC §31 (10-default-engine): the sign-in paragraph |

Checked on the pilot's demo data (`reasonrd dev`, Austin):
- Office → Employee → Dispatcher → an employee;
- Rider → search "emma moore" → Emma signs in to the rider app as `Auth.User`.

Release notes for 0.7.3: publish `@tycheg/reasonr-auth-web` before reasonr-web, whose `app` and `vite` packages depend on it. Locally, `node_modules/@tycheg/reasonr-auth-web` in reasonr-web links to `../reasonr-auth/web`.
