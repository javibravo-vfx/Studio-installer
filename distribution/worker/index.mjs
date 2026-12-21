// Public version metadata; authenticated ZIP streaming. The only GitHub token
// is a secret of this Worker (Contents: read on Studio-Updates only).
const apps = new Set(["addon-max2all", "addon-drivinglab", "addon-studiooutliner"]);
const versionPattern = /^\d+(?:\.\d+){1,3}$/;
const noStore = { "Cache-Control": "no-store" };
const json = (obj, status = 200) => Response.json(obj, {status, headers: noStore});
const fail = (status, error) => json({error}, status);

async function authorized(request, env) {
  const key = request.headers.get("Authorization")?.match(/^Bearer ([A-Za-z0-9_-]{32,256})$/)?.[1];
  const expected = env.OWNER_KEY_SHA256;
  if (!key || !/^[a-f0-9]{64}$/.test(expected || "")) return false;
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(key)));
  const hex = Array.from(digest, b => b.toString(16).padStart(2,"0")).join("");
  let diff = 0;
  for (let i=0; i<64; i++) diff |= hex.charCodeAt(i) ^ expected.charCodeAt(i);
  return diff === 0;
}

function github(env, path, accept = "application/vnd.github+json") {
  if (!env.GITHUB_READ_TOKEN || !/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(env.DISTRIBUTION_REPO || "")) {
    throw new Error("service not configured");
  }
  return fetch("https://api.github.com/repos/" + env.DISTRIBUTION_REPO + path, {
    headers: {
      "Authorization": "Bearer " + env.GITHUB_READ_TOKEN,
      "Accept": accept,
      "User-Agent": "Studio-Updates",
      "X-GitHub-Api-Version": "2022-11-28",
    },
    redirect: "manual",
  });
}

async function metadata(env, app) {
  const res = await github(env, "/contents/catalog/" + app + ".json", "application/vnd.github.raw+json");
  if (res.status === 404) return null;
  if (!res.ok) throw new Error("catalog unavailable");
  const m = await res.json();
  if (m.app !== app || !versionPattern.test(m.version) || !Number.isSafeInteger(m.asset_id) || m.asset_id <= 0 ||
      !Number.isSafeInteger(m.size) || m.size <= 0 || !/^[a-f0-9]{64}$/.test(m.sha256)) throw new Error("invalid metadata");
  return m;
}

async function asset(env, m) {
  let result = await github(env, "/releases/assets/" + m.asset_id, "application/octet-stream");
  if ([301,302,303,307,308].includes(result.status)) {
    const loc = result.headers.get("Location");
    if (!loc) throw new Error("missing artifact location");
    const u = new URL(loc);
    // Never transfer the GitHub Authorization header to its signed storage URL,
    // and do not follow arbitrary or repeated redirects.
    if (u.protocol !== "https:" || u.username || u.password || u.port ||
        !["release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com"].includes(u.hostname))
      throw new Error("unexpected artifact location");
    result = await fetch(u.toString(), {redirect:"manual"});
  }
  if (!result.ok || !result.body || result.headers.get("Content-Type")?.includes("json")) throw new Error("asset unavailable");
  return new Response(result.body, {status: 200, headers: {
    ...noStore, "Content-Type": "application/zip", "Content-Length": String(m.size),
    "X-Content-Type-Options": "nosniff",
  }});
}

export async function handle(request, env) {
  try {
    if (request.method !== "GET") return fail(405, "method not allowed");
    const parts = new URL(request.url).pathname.split("/");
    if (parts.length === 3 && parts[1] === "v1" && parts[2] === "access")
      return await authorized(request, env) ? json({ok:true}) : fail(401,"unauthorized");
    if (parts[1] !== "v1" || !apps.has(parts[3])) return fail(404,"not found");
    const app = parts[3];
    if (parts[2] === "catalog" && parts.length === 4) {
      const m = await metadata(env, app);
      if (!m) return fail(404, "no published version");
      // The asset ID, source repository, GitHub URLs, and token are not public.
      return json({app, version:m.version, size:m.size, sha256:m.sha256, notes:String(m.notes || "").slice(0,50000)});
    }
    if (parts[2] === "download" && parts.length === 5 && versionPattern.test(parts[4])) {
      if (!await authorized(request, env)) return fail(401,"unauthorized");
      const m = await metadata(env, app);
      if (!m || m.version !== parts[4]) return fail(409,"version changed; check again");
      return await asset(env, m);
    }
    return fail(404,"not found");
  } catch {
    return fail(502,"distribution unavailable");
  }
}

export default {fetch: handle};
