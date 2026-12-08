# Plan 0035: progress

| | |
|---|---|
| **Plan** | [0035-identity.md](0035-identity.md) |
| **Branch** | `identity` in reasonr-auth, reasonr-engine, reasonr-web, reasonr-compiler |
| **Status** | P1, K1 and K2 done 2026-12-08 |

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

## K1. Keycloak — done 2026-12-08

| Repository | What |
|---|---|
| reasonr-engine | `auth: oidc` (`auth.OIDC`, `auth.Issuers`). The issuer, with `{tenant}` at most once: a token's issuer names the tenant; a tenant segment holds letters, digits, `.`, `_`, `-`. Discovery is cached for an hour and keeps the previous document when the issuer is down; JWKS comes per issuer. Authenticators of one scheme combine (`auth.Either`): jwt for external systems and oidc for people. Tests: `TestOIDC` (two realms, keys, issuers, a single issuer), `TestEither` |
| reasonr-auth | Go module `github.com/tycheg/reasonr-auth`, package `keycloak`: `Generate`, `PeopleRoles`, the Admin API (`Apply`, `AddUsers`, `Delete`, `Clients`), `People` (from the engine's portal API), `Seed`. The realm holds: a client per app (`client-jwt` with the engine's `jwks.url`, PKCE S256, redirect `/auth/callback`, back-channel logout, post-logout redirects), people's roles (external systems' roles excluded), a flat `roles` mapper; no self-registration, brute-force protection, access tokens of 5 minutes. `Apply` also opens the user profile: email and names not required (people with only a phone are not stopped to fill them), unmanaged attributes kept for administrators. `cmd/reasonr-auth`: `realm [--check]`, `apply`, `seed`. `env/compose.yaml`: Keycloak 26.8.2 in dev mode at :8180. Tests: `TestGenerate`, `TestSeed`; `TestApply` against a real Keycloak (`REASONR_KEYCLOAK`), each in a realm of its own deleted after (0.3 s). CI starts the compose and sets `REASONR_KEYCLOAK` |

Found on the way:
- A user without an id in a partial import must omit the field: an empty one makes Keycloak fail with a duplicate.
- Keycloak 26's default user profile requires email and names, and stops a sign-in to ask for them (VERIFY_PROFILE). The realm's `Apply` relaxes it.

## K2. The engine's session (BFF) — done 2026-12-08

| Repository | What |
|---|---|
| reasonr-engine | `internal/adapters/http/session`:
- `/auth/login` (state, nonce, PKCE in an encrypted `reasonr_login` cookie, a `back` path on this engine only);
- `/auth/callback` (the code is exchanged with the engine's client assertion, `Signer.Assertion`, ES256; the access token is checked by `oidc`, the ID token by the app's audience and the nonce);
- `/auth/me`, `/auth/logout` (the provider's end-session with `id_token_hint`), `/auth/backchannel-logout`.

The cookie is `reasonr_session`: AES-256-GCM, httpOnly, SameSite=Lax, Secure on https, about 2 KB; it holds the tenant, the client, the refresh and ID tokens, sid, sub and name. Access tokens are cached per instance and refreshed 30 s ahead (a third of a shorter life), one refresh per session. After a rotation, the old refresh token's entry hands the new session to requests still carrying the old cookie. `httpapi.Options.Sessions` sets `Authorization` before every route. CSRF: the cookie counts for GET and HEAD, for requests carrying `X-Reasonr-Session`, and for WebSockets whose Origin is the engine. Configuration: `ingress[].ui.auth.session: { public, key | key_env }`; the key is random in test mode; the engine's key comes from `integrations.auth` (test mode makes one). Tests: `TestSignIn`, `TestRefresh` (parallel requests, a rotation, a refused refresh), `TestBackchannelLogout` (a forged token is refused), `TestLoginChecks`, with `-race` |
| reasonr-web | `Login.session`. `engineSession` (`/auth/me`), `engineSignIn`, `engineSignOut`. A cookie session sends `X-Reasonr-Session` and opens the WebSocket with the `reasonr` subprotocol alone. With no session the runtime shows the app's `SignIn` with a hint, or a button; in test mode the portal also offers "Sign in with an account" (`onAccount`) |

Checked end to end with Keycloak 26.8.2 (compose) and `reasonrd dev` on the pilot:
1. Austin demo, realm applied, 349 users seeded.
2. Portal → Rider → "Sign in with an account" → Keycloak's page → Emma's phone and `demo` → the rider app as Emma Moore.
3. "Sign out" → Keycloak → back, `/auth/me` 401.
4. An administrator's "sign out" of Emma in Keycloak → the engine logs "session ended by the identity provider", and the next request is 401.
