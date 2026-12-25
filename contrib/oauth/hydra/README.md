# Ory Hydra + gorush OAuth 2.0 stack

A development stack (PostgreSQL, Ory Hydra `v26.2.0`, gorush) for trying
gorush's OAuth 2.0 resource-server mode. Development only: Hydra runs with
`--dev` over plain HTTP.

Follow the step-by-step guide: [docs/oauth/hydra.md](../../../docs/oauth/hydra.md).

```bash
cp .env.example .env    # then set SECRETS_SYSTEM (openssl rand -hex 32)
docker-compose up -d
./setup-clients.sh demo-svc push:send stats:read > demo-svc.env
```

| File                 | Purpose                                                    |
| -------------------- | ---------------------------------------------------------- |
| `docker-compose.yml` | PostgreSQL, Hydra migrations, Hydra and gorush             |
| `.env.example`       | Hydra system secret, gorush image, static token, allowlist |
| `setup-clients.sh`   | Creates one Hydra client per caller service                |
| `verify.sh`          | Runs the whole guide end to end and reports PASS / FAIL    |
