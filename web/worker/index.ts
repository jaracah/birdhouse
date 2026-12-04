// Cloudflare Worker for the birdhouse site: static assets for the React app,
// plus /api/* forwarded to the API on Cloud Run. One hostname means no CORS
// and no Cloud Run domain mapping, and it lets the edge answer the public
// reads so casual visitors don't wake a scaled-to-zero API.
//
// Only /api and /api/* run this code (run_worker_first in wrangler.jsonc);
// every other path is served straight from the assets, with unknown paths
// falling back to index.html for client-side routing.

interface Env {
  ASSETS: Fetcher;
  // Cloud Run service URL; a `var` in wrangler.jsonc.
  API_ORIGIN: string;
}

// Public, unauthenticated GETs worth caching at the edge. Short TTL: the
// status list shows "online" and "last seen", and the admin device page
// polls the same route every 15 s.
const CACHEABLE = [/^\/devices\/status$/, /^\/uploads\/latest$/, /^\/uploads\/device\/[^/]+$/];
const CACHE_SECONDS = 15;

export default {
  async fetch(request, env, ctx): Promise<Response> {
    const url = new URL(request.url);
    if (url.pathname === "/api" || url.pathname.startsWith("/api/")) {
      return proxyAPI(request, env, ctx, url);
    }
    return env.ASSETS.fetch(request);
  },
} satisfies ExportedHandler<Env>;

async function proxyAPI(request: Request, env: Env, ctx: ExecutionContext, url: URL): Promise<Response> {
  if (!env.API_ORIGIN) {
    return unavailable();
  }

  const path = url.pathname.slice("/api".length) || "/";
  const target = new URL(path + url.search, env.API_ORIGIN);

  const cacheable =
    request.method === "GET" &&
    !request.headers.has("authorization") &&
    !request.headers.has("x-api-key") &&
    CACHEABLE.some((re) => re.test(path));

  const cache = caches.default;
  const cacheKey = new Request(url.toString(), { method: "GET" });
  if (cacheable) {
    const hit = await cache.match(cacheKey);
    if (hit) return hit;
  }

  const headers = new Headers(request.headers);
  headers.delete("host");
  headers.delete("cookie"); // the API is token-based; never forward site cookies
  headers.set("x-forwarded-host", url.host);
  headers.set("x-forwarded-proto", url.protocol.replace(":", ""));

  const hasBody = request.method !== "GET" && request.method !== "HEAD";
  let upstream: Response;
  try {
    upstream = await fetch(target, {
      method: request.method,
      headers,
      body: hasBody ? request.body : null,
      redirect: "manual",
    });
  } catch {
    return unavailable();
  }

  if (!cacheable || upstream.status !== 200) {
    return upstream;
  }

  const response = new Response(upstream.body, upstream);
  response.headers.set("cache-control", `public, max-age=${CACHE_SECONDS}`);
  ctx.waitUntil(cache.put(cacheKey, response.clone()));
  return response;
}

// The API didn't answer (mid-deploy, or a cold start that failed). Same
// error shape the API uses, so the app's fetch wrapper shows it as-is.
function unavailable(): Response {
  return Response.json(
    { error: "The birdhouse API is unavailable right now. Try again in a minute." },
    { status: 503, headers: { "cache-control": "no-store", "retry-after": "60" } },
  );
}
