# OAuth 2.0 provider guides

Step-by-step guides for calling gorush with OAuth 2.0 access tokens from a
specific identity provider (IdP). Each guide goes from an empty machine to a
caller service that sends pushes, plus production and troubleshooting notes.

Back to the [OAuth 2.0 reference](../oauth.md), which explains how gorush
verifies tokens, every configuration option, and generic errors. The guides
link to it instead of repeating it.

## Guides

| Provider  | Guide                | Verified with | Runnable stack                                       |
| --------- | -------------------- | ------------- | ---------------------------------------------------- |
| Ory Hydra | [hydra.md](hydra.md) | `v26.2.0`     | [`contrib/oauth/hydra/`](../../contrib/oauth/hydra/) |

Shared by all guides:

- [client-examples.md](client-examples.md): Go, Python and Node.js caller code
  that works with any IdP (token cache, refresh before expiry, retry once on
  `401`, no retry on `403`).

Keycloak, Auth0, Okta and Azure AD have configuration notes in the
[reference](../oauth.md#5-other-idps) until they get a full guide here.

## Guide template

Every `docs/oauth/<provider>.md` uses these sections, in this order, with
headings `## Step N: <title>` so links between guides stay predictable:

| Step | Section                              | Contents                                                                                                                                                                                   |
| ---- | ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 0    | What you'll build and prerequisites  | The end state, the tools needed, and the IdP version the guide was verified with.                                                                                                          |
| 1    | Run the IdP                          | A development setup with a "ready when…" check. Link to the runnable stack in `contrib/oauth/<provider>/` if there is one.                                                                 |
| 2    | Make the IdP issue JWT access tokens | The settings that make access tokens JWTs signed with an asymmetric key, with scopes in a space-separated `scope` string claim.                                                            |
| 3    | Register gorush as an API / audience | How the IdP models gorush's audience, and the exact value to use everywhere.                                                                                                               |
| 4    | Create a client per caller service   | One client-credentials client per service, with only the scopes it needs (`push:send`, `stats:read`).                                                                                      |
| 5    | Configure gorush                     | A table of `issuer` (exact format), `audience`, `required_claims` (value and why), and `allowed_client_ids`. Link to [reference §3](../oauth.md#3-configuration-reference) for the fields. |
| 6    | Get and decode a token by hand       | A `curl` token request and the decoded header and payload, with what to check.                                                                                                             |
| 7    | Call gorush                          | HTTP and gRPC calls, the expected `200`, and the expected `401` / `403` cases.                                                                                                             |
| 8    | Integrate in your service            | A table of token URL, extra token parameters (`TOKEN_PARAMS`) and client authentication method, then a link to [client-examples.md](client-examples.md). No new caller code.               |
| 9    | Production checklist                 | Secrets, TLS, token lifespan, signing key rotation, revoking access, version pinning.                                                                                                      |
| 10   | Troubleshooting                      | IdP-specific symptoms, causes and fixes. Generic errors stay in [reference §8](../oauth.md#8-errors-and-troubleshooting).                                                                  |
| 11   | Cleanup                              | How to remove everything the guide created.                                                                                                                                                |

Style: follow [hydra.md](hydra.md). Use numbered steps, show each command's
real output, and end setup steps with a "ready when…" signal.

### Facts each guide must state

Readers get stuck on these details, and they differ per IdP. State each one
explicitly, checked against a real token:

- [ ] **Issuer string**: the exact `issuer` from the discovery document,
      including whether it has a trailing slash.
- [ ] **Token type**: whether access tokens are JWTs or opaque, and the
      setting that makes them JWTs if they aren't by default. gorush accepts
      JWTs only.
- [ ] **Scope claim**: the claim name and format (`scope` string or `scp`
      array) and how to get a space-separated `scope` string. gorush reads
      only `scope`.
- [ ] **Audience**: how a caller requests gorush's `aud` (`audience`
      parameter, RFC 8707 `resource`, a mapper, an API identifier) and
      whether the IdP enforces an allowlist.
- [ ] **Refresh and ID tokens**: whether they are JWTs signed with the same
      key as access tokens and could pass gorush's `aud` check. This decides
      whether `required_claims` is needed, and which claim to require.
- [ ] **Client ID claim**: whether tokens carry `client_id` (needed for
      `allowed_client_ids`) or only `azp`.
- [ ] **Key rotation**: how to rotate signing keys, whether the old key stays
      published, and confirmation that gorush accepts the new `kid` without a
      restart.

## Adding a provider

1. Copy the section headings above into `docs/oauth/<provider>.md`.
2. If the IdP can run locally, add a runnable stack in
   `contrib/oauth/<provider>/` (compose file, client setup script,
   `.env.example`, short `README.md` pointing at the guide, and a
   `verify.sh` that runs the guide end to end). Follow
   [`contrib/oauth/hydra/`](../../contrib/oauth/hydra/): publish only the
   public port, keep admin APIs inside the compose network, and pin the IdP
   image version.
3. Run every command in the guide and paste the real output. Label anything
   you didn't run "example, not run".
4. Run the [client examples](client-examples.md) against it with the values
   from your Step 8 table, unchanged. If they need code changes, the change
   belongs in `client-examples.md` and must keep working for every guide.
5. Add a row to the [Guides](#guides) table above and to the provider table
   in [reference §4](../oauth.md#4-provider-guides). If the IdP had notes in
   [reference §5](../oauth.md#5-other-idps), replace them with a link to the
   guide.
