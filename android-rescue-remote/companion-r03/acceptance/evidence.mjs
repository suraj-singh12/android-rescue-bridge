// Allow-list fields. Never archive raw stdout/stderr, scopes, invites, SAS,
// routes, IPs, paths, serials, keys, clipboard content or arbitrary notes.
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
const stages = ["invitation","keychain","exchange","connect","approval","listing","transfer","process","setup"];
const reasons = ["expired","denied","revoked","certificate_refused","bad_secret","busy","wrong_phone","cancelled",
  "timeout","no_path","no_report","disconnected","not_approved","scope","source_changed","not_found","unavailable"];
const safe = (list,x) => list.includes(x)?x:"unknown";
const number = n => Number.isFinite(n) && n>=0?n:null;
const out = [];
for (const file of readdirSync(".").filter(n=>/^s[123](-second|-late)?\.json$/.test(n))) {
  const row = {check:file.replace(".json","")};
  try {
    const r = JSON.parse(readFileSync(file,"utf8"));
    const files = Array.isArray(r.downloads)?r.downloads:[];
    Object.assign(row, {ok:r.ok===true,stage:safe(stages,r.stage),reason:r.reason?safe(reasons,r.reason):null,
      ms:number(r.connect_ms??r.elapsed_ms),rssMiB:number(r.peak_rss_mib),path:safe(["p2p","relay"],r.path?.kind),
      files:files.map(x=>({verified:x.result?.verified===true,bytes:number(x.result?.size),mibps:number(x.mib_per_s),
        retries:number(x.result?.reconnects),offsets:(x.result?.resumed_from??[]).map(number),
        reason:x.error?safe(reasons,x.error.split(":")[0]):null}))});
  } catch { row.ok=false; row.reason="no_report"; }
  out.push(row);
}
writeFileSync("diagnostics.json",JSON.stringify(out,null,2)+"\n");
