import test from "node:test";
import assert from "node:assert/strict";
import {createHash} from "node:crypto";
import {handle} from "./index.mjs";
const key = "test-key-not-for-production-012345678901";
const env = {OWNER_KEY_SHA256:createHash("sha256").update(key).digest("hex"),GITHUB_READ_TOKEN:"mock-only",DISTRIBUTION_REPO:"owner/Studio-Updates"};
const privateApp = {key:"addon-drivinglab",label:"DrivingLab",repo:"javibravo-vfx/StudioDriving-lab",folder:"max/tools/DrivingLab",kind:"zip",plugin:"max",asset:"DrivingLab-v{v}.zip",enabled:true,access:"private",internal:"must not leak"};
const publicApp = {key:"demo",label:"Demo",repo:"javibravo-vfx/Demo",folder:"Demo",kind:"release",pc:true,exe:"Demo.exe",asset:"Demo-{v}.zip",enabled:true,access:"public"};
const m = {app:"addon-drivinglab",version:"2.7.2",size:3,sha256:"a".repeat(64),asset_id:12,notes:"Test",source:privateApp.repo,filename:"DrivingLab-v2.7.2.zip"};
const req = (path, token) => new Request("https://service.example/v1/"+path, {headers: token ? {Authorization:"Bearer "+token}:{}});
test("catalog is live; protected artifact requires a key; no secrets to signed storage", async () => {
  let calls=[], apps=[privateApp,publicApp];
  const original = globalThis.fetch;
  globalThis.fetch = async (url, options) => {
    calls.push([url,options]);
    if (url.endsWith("/contents/apps.json")) return Response.json({schema:1,apps});
    if (url.includes("/contents/catalog/")) return Response.json(m);
    if (url.includes("/releases/assets/")) return new Response(null,{status:302,headers:{Location:"https://release-assets.githubusercontent.com/signed"}});
    return new Response("zip",{headers:{"Content-Type":"application/octet-stream"}});
  };
  try {
    const list=await handle(req("apps"),env);
    assert.equal(list.status,200);
    const docs=await list.json();
    assert.equal(docs.apps[0].repo,undefined);
    assert.equal(docs.apps[0].internal,undefined);
    assert.equal(docs.apps[1].repo,publicApp.repo);
    const catalog=await handle(req("catalog/addon-drivinglab"),env);
    assert.equal(catalog.status,200);
    const body=await catalog.json();
    assert.equal(body.version,m.version); assert.equal(body.asset_id,undefined); assert.equal(body.source,undefined);
    const before=calls.length;
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2"),env)).status,401);
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2","x".repeat(32)),env)).status,401);
    assert.equal(calls.length,before);
    assert.equal((await handle(req("access",key),env)).status,200);
    assert.equal((await handle(req("download/addon-drivinglab/2.7.1",key),env)).status,409);
    assert.equal((await handle(req("download/not-an-app/2.7.2",key),env)).status,404);
    const downloaded=await handle(req("download/addon-drivinglab/2.7.2",key),env);
    assert.equal(downloaded.status,200); assert.equal(await downloaded.text(),"zip");
    assert.equal(downloaded.headers.get("Cache-Control"),"no-store");
    assert.equal(calls.at(-2)[1].headers.Authorization,"Bearer mock-only");
    assert.equal(calls.at(-1)[1].headers,undefined);
    apps=[{...privateApp,enabled:false},publicApp];
    assert.equal((await handle(req("catalog/addon-drivinglab"),env)).status,404);
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2",key),env)).status,404);
    apps=[{...privateApp,access:"public"},publicApp];
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2",key),env)).status,404);
    apps=[{...privateApp,repo:"javibravo-vfx/Other"}];
    assert.equal((await handle(req("catalog/addon-drivinglab"),env)).status,404); // wait for matching mirror
    apps=[publicApp];
    assert.equal((await handle(req("download/addon-drivinglab/2.7.2",key),env)).status,404);
    apps=[privateApp,privateApp];
    assert.equal((await handle(req("apps"),env)).status,502);
  } finally {globalThis.fetch=original;}
});
test("new private entries are permitted by registry, not a hardcoded app list; no arbitrary redirect", async () => {
  const original=globalThis.fetch;
  const next={...publicApp,access:"private"};
  const nextMeta={...m,app:next.key,source:next.repo,filename:"Demo-2.7.2.zip"};
  globalThis.fetch=async (url) => url.endsWith("apps.json") ? Response.json({schema:1,apps:[next]}) :
    url.includes("/contents/") ? Response.json(nextMeta) : new Response(null,{status:302,headers:{Location:"https://evil.example/"}});
  try {
    assert.equal((await handle(req("catalog/demo"),env)).status,200);
    assert.equal((await handle(req("download/demo/2.7.2",key),env)).status,502);
    assert.equal((await handle(req("download/demo/2.7.2",key),{...env,OWNER_KEY_SHA256:""})).status,401);
  } finally {globalThis.fetch=original;}
});
