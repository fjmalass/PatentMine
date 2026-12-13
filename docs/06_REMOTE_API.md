# Remote API access (iPad / VPN)

PatentMine’s HTTP API (`patentmine api`) is a thin client to the daemon. For remote use:

## 1. Start processes

```bash
patentmine serve
patentmine api --addr 0.0.0.0:18080 --web-dir ./web/dist
```

## 2. Authentication

Set a shared secret:

```bash
export PATENTMINE_API_TOKEN="your-long-random-token"
```

Clients send `Authorization: Bearer <token>` on every request except `GET /healthz`.

`EventSource` (`GET /events`) cannot set headers; pass the same token as `?token=` on that URL only.

## 3. CORS (browser / iPad Safari)

```bash
export PATENTMINE_API_CORS_ORIGINS="https://your-host.example,http://127.0.0.1:5173"
```

## 4. TLS

**Recommended:** terminate TLS with Caddy in front of a **localhost-only** API:

```bash
patentmine api --addr 127.0.0.1:18080 --web-dir ./web/dist
```

Use the repo Caddyfile at [`deploy/Caddyfile`](../deploy/Caddyfile). It splits
handles so they are not one open pipe:

| Handle | Who may call | Notes |
|---|---|---|
| `/healthz` | anyone | liveness only; no token |
| `/metrics*` | loopback (and optional `PATENTMINE_METRICS_ALLOW`) | `/metrics` and `/metricsz` stay off the public net |
| `/ui*` | anyone | SPA; API token stays in Settings / `Authorization` |
| `/events` | API token (`?token=` — EventSource cannot set headers) | SSE; logs redact `token` |
| everything else | `Authorization: Bearer` (enforced by `patentmine api`) | REST; logs drop `Authorization` |

```bash
export PATENTMINE_HOST=your-host.example
export CADDY_ACME_EMAIL=you@example.com
caddy run --config deploy/Caddyfile
```

If Prometheus is not on the same host, add its address to the `/metrics*`
`remote_ip` list in that file.

Each request gets `X-Request-ID` (also forwarded to the API) so a 401 and the
Caddy JSON log line can be matched without dumping secrets.

**Optional:** direct TLS on the API process instead of Caddy:

```bash
export PATENTMINE_API_TLS_CERT=/path/to/fullchain.pem
export PATENTMINE_API_TLS_KEY=/path/to/privkey.pem
```

## 5. Web UI

Build the SPA:

```bash
cd web && npm install && npm run build
```

Open `https://your-host:18080/ui/` (hash routes under `#/`).

Store the API token under **Settings** in the UI (localStorage).

Do not use a single `reverse_proxy` of the whole site. That would publish
`/metricsz` and log bearer tokens. The handle table above is the policy.
