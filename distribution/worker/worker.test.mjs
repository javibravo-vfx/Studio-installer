import test from "node:test";
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {handle} from "./index.mjs";
const key = "test-key-not-for-production-012345678901";
const env = {OWNER_KEY_SHA256:createHash("sha256").update(key).digest("hex"),GITHUB_READ_TOKEN:"mock-only",DISTRIBUTION_REPO:"owner/Studio-Updates"};
const m = {app:"addon-drivinglab",version:"2.7.2",size:3,sha256:"a".repeat(64),asset_id:12,notes:"Test"};
const req = (path, token) => new Request("https://service.example/v1/"+path, {headers: token ? {Authorization:"Bearer "+token}:{}});
test("public catalog, private artifact; no credentials sent to signed storage", async () => {
  let calls=[];
  const original = globalThis.fetch;
  globalThis.fetch = async (url, options) => {
    calls.push([url,options]);
    if (url.includes("/contents/")) return Response.json(m);
    if (url.includes("/releases/assets/")) return new Response(null,{status:302,headers:{Location:"https://release-assets.githubusercontent.com/signed"}});
    return new Response("zip",{headers:{"Content-Type":"application/octet-stream"}});
  };
  try {
    const catalog=await handle(req("catalog/addon-drivinglab"),env);
    assert.equal(catalog.status,200);
    const body=await catalog.json();
    assert.equal(body.version,m.version); assert.equal(body.asset_id,undefined);
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2"),env)).status,401);
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2","x".repeat(32)),env)).status,401);
    assert.equal(calls.length,1);
    assert.equal((await handle(req("access",key),env)).status,200);
    assert.equal((await handle(req("download/addon-drivinglab/2.7.1",key),env)).status,409);
    assert.equal((await handle(req("download/not-an-app/2.7.2",key),env)).status,404);
    const downloaded=await handle(req("download/addon-drivinglab/2.7.2",key),env);
    assert.equal(downloaded.status,200); assert.equal(await downloaded.text(),"zip");
    assert.equal(downloaded.headers.get("Cache-Control"),"no-store");
    assert.equal(calls.at(-2)[1].headers.Authorization,"Bearer mock-only");
    assert.equal(calls.at(-1)[1].headers,undefined);
  } finally {globalThis.fetch=original;}
});
test("no arbitrary redirect, unknown app or unconfigured access", async () => {
  const original=globalThis.fetch;
  globalThis.fetch=async (url) => url.includes("/contents/") ? Response.json(m) : new Response(null,{status:302,headers:{Location:"https://evil.example/"}});
  try {
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2",key),env)).status,502);
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2",key),{...env,OWNER_KEY_SHA256:""})).status,401);
  } finally {globalThis.fetch=original;}
});
