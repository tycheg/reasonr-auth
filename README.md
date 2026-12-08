# Module: authentication through Keycloak

A ReasonR module (RFC §23.3): it is embedded into a project.

| Part | What it gives |
|---|---|
| `src/contexts/Auth` | Bounded context `Auth`: actor `User` — a Keycloak user (the id is the token's `sub`), their name, query `Me`, screen `MyAccount` |
| `src/apps/Account` | The account app `app(User) Account` |
| `web` | The sign-in portal: npm `@tycheg/reasonr-auth-web` |

Adding it to a project — the model's `reasonr.yaml`:

```yaml
requires:
  github.com/tycheg/reasonr-auth: v0.7.1
```

`reasonr mod download` downloads the module into the module cache and writes `reasonr.lock`; in a local checkout the module can be substituted with a directory (`replace`).

A Keycloak user becomes an actor of the project through an ACL of a project bounded context (RFC §23.2): `actor Auth.User as Customer` — the caller `Auth.User` acts as a customer with the same identifier (example: `examples/taxi/src/contexts/Ordering/auth.acl.rr` of the compiler repository). The project keeps its own user data in its own actor, not in the module's model.

The module has no Go code: the engine's built-in `jwt` authentication checks Keycloak tokens. The settings in `engine.yaml`:

```yaml
auth:
  - type: jwt
    issuer: https://sso.example.com/realms/taxi                              # the realm is the token issuer
    jwks: https://sso.example.com/realms/taxi/protocol/openid-connect/certs  # the realm's keys
    audience: taxi-web                                                       # the client (aud); not checked when omitted
    actor: { claim: sub, type: Auth.User }
    roles: { claim: realm_access.roles }
```

The caller is actor `Auth.User` with the id from `sub`; the roles are `realm_access.roles` (a model role if the model has exactly one role with that name).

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
| `docs/plans` | Plan 0035: identity and access |
| `reasonr.yaml` | The module: `github.com/tycheg/reasonr-auth` |

## Development

```sh
make tools   # reasonr and reasonrd of the released framework into $(go env GOPATH)/bin
make check   # the portal's types and tests, formatting, reasonr check, the module's acceptance tests on reasonrd
```

A release is a tag `vX.Y.Z`: `reasonr mod download` clones the module at it.
