# The birdhouse site

The public page (active birdhouses and their photos) and the admin UI, as
one React app. It's a Cloudflare Worker with static assets, connected to
this repository from the Cloudflare dashboard.

```
src/                 the React app (Vite); built into dist/
public/_headers      security and cache headers for the static files
worker/index.ts      the one path that is code: /api/* is forwarded to the
                     API on Cloud Run. Public reads (device status, photo
                     lists) are kept in Cloudflare's cache for 15 s so
                     visitors don't wake a scaled-to-zero API. If the API
                     doesn't answer, the Worker returns a 503 JSON error
wrangler.jsonc       the Worker's name, the static folder, which paths run
                     the script, and API_ORIGIN
.env.production      build-time settings: VITE_API_BASE_URL=/api and the
                     Google sign-in client id (both public)
```

## Deploying

Cloudflare builds and publishes this folder itself: a push to `main`
updates the site, and other branches get a preview link. There's no
workflow, token or secret in this repository for it.

Set up once in the Cloudflare dashboard (Workers & Pages > Create > import
this repository):

| Setting | Value |
|---|---|
| Project name | `birdhouse-web` (must match `name` in `wrangler.jsonc`) |
| Production branch | `main` |
| Root directory (Path) | `web` |
| Build command | `npm ci && npm run build` |
| Deploy command | `npx wrangler deploy` (the default) |
| Non-production branch deploy command | `npx wrangler versions upload` (the default) |
| Build watch paths | `web/*` (so API changes don't republish the site) |

Then, on the Worker: Settings > Domains & Routes > add your custom domain.
Add that same `https://<domain>` origin to the Google sign-in client's
Authorized JavaScript origins.

No variables are entered in the dashboard: `API_ORIGIN` is in
`wrangler.jsonc` and the build settings are in `.env.production`.

## Running it locally

```bash
npm install
npm run dev          # Vite on :5173, talking to VITE_API_BASE_URL from .env (see .env.example)
```

To run the real Worker (static files plus the /api proxy) against a local API:

```bash
npm run build && npx wrangler dev --var API_ORIGIN:http://localhost:8090
```
