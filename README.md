# Module: authentication through Keycloak

A ReasonR module (RFC §23.3): it is embedded into a project.

| Part | What it gives |
|---|---|
| `src/contexts/Auth` | Bounded context `Auth`: actor `User` — a Keycloak user (the id is the token's `sub`), their name, query `Me`, screen `MyAccount` |
| `src/apps/Account` | The account app `app(User) Account` |
| `web` | The sign-in portal: npm `@tycheg/reasonr-auth-web` |
| `keycloak`, `cmd/reasonr-auth` | The realm of a tenant from the model, the Admin API, the demo users (Go) |
| `env` | Keycloak for development and the tests (`compose.yaml`) |

Adding it to a project — the model's `reasonr.yaml`:

```yaml
requires:
  github.com/tycheg/reasonr-auth: v0.7.1
```

`reasonr mod download` downloads the module into the module cache and writes `reasonr.lock`; in a local checkout the module can be substituted with a directory (`replace`).

A Keycloak user becomes an actor of the project through an ACL of a project bounded context (RFC §23.2): `actor Auth.User as Customer` — the caller `Auth.User` acts as a customer with the same identifier (example: `examples/taxi/src/contexts/Ordering/auth.acl.rr` of the compiler repository). The project keeps its own user data in its own actor, not in the module's model.

## Keycloak

Keycloak answers who a person is; the model answers what they may do (plan 0035).

- **A realm per tenant.** The realm is generated from the model and never edited by hand. It holds:
  - a client per app;
  - the model's static roles as realm roles;
  - a flat `roles` claim.

  The tenant's administrator gives the static roles in the console of their realm. The same phone in two tenants is two people.
- **The engine checks the tokens.** Authentication type `oidc` reads the tenant from the issuer and finds the keys by the issuer's discovery.
- **The engine keeps the session (BFF):**
  - it signs people in with the authorization code and PKCE, as the app's client;
  - it authenticates to Keycloak by its own key (`private_key_jwt`), with no shared secret;
  - the browser has only an encrypted httpOnly cookie;
  - the engine refreshes the tokens itself;
  - when Keycloak signs a session out, the engine stops serving it (back-channel logout).

`engine.yaml`:

```yaml
auth:
  - type: oidc
    issuer: https://sso.example.com/realms/{tenant}   # a realm per tenant; a fixed issuer for one
    actor: { type: Auth.User }                        # the caller: Auth.User with the id from sub; roles from roles
integrations:
  auth: { key_env: REASONR_INTEGRATIONS_KEY }         # the engine's key: also its key to Keycloak
ingress:
  - type: http
    ui:
      auth:
        session:
          public: https://app.example.com             # the engine as browsers see it: Keycloak redirects here
          key_env: REASONR_SESSION_KEY                # 32 bytes in base64: the cookies' encryption
```

The engine's endpoints are:
- `/auth/login?app=&tenant=&back=&hint=`;
- `/auth/callback`;
- `/auth/me`;
- `/auth/logout?back=`;
- `/auth/backchannel-logout`.

### The tool

```sh
go install github.com/tycheg/reasonr-auth/cmd/reasonr-auth@latest
reasonr-auth realm --tenant acme --engine https://app.example.com src > realm.json   # the realm, for keycloak-config-cli
reasonr-auth realm --check realm.json src                                           # CI: did the model change the realm?
KEYCLOAK_ADMIN_PASSWORD=… reasonr-auth apply --keycloak https://sso.example.com --tenant acme --engine https://app.example.com src
KEYCLOAK_ADMIN_PASSWORD=… reasonr-auth seed --keycloak https://sso.example.com --engine http://localhost:8080 src
```

`seed` reads the people of the engine's sign-in portal (test mode or a demo tenant). It makes them the realm's users with the same ids and one password (`demo`), so the demo data signs in through Keycloak too. The username is:
- the phone or the email;
- otherwise the name with the start of the id.

Each static role gets a user of its name.

### Locally

Nothing in `reasonrd` or the tests starts containers: an environment is services by URL.

```sh
docker compose -f env/compose.yaml up -d                     # Keycloak at http://localhost:8180, admin/admin
KEYCLOAK_ADMIN_PASSWORD=admin reasonr-auth apply --keycloak http://localhost:8180 \
  --engine http://localhost:8080 --internal http://host.docker.internal:8080 src
reasonrd dev --config engine.dev.yaml src                    # with auth oidc and ui.auth.session as above
KEYCLOAK_ADMIN_PASSWORD=admin reasonr-auth seed --keycloak http://localhost:8180 --engine http://localhost:8080 src
```

In test mode the sign-in portal offers both:
- signing in as anyone with the test scheme;
- "Sign in with an account", through Keycloak (Emma: her phone and `demo`).

## The sign-in portal

For development, tests, demos and support. At `/ui/`, or in an app without a session, a person chooses:
1. an app;
2. an actor type;
3. a role;
4. a person from a list, with search.

They then sign in, in this tab or in a new one, so two people can sit side by side.

- **The session** is the one a Keycloak token would give: the identity actor `Auth.User` and static roles. So the ACL paths (`actor Rider = Auth.User`) run as in production.
- **A static role** (`app(…, admin)`) is added to the session.
- **A configurable role** (plan 0029) filters the people by it.
- **An identity type** may sign in as a new user, to try registration.
- **Who may use it:**
  - in test mode (`reasonrd dev`, `--test`) and in demo tenants: anyone;
  - elsewhere: a caller with a role from `impersonation.roles`, who then acts as the person chosen.

The engine gives the data: `GET /app/_portal`, `GET /app/_portal/actors`. The runtime builds of reasonr-web (the built-in bundle and `reasonr-ui`) show the portal component:

```tsx
import { Portal } from "@tycheg/reasonr-auth-web";

<App primitives={primitives} portal={Portal} />
```

A person's label is the actor's first string field (`name`). The second string field (a phone, an email) tells apart people with one name.

The whole plan, with the Keycloak story, is [plan 0035](docs/plans/0035-identity.md).

## Layout

| Directory | What is in it |
|---|---|
| `src/contexts/Auth` | Bounded context `Auth`: actor `User`, query `Me`, screen `MyAccount` |
| `src/apps/Account` | The account app |
| `web` | The sign-in portal (`@tycheg/reasonr-auth-web`): `src/Portal.tsx`, tests in `test/` |
| `keycloak` | The realm generator and Keycloak's Admin API (Go); tests against a Keycloak at `REASONR_KEYCLOAK` |
| `cmd/reasonr-auth` | The tool: `realm`, `apply`, `seed` |
| `env` | Keycloak for development and tests |
| `docs/plans` | Plan 0035: identity and access |
| `reasonr.yaml` | The module: `github.com/tycheg/reasonr-auth` |

## Development

```sh
make tools   # reasonr and reasonrd of the released framework into $(go env GOPATH)/bin
make check   # the portal's types and tests, formatting, reasonr check, the module's acceptance tests on reasonrd
```

A release is a tag `vX.Y.Z`: `reasonr mod download` clones the module at it.
