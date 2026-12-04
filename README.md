# birdhouse

My birdhouse camera project, originally written as my capstone project at Appalachian State University.

## Running Locally

### DB

```sh
psql

\c birdhouse
```

### API

```sh
cd ./api
export CONFIG_PATH=..;
export ANTHROPIC_API_KEY=..;
export DB_PASSWORD=..;
export GOOGLE_CLIENT_ID=..;
echo '====================\nfmt' && gofmt -l -d -s -w .&& echo '====================\nrun' && go run ./...
```

### Web

```sh
cd ./web
cp .env.example .env  # set VITE_API_BASE_URL and VITE_GOOGLE_CLIENT_ID
npm install
npm run dev
```

### MQTT Broker

```sh
docker compose up -d
```

## Deploying

```
<your domain>      Cloudflare Worker (web/): the React app, and /api/* forwarded to the API
                    Cloud Run "birdhouse-api" (api/), scales to zero
                    Neon Postgres + GCS uploads bucket
```

- **API**: `api/Dockerfile`, deployed to Cloud Run by `.github/workflows/deploy-api.yml`
  through `jaracah.gcp`'s reusable `deploy-cloudrun.yml`. Its infra (service, bucket,
  secret, IAM) is `jaracah.gcp/stacks/birdhouse`, whose README has the one-time bootstrap
  (Neon, the Google sign-in client, the first apply). Prod settings are
  `api/config/config.prod.json`, plus env from terraform: `DB_HOST`, `DB_USER`, `DB_NAME`,
  `DB_PASSWORD` (Secret Manager), `STORAGE_BUCKET`, `OAUTH_AUDIENCE`.
- **Web**: a Cloudflare Worker (`web/wrangler.jsonc`, `web/worker/index.ts`) that
  Cloudflare builds and deploys from this repo, like koji's site. `web/README.md`
  has the one-time dashboard setup. Built with `VITE_API_BASE_URL=/api`
  (`web/.env.production`), so the browser only talks to its own origin. Public
  GETs (`/devices/status`, `/uploads/latest`, `/uploads/device/*`) are cached at
  the edge for 15 s.
- **No MQTT in prod**: Cloud Run can't hold a subscription while scaled to zero.
  Devices report status with `POST /devices/status` (JSON object, `x-api-key`) and
  poll `GET /commands/pending`. MQTT still works locally when `mqtt` is configured.

The public home page lists **active** birdhouses only (`GET /devices/status`), and
leaves out each device's detection config.

Preview the Worker locally against a local API:

```sh
cd ./web
npm run build && npx wrangler dev --var API_ORIGIN:http://localhost:8090
```
