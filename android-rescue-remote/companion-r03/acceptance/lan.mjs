// One restricted HTTP listener. Miniflare (already pinned by Wrangler) owns
// workerd on a kernel-assigned loopback port. No CLI, config file or login.
import http from "node:http";
import net from "node:net";
import { readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";
const { Miniflare, convertV4MiniflareOptions } = createRequire(resolve("package.json"))("miniflare");
const [host, portText, work] = process.argv.slice(2);
const port = Number(portText);
function privateIP(ip) {
  return net.isIPv4(ip) && /^(?:10\.|172\.(?:1[6-9]|2\d|3[01])\.|192\.168\.|127\.0\.0\.1$)/.test(ip);
}
if (!privateIP(host) || !Number.isInteger(port) || port < 1024 || port > 65535) process.exit(2);
const sockets = new Set();
const server = http.createServer({maxHeaderSize: 4096, headersTimeout: 5000, requestTimeout: 8000},
  (_, res) => res.writeHead(404, {Connection:"close"}).end());
server.maxConnections = 32;
server.on("connection", s => {
  if (!privateIP(s.remoteAddress)) return s.destroy();
  sockets.add(s);
  s.on("error", () => s.destroy());
  s.on("close", () => sockets.delete(s));
  s.setTimeout(150000, () => s.destroy());
});
let mf, upstream, ending = false;
async function stop(code) {
  if (ending) return;
  ending = true;
  server.close();
  for (const s of sockets) s.destroy();
  setTimeout(() => process.exit(1), 5000).unref();
  try { await mf?.dispose(); } finally { process.exit(code); }
}
for (const event of ["SIGINT", "SIGTERM", "SIGHUP"]) process.on(event, () => stop(0));
const parent = process.ppid;
setInterval(() => { if (process.ppid !== parent) stop(1); }, 2000).unref();
server.on("error", () => { console.error("Cannot bind the selected private address or port."); stop(1); });
server.on("upgrade", (req, client, head) => {
  const key = req.headers["sec-websocket-key"];
  if (!upstream || req.method!=="GET" || req.headers.host!==host+":"+port ||
      req.headers.origin || req.headers["sec-websocket-version"]!=="13" ||
      req.headers.upgrade?.toLowerCase()!=="websocket" ||
      !/^[\w+/]{22}==$/.test(key??"") ||
      !/^\/v1\/(sig|data)\/[\w-]{22}\?role=(phone|desktop&tok=[\w-]{54})$/.test(req.url))
    return client.end("HTTP/1.1 403 Forbidden\r\nConnection: close\r\n\r\n");
  client.pause();
  // Reconstruct a single request. Never forward caller-supplied proxy,
  // development server or identity headers, or extensions we didn't negotiate.
  const proxy = http.request({host:"127.0.0.1", port:upstream, agent:false, path:req.url,
    headers:{Connection:"Upgrade", Upgrade:"websocket", "Sec-WebSocket-Key":key, "Sec-WebSocket-Version":"13"}});
  proxy.on("error", () => client.destroy());
  client.once("close", () => proxy.destroy());
  proxy.setTimeout(10000, () => proxy.destroy());
  proxy.on("response", res => {
    client.write("HTTP/1.1 "+res.statusCode+" Rejected\r\nConnection: close\r\nContent-Type: application/json\r\n\r\n");
    res.on("error", () => client.destroy()).pipe(client);
  });
  proxy.on("upgrade", (res, remote, extra) => {
    remote.setTimeout(0);
    remote.on("error", () => client.destroy());
    remote.once("close", () => client.destroy());
    client.once("close", () => remote.destroy());
    if (client.destroyed || res.statusCode!==101) return remote.destroy();
    client.write("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: "+
      res.headers["sec-websocket-accept"]+"\r\n\r\n");
    if (extra.length) client.write(extra);
    if (head.length) remote.write(head);
    remote.pipe(client);
    client.pipe(remote);
  });
  proxy.end();
});
server.listen({host,port,exclusive:true}, async () => {
  try {
    const vars = Object.fromEntries([...readFileSync("wrangler.toml","utf8").split("[vars]")[1]
      .matchAll(/^([A-Z_]+) = "([^"]*)"/gm)].map(m=>[m[1],m[2]]));
    mf = new Miniflare(convertV4MiniflareOptions({
      host:"127.0.0.1", port:0, cf:false, workers:[{name:"arr", modules:["index","token","governor"].map(name=>({type:"ESModule",path:"src/"+name+".js"})),
      compatibilityDate:"2026-11-01",
      bindings:{...vars, RELAY_KEY:readFileSync(work+"/relay.key","utf8").trim(),
        RELAY_ENABLED:"1",RATE_LIMIT_PER_MIN:"600",RATE_LIMIT_BURST:"100",TEST_MODE:"0",ALLOW_NO_TOKEN:"0"},
      durableObjects:Object.fromEntries(Object.entries({ROOMS:"RelayRoom", GOVERNOR:"QuotaGovernor",QUOTA:"QuotaSim"})
        .map(([k,className])=>[k,{className,useSQLite:true}]))}]
    }));
    const url = await mf.ready;
    if (url.hostname!=="127.0.0.1" || !(await (await fetch(new URL("/healthz",url))).json()).enabled) throw Error();
    upstream = Number(url.port);
    writeFileSync(work+"/ready", String(process.pid), {flag:"wx"});
  } catch (e) { console.error("Local runtime failed", e.code??e.name); stop(1); }
});
