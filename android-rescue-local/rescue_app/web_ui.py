"""Embedded operator UI served locally by rescue_app.webapp."""

INDEX_HTML = r'''<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Android Rescue Local</title>
<style>
:root{--bg:#f5f5f7;--card:#fff;--text:#1d1d1f;--muted:#6e6e73;--line:#d8d8de;--accent:#007aff;--danger:#ff3b30;--ok:#30b455;--warn:#ff9500;--side:#ececf1;--mono:ui-monospace,SFMono-Regular,Menlo,monospace}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--text);font:14px/1.45 -apple-system,BlinkMacSystemFont,"SF Pro Text","Helvetica Neue",Arial,sans-serif}button,input,select{font:inherit}button{border:0;border-radius:9px;background:#e8e8ed;color:var(--text);padding:7px 12px;cursor:pointer}button:hover{background:#dcdce2}button.primary{background:var(--accent);color:white}button.danger{background:var(--danger);color:white}button:disabled{opacity:.45;cursor:not-allowed}input,select{border:1px solid var(--line);border-radius:8px;padding:7px 9px;background:white;color:var(--text)}input[type=checkbox]{width:auto}table{width:100%;border-collapse:collapse}th{font-size:12px;text-align:left;color:var(--muted);padding:7px;border-bottom:1px solid var(--line)}td{padding:7px;border-bottom:1px solid #eee;vertical-align:top}tr[onclick]{cursor:pointer}tr[onclick]:hover{background:#f6f6f8}.shell{display:grid;grid-template-columns:220px 1fr;height:100vh}.sidebar{background:var(--side);padding:18px 10px;overflow:auto}.brand{font-size:18px;font-weight:700;margin:0 8px 2px}.subtitle{font-size:12px;color:var(--muted);margin:0 8px 20px}.nav{display:block;width:100%;text-align:left;margin:2px 0;background:transparent;border-radius:9px;padding:9px 10px}.nav.active{background:#d9d9e0;font-weight:650}.main{display:grid;grid-template-rows:auto 1fr auto;min-width:0}.topbar{display:flex;gap:10px;align-items:center;padding:13px 22px;border-bottom:1px solid var(--line);background:var(--bg)}.dot{width:11px;height:11px;border-radius:50%;background:#8e8e93;display:inline-block}.dot.connected{background:var(--ok)}.dot.warn{background:var(--warn)}.dot.bad{background:var(--danger)}.spacer{flex:1}.content{padding:20px 24px;overflow:auto}.status{display:flex;gap:12px;padding:8px 22px;border-top:1px solid var(--line);color:var(--muted);font-size:12px}.page{display:none}.page.active{display:block}.hero{font-size:28px;font-weight:750;margin:4px 0}.muted{color:var(--muted)}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(320px,1fr));gap:14px;margin-top:16px}.card{background:var(--card);border:1px solid #e7e7eb;border-radius:16px;padding:17px;box-shadow:0 1px 2px rgba(0,0,0,.025);margin-bottom:14px}.card h2{font-size:17px;margin:0 0 5px}.card h3{font-size:14px;margin:14px 0 5px}.toolbar{display:flex;gap:7px;align-items:center;flex-wrap:wrap;margin:10px 0}.grow{flex:1}.pill{display:inline-block;border-radius:999px;padding:2px 8px;font-size:12px;background:#e8e8ed}.pill.ok{background:#ddf5e3;color:#147332}.pill.warn{background:#fff0d6;color:#8a5200}.pill.bad{background:#ffdddd;color:#9d1d16}.scrollbox{max-height:430px;overflow:auto;border:1px solid var(--line);border-radius:11px;background:white}.terminal{background:#101014;color:#f5f5f7;border-radius:12px;padding:12px;height:430px;overflow:auto;font:12px/1.4 var(--mono);white-space:pre-wrap;outline:none;user-select:text;resize:vertical;min-height:220px;max-height:75vh}.term-tabs{display:flex;gap:5px;flex-wrap:wrap}.term-tab{border-radius:8px}.term-tab.active{background:#0a84ff;color:white}.log{background:#111114;color:#eee;border-radius:10px;padding:10px;min-height:180px;max-height:390px;overflow:auto;font:11px/1.45 var(--mono);white-space:pre-wrap}.small{font-size:12px}.warning{background:#fff8e6;border:1px solid #f2d38a}.empty{padding:28px;text-align:center;color:var(--muted)}
@media(max-width:800px){.shell{grid-template-columns:170px 1fr}.content{padding:14px}}
.terminal:focus{outline:2px solid #60a5fa;outline-offset:2px}
</style>
</head>
<body>
<div class="shell"><aside class="sidebar"><div class="brand">Android Rescue</div><div class="subtitle">Local device workbench</div><div id="nav"></div><p class="small muted" style="margin-top:30px">Offline-capable<br>Authorized ADB only</p></aside>
<main class="main"><div class="topbar"><span id="connDot" class="dot"></span><b id="connText">Detecting devices…</b><span class="muted" id="caseText"></span><span class="spacer"></span><span id="opsText" class="muted"></span></div><div class="content" id="content"></div><div class="status"><span id="statusText">Ready</span><span class="spacer"></span><span id="opCentre">No active operations</span></div></main></div>
<script>
const TOKEN=__RESCUE_TOKEN__;
const sections=[['overview','Overview'],['connection','Connection'],['rescue','Rescue'],['storage','Storage'],['scan','Scan & Search'],['operations','Operations'],['transfers','Transfers'],['terminal','Terminal'],['mac','Mac ADB'],['history','Rescue History'],['advanced','Advanced'],['diagnostics','Diagnostics'],['settings','Settings']];
let page='overview', selectedScan=new Set(), state={}, terminals={}, activeTerm=null, scanRows=[], scanFilter='', storagePath='/sdcard', storageHist=[], storageFwd=[], storageEntries=[], storageSort='name', storageFilterText='', selectedOp=null, authChecked=false, termSearch='', splitTerminal=false, termResizeObserver=null;
let terminalPoll=0, terminalSignature='', refreshing=false, focusShellOnReady=null;
const terminalDrafts={}, terminalChannels=new Map();
function terminalCanInput(session){
  return session?.state==='ready'&&state.state==='connected'&&session.connection_generation===state.connection_generation;
}
const shellLabels={starting:'Starting…',ready:'Ready',failed:'Failed to start',disconnected:'Disconnected · read-only',closed:'Closed · read-only'};
function esc(s){return String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}
function fmtSize(n){if(n===null||n===undefined||n==='')return'';n=Number(n);if(n<1024)return n+' B';if(n<1048576)return (n/1024).toFixed(1)+' KB';if(n<1073741824)return (n/1048576).toFixed(1)+' MB';return (n/1073741824).toFixed(2)+' GB'}
async function api(path,opts={}){opts.headers=Object.assign({'X-Rescue-Token':TOKEN,'Content-Type':'application/json'},opts.headers||{});let r=await fetch(path,opts);if(!r.ok)throw new Error(await r.text());return r.json()}
async function post(path,obj={}){try{return await api(path,{method:'POST',body:JSON.stringify(obj)})}catch(e){status(e.message);throw e}}
function humanError(t){try{let x=JSON.parse(t);return x.error||x.detail||t}catch(e){return t}}
function status(t){document.getElementById('statusText').textContent=humanError(t)}
function nav(){document.getElementById('nav').innerHTML=sections.map(s=>`<button class="nav ${s[0]===page?'active':''}" onclick="show('${s[0]}')">${s[1]}</button>`).join('')}
function show(p){page=p;nav();render();if(p==='transfers')loadTransfers().catch(e=>status(e.message))}
function card(title,sub,body){return `<section class="card"><h2>${title}</h2>${sub?`<div class="muted">${sub}</div>`:''}${body||''}</section>`}
function render(){nav();const c=document.getElementById('content');if(page==='overview')c.innerHTML=overview();else if(page==='connection')c.innerHTML=connection();else if(page==='rescue')c.innerHTML=rescue();else if(page==='storage')c.innerHTML=storage();else if(page==='scan')c.innerHTML=scan();else if(page==='operations')c.innerHTML=operations();else if(page==='transfers')c.innerHTML=transfersView();else if(page==='mac')c.innerHTML=macView();else if(page==='terminal')c.innerHTML=terminal();else if(page==='history')c.innerHTML=history();else if(page==='advanced')c.innerHTML=advanced();else if(page==='diagnostics')c.innerHTML=diagnostics();else if(page==='settings')c.innerHTML=settings();wire()}
function overview(){return `<div class="hero">Rescue with confidence</div><div class="muted">A guided, concurrent Android device operations workspace for authorized local rescue.</div><div class="grid">${card('Device',state.detail||'No verified device',`<p><span class="pill ${state.state==='connected'?'ok':'warn'}">${esc(state.state||'unknown')}</span></p><button class="primary" onclick="show('connection')">Connect device</button>`)}${card('Start work','Choose readable phone files or categories to review and copy.',`<button class="primary" onclick="show('rescue')">Quick Rescue</button> <button onclick="newTerminal()">Open Terminal</button>`)}</div>${card('First-time guidance','Android authorization prompts protect the device owner and cannot be bypassed.',(state.guidance||[]).map(x=>`<p>• ${esc(x)}</p>`).join(''))}`}
function connection(){let rows=(state.devices||[]).map(d=>`<tr data-serial="${esc(d.serial)}"><td>${esc(d.serial)}</td><td>${esc(d.adb_state)}</td><td>${esc(d.model||d.device)}</td><td>${esc(d.connection_kind)}</td></tr>`).join('');return card('Connection','Discovery, authorization, verification and recovery are centrally managed.',`<h3><span class="pill ${state.state==='connected'?'ok':state.state&&state.state.includes('failed')?'bad':'warn'}">${esc((state.state||'unknown').replaceAll('_',' '))}</span></h3><p>${esc(state.detail||'')}</p><div class="toolbar"><button onclick="refreshConn()">Refresh</button><button onclick="disconnect()">Disconnect</button></div><div class="scrollbox"><table><tr><th>Serial / endpoint</th><th>ADB state</th><th>Model</th><th>Transport</th></tr>${rows||'<tr><td colspan=4 class=muted>No devices visible</td></tr>'}</table></div>`)+card('Wireless setup','Pair once with Android’s pairing endpoint/code, then connect to the separate wireless-debugging endpoint.',`<div class=toolbar><input id=pairEndpoint placeholder="Pairing host:port"><input id=pairCode placeholder="Pairing code" type=password><button onclick="pairNow()">Pair</button></div><div class=toolbar><input id=connectEndpoint placeholder="Connect host:port" class=grow><button class=primary onclick="connectEndpoint()">Connect endpoint</button></div>`)+card('What Android may require','Some steps must happen on the phone.',(state.guidance||[]).map(x=>`<p>• ${esc(x)}</p>`).join(''))}
function rescue(){return card('Rescue setup','Sensitive exports are never implicit. Select only operations appropriate for the device owner.',`<label><input type=checkbox id=auth ${authChecked?'checked':''} onchange="authChecked=this.checked"> I own this device or have explicit authorization for the selected operations</label><p class=muted>Active case: ${esc(state.active_case||'A new case will be created')}</p><div class=toolbar><button onclick="chooseCase()">Choose existing case</button><button onclick="newCase()">New case</button></div>`)+card('Advanced acquisition','Comprehensive best-effort acquisition. Runs independently in Operations.',`<label><input type=checkbox id=qHash checked> Hash manifest</label> <label><input type=checkbox id=qApk checked> APKs</label> <label><input type=checkbox id=qAppData> Run-as app data</label> <label><input type=checkbox id=qProviders> Providers</label> <label><input type=checkbox id=qBugreport> Bugreport</label><div class=toolbar><button class=primary onclick="quickRescue()">Start comprehensive acquisition</button></div>`)+card('Quick Rescue','Choose categories to preflight and review.',`<div class=toolbar>${quickCategories()}<button class=primary onclick="reviewSelection([], [...document.querySelectorAll('[name=copy-category]:checked')].map(x=>x.value))">Review categories</button></div>`)}
function storage(){return card('Storage Browser','Navigate readable storage lazily; metadata is shown when Android permits it.',`<div class=toolbar><button onclick="loadRoots()">Roots</button><select id=rootSel onchange="changeRoot(this.value)"></select><button onclick="storageBack()">Back</button><button onclick="storageForward()">Forward</button><button onclick="storeUp()">Up</button><button onclick="refreshStorage()">Refresh</button></div><div id=crumbs class=small muted></div><div class=toolbar><input id=storagePath class=grow value="${esc(storagePath)}"><button onclick="goStorage()">Go</button><button onclick="reviewSelection([document.getElementById('storagePath').value])">Review this path</button><input id=storeFilter placeholder=Filter value="${esc(storageFilterText)}" oninput="storageFilterText=this.value;renderStorage()"><select id=storeSort onchange="storageSort=this.value;renderStorage()"><option value=name>Name</option><option value=type>Type</option><option value=size>Size</option><option value=modified>Date</option></select><button class=primary onclick="fetchSelected()">Review selected</button></div><div class=scrollbox><table id=storeTable></table></div><p id=storeStatus class=muted>Choose Roots to discover storage.</p>`)}
function scan(){return card('Scan & Search','Incremental scans stream results without freezing the workspace. Display is capped at 10,000 rows.',`<div class=toolbar><input id=scanPath value="/sdcard" class=grow><button class=primary onclick="startScan()">Start scan</button><button onclick="cancelScan()">Cancel scan</button><input id=scanFilter placeholder=Filter oninput="scanFilter=this.value;renderScanRows()"><button onclick="selectAllScan()">Select visible</button><button onclick="downloadScan()">Export visible</button></div><div id=scanStatus class=muted>No scan has run.</div><div class=scrollbox style=max-height:520px><table><tbody id=scanRows></tbody></table></div><div class=toolbar><button onclick="fetchScanSelected()">Review selected</button></div>`)}
function progressText(o){let p=o.progress||{};if(p.files_total)return `${p.phase||'transfer'} ${p.files_completed||0}/${p.files_total} files (${Math.round(p.percent||0)}%)${p.detail?' — '+p.detail:''}`;if(p.message)return p.message;return ''}
function operations(){let rows=(state.operations||[]).map(o=>`<tr onclick="selectOp('${o.id}')" style="${selectedOp===o.id?'background:#eaf3ff':''}"><td>${o.id}</td><td>${esc(o.kind)}</td><td>${esc(o.state)}</td><td>${esc(o.description)}</td><td>${esc(progressText(o))}</td><td>${esc(o.error||'')}</td></tr>`).join('');let op=(state.operations||[]).find(o=>o.id===selectedOp);return card('Operation Centre','Independent jobs expose truthful progress, cancellation and manual retry.',`<div class=toolbar><button onclick="opAction('cancel')">Cancel</button><button onclick="opAction('pause')">Pause</button><button onclick="opAction('resume')">Unpause process</button><button onclick="opAction('retry')">Retry selected</button><button onclick="retryFailed()">Retry all failed/interrupted</button></div><div class=scrollbox style=max-height:250px><table><tr><th>ID</th><th>Type</th><th>State</th><th>Description</th><th>Progress</th><th>Error</th></tr>${rows||'<tr><td colspan=6 class=muted>No operations</td></tr>'}</table></div><h3>Output</h3><div class=log>${esc(op?(op.output_tail||'No output yet.'):'Select an operation')}</div>`)}
function applyTermSearch(){let cur=activeTerm&&terminals[activeTerm]?terminals[activeTerm]:null,el=document.getElementById('termOut');if(!cur||!el)return;let raw=cur.scrollback||'';el.textContent=termSearch?raw.split('\n').filter(x=>x.toLowerCase().includes(termSearch.toLowerCase())).join('\n'):raw}
function runTermHistory(){
  const field=document.getElementById('termCommandInput');
  if(!field?.value||!terminalCanInput(terminals[activeTerm]))return;
  sendTerminal(field.value+'\n');
  field.value='';
  delete terminalDrafts[activeTerm];
}
function terminal(){
  const cur=terminals[activeTerm], enabled=terminalCanInput(cur);
  const disabled=enabled?'':'disabled';
  const raw=cur?.scrollback||'';
  const shown=termSearch?raw.split('\n').filter(line=>line.toLowerCase().includes(termSearch.toLowerCase())).join('\n'):raw;
  const tabs=Object.values(terminals).map(session=>
    `<button class="term-tab ${session.id===activeTerm?'active':''}" data-session="${esc(session.id)}" onclick="selectTerminal('${esc(session.id)}')">${esc(session.title)} · ${esc(shellLabels[session.state])}</button>`).join('');
  const history=cur?.command_history.slice().reverse().map(command=>`<option value="${esc(command)}">`).join('')||'';
  const other=Object.values(terminals).find(session=>session.id!==activeTerm);
  const dock=splitTerminal&&other?`<div><div class="small muted">Docked preview</div><button onclick="selectTerminal('${esc(other.id)}')">Activate ${esc(other.title)}</button><pre class="terminal" style="height:190px">${esc(other.scrollback)}</pre></div>`:'';
  const label=cur?(cur.state==='ready'&&!enabled?'Connection changed · read-only':shellLabels[cur.state]):'Choose New shell after verifying a device.';
  return card('Terminal','Independent PTY-backed device shells remain active while navigating elsewhere.',`
    <div class="toolbar">
      <button id="new-shell" class="primary" ${state.state==='connected'?'':'disabled'} onclick="newTerminal()">New shell</button>
      <button id="term-interrupt" ${disabled} onclick="termAction('interrupt')">Interrupt</button>
      <button id="term-close" ${cur&&['starting','ready'].includes(cur.state)?'':'disabled'} onclick="termAction('close')">Close shell</button>
      <button ${cur?'':'disabled'} onclick="exportTerm()">Export output</button>
      <button ${cur?'':'disabled'} onclick="termAction('clear_history')">Clear history</button>
      <button onclick="splitTerminal=!splitTerminal;render()">${splitTerminal?'Hide split':'Split view'}</button>
      <input id="term-search" aria-label="Search output" placeholder="Search output" value="${esc(termSearch)}" oninput="termSearch=this.value;applyTermSearch()">
      <input id="termCommandInput" list="termHistory" aria-label="Terminal command" placeholder="Command history" ${disabled} value="${esc(terminalDrafts[activeTerm]||'')}"
        oninput="terminalDrafts[activeTerm]=this.value" onkeydown="if(event.key==='Enter'&&!event.isComposing)runTermHistory()">
      <button ${disabled} onclick="runTermHistory()">Run command</button><datalist id="termHistory">${history}</datalist>
    </div>
    <div class="term-tabs">${tabs}</div>
    <p id="termState" role="status">${esc(label)}${cur?.error?' — '+esc(cur.error):''}</p>
    <div style="display:grid;grid-template-columns:${dock?'1fr 320px':'1fr'};gap:10px">
      <div id="termOut" class="terminal" tabindex="0" aria-label="Phone Shell output and direct input" aria-describedby="termState" onkeydown="termKey(event)" onpaste="termPaste(event)">${esc(shown)}</div>${dock}
    </div>
    <p class="small muted">Focus the terminal to type directly. Ctrl-C interrupts only this shell. Escape or Shift-Tab leaves direct input. Resize the pane to update the PTY.</p>`);
}
function history(){let rows=(state.cases||[]).map(c=>`<tr><td>${esc(c.path)}</td><td>${esc(c.device)}</td><td>${esc(c.operation||'rescue')}</td><td>${esc(c.status)}</td><td>${esc(c.failures)}</td><td>${esc(c.pending||0)}</td><td>${esc(c.verification||'')}${c.source_verification?`<div class="small muted">source:${esc(c.source_verification['source-verified']||0)} changed:${esc(c.source_verification['source-changed']||0)} failed:${esc(c.source_verification['verification-failed']||0)} local:${esc(c.source_verification['locally-verified']||0)} unavailable:${esc(c.source_verification['source-unavailable']||0)}</div>`:''}</td><td><button class=case-open data-path="${esc(c.path)}">Open</button> <button class=case-resume data-path="${esc(c.path)}" ${c.resumable?'':'disabled'}>Resume</button></td></tr>`).join('');return card('Rescue History','Inspect prior cases, verification, pending work and reports; resume only eligible work against the correct verified device.',`<div class=scrollbox><table><tr><th>Case</th><th>Device</th><th>Operation</th><th>Status</th><th>Failures</th><th>Pending</th><th>Verification</th><th>Actions</th></tr>${rows||'<tr><td colspan=8 class=muted>No cases found</td></tr>'}</table></div>`)}
function advanced(){let acts=[['apks','Export APKs','Installed APK/split APK preservation; package data is not expanded'],['appdata','Run-as app data','Only Android-permitted debuggable app data; inaccessible apps are reported'],['providers','Provider exports','Permission-dependent sensitive queries; denied providers remain explicit failures'],['metadata','Device inventory','Device/package/user/settings metadata without bypassing Android permissions'],['bugreport','Bugreport','Large sensitive diagnostic export; owner authorization required'],['hash','Hash manifest','Local SHA-256 verification of acquired output, not proof of source immutability']];return card('Advanced operations','Legitimate Android-permitted operations only. Sensitive exports require the Rescue authorization acknowledgement; limitations are reported rather than bypassed.',acts.map(a=>`<div class=toolbar><button onclick="runAdvanced('${a[0]}')">${a[1]}</button><span class=muted>${a[2]}</span></div>`).join('')+`<hr><button onclick="scrcpy()">Open scrcpy</button> <span class=muted>Optional interactive screen control; operator actions can change the device</span>`)}
function diagnostics(){return card('Diagnostics','Operator-readable state plus redacted technical detail.',`<div class=toolbar><button onclick="refreshDiag()">Refresh</button><button onclick="exportDiag()">Export redacted diagnostics</button></div><div class=log style="background:white;color:#222;border:1px solid var(--line)">${esc(state.diagnostics||'Choose Refresh')}</div>`)}
function settings(){let s=state.settings||{};return card('Settings','Local product preferences. No credentials or pairing secrets are stored here.',`<p>Output folder<br><input id=outDir class=grow style=width:100% value="${esc(s.output_dir||'~/AndroidRescue')}"></p><p>New case name (optional)<br><input id=caseName value="${esc(s.case_name||'')}"></p><p>Maximum concurrent operations<br><input id=maxWorkers type=number min=1 max=6 value="${esc(s.max_workers||3)}"></p><button class=primary onclick="saveSettings()">Save settings</button>`)+card('Compatibility CLI','The original acquisition CLI remains available for scripted use.',`<code>./android-rescue.command --cli</code>`)}
function wire(){
  termResizeObserver?.disconnect();
  const pane=document.getElementById('termOut');
  if(!pane)return;
  pane.scrollTop=pane.scrollHeight;
  const id=activeTerm, session=terminals[id];
  if(!window.ResizeObserver||!terminalCanInput(session))return;
  const generation=session.connection_generation;
  termResizeObserver=new ResizeObserver(([entry])=>{
    const columns=Math.max(20,Math.round(entry.contentRect.width/7));
    const rows=Math.max(4,Math.round(entry.contentRect.height/17));
    clearTimeout(window.termResizeTimer);
    window.termResizeTimer=setTimeout(()=>{
      if(pane.isConnected&&id===activeTerm&&terminalCanInput(terminals[id])){
        post('/api/terminal/resize',{id,generation,columns,rows}).catch(()=>{});
      }
    },250);
  });
  termResizeObserver.observe(pane);
}
async function refresh(){
  if(refreshing)return;
  refreshing=true;
  try{
    const priorDiag=state.diagnostics, priorGeneration=state.connection_generation;
    state=await api('/api/state');
    if(priorGeneration!==state.connection_generation){
      authChecked=false;
      storageEntries=[];renderStorage();
      const oldScan=document.getElementById('scanRows');if(oldScan)oldScan.replaceChildren();
      scanRows=[];selectedScan.clear();
      const acknowledgement=document.getElementById('auth');
      if(page==='mac'){macTab=null;render()}
      const dialog=document.getElementById('transferReview');
      if(dialog?.open)dialog.close();
      if(acknowledgement)acknowledgement.checked=false;
    }
    if(priorDiag)state.diagnostics=priorDiag;
    const cls=state.state==='connected'?'connected':/failed|mismatch|unverified/.test(state.state)?'bad':'warn';
    document.getElementById('connDot').className='dot '+cls;
    document.getElementById('connText').textContent=[state.device_label,state.detail].filter(Boolean).join(' · ');
    document.getElementById('caseText').textContent=state.active_case?('Case: '+state.active_case.split('/').pop()):'';
    const active=(state.operations||[]).filter(o=>['queued','preparing','running','paused','retrying','verifying'].includes(o.state));
    document.getElementById('opsText').textContent=active.length?active.length+' active operation(s)':'';
    document.getElementById('opCentre').textContent=active.length?active[0].description+': '+active[0].state:'No active operations';
    invalidateInput();
    await refreshTerminals(false);
    if(['overview','connection'].includes(page)&&!['INPUT','SELECT','TEXTAREA'].includes(document.activeElement.tagName))render();
    if(['operations','history','diagnostics'].includes(page))render();
    if(page==='transfers')await loadTransfers();
  }catch(error){
    status(error.message);
  }finally{
    refreshing=false;
  }
}
setInterval(refresh,1000);
async function refreshConn(){await post('/api/scan_devices');status('Device scan requested')}async function selectDevice(serial){storageEntries=[];scanRows=[];selectedScan.clear();await post('/api/connect',{serial});status('Connecting '+serial)}async function connectEndpoint(){await post('/api/connect',{endpoint:document.getElementById('connectEndpoint').value});status('Connecting endpoint')}async function pairNow(){await post('/api/pair',{endpoint:pairEndpoint.value,code:pairCode.value});status('Pairing requested')}async function disconnect(){await post('/api/disconnect')}
function needAuth(){if(!authChecked){alert('Confirm authorization before starting this operation.');return false}return true}
async function quickRescue(){if(!needAuth())return;let extra=[];if(!qHash.checked)extra.push('--no-hash');if(!qApk.checked)extra.push('--apk-mode','none');if(!qAppData.checked)extra.push('--no-debuggable-data');if(!qProviders.checked)extra.push('--no-providers');if(!qBugreport.checked)extra.push('--no-bugreport');await post('/api/worker',{action:'auto',extra});show('operations')}

async function chooseCase(){let p=prompt('Enter case folder path');if(p){await post('/api/settings',{active_case:p});refresh()}}async function newCase(){await post('/api/settings',{active_case:''});refresh()}
async function loadRoots(){try{let r=await api('/api/storage/roots');rootSel.innerHTML=r.roots.map(x=>`<option>${esc(x)}</option>`).join('');if(r.roots[0])changeRoot(r.roots[0])}catch(e){storageEntries=[];renderStorage();status(e.message)}}
function changeRoot(path){storageHist=[];storageFwd=[];storagePath=path;let input=document.getElementById('storagePath');if(input)input.value=path;loadStorage()}
function parentWithin(path){let root=(document.getElementById('rootSel')?.value||'/sdcard').replace(/\/$/,'');let parent=path.replace(/\/[^\/]+$/,'')||root;if(parent===path||!(parent===root||parent.startsWith(root+'/')))return root;return parent}
function renderCrumbs(){let el=document.getElementById('crumbs');if(!el)return;let parts=storagePath.split('/').filter(Boolean),cur='',links=parts.map(x=>{cur+='/'+x;return `<a href=# data-crumb="${esc(cur)}">${esc(x)}</a>`}).join(' / ');el.innerHTML='Path: '+(links||'/')}
function renderStorage(){let tb=document.getElementById('storeTable');if(!tb)return;let rows=storageEntries.filter(e=>!storageFilterText||(e.name+' '+e.path).toLowerCase().includes(storageFilterText.toLowerCase()));rows.sort((a,b)=>{if((a.kind==='D')!==(b.kind==='D'))return a.kind==='D'?-1:1;if(storageSort==='size')return (b.size||0)-(a.size||0);if(storageSort==='type')return String(a.kind).localeCompare(String(b.kind))||a.name.localeCompare(b.name);if(storageSort==='modified')return String(b.modified||'').localeCompare(String(a.modified||''));return a.name.localeCompare(b.name)});tb.innerHTML='<tr><th></th><th>Name</th><th>Type</th><th>Size</th><th>Modified</th><th>Remote path</th><th>Issue</th></tr>'+rows.map(e=>`<tr data-path="${esc(e.path)}" data-kind="${e.kind}"><td><input type=checkbox class=sel value="${esc(e.path)}"></td><td>${esc(e.name)}</td><td>${e.kind==='D'?'directory':e.kind==='F'?'file':e.kind}</td><td>${fmtSize(e.size)}</td><td>${esc(e.modified||'unavailable')}</td><td>${esc(e.path)}</td><td>${esc(e.error||'')}</td></tr>`).join('');renderCrumbs()}
async function loadStorage(){const generation=state.connection_generation;try{let input=document.getElementById('storagePath');if(input)input.value=storagePath;let r=await api('/api/storage/list?path='+encodeURIComponent(storagePath));if(generation!==state.connection_generation)return;storageEntries=r.entries;renderStorage();storeStatus.textContent=r.entries.length+' item(s)'+(r.partial?' — listing may be partial':'')}catch(e){storageEntries=[];renderStorage();status(e.message)}}
function refreshStorage(){let input=document.getElementById('storagePath');if(input)storagePath=input.value||document.getElementById('rootSel')?.value||'/sdcard';if(input)input.value=storagePath;loadStorage()}function goStorage(){storageHist.push(storagePath);storageFwd=[];storagePath=document.getElementById('storagePath').value;loadStorage()}function openEntry(path,kind){if(kind==='D'){storageHist.push(storagePath);storageFwd=[];storagePath=path;loadStorage()}}function storeUp(){storageHist.push(storagePath);storageFwd=[];storagePath=parentWithin(storagePath);loadStorage()}function storageBack(){if(!storageHist.length)return;storageFwd.push(storagePath);storagePath=storageHist.pop();loadStorage()}function storageForward(){if(!storageFwd.length)return;storageHist.push(storagePath);storagePath=storageFwd.pop();loadStorage()}
function fetchSelected(){return reviewSelection([...document.querySelectorAll('.sel:checked')].map(x=>x.value))}
async function startScan(){scanRows=[];selectedScan.clear();await post('/api/scan/start',{path:scanPath.value});renderScanRows()}async function cancelScan(){await post('/api/scan/cancel')}async function pollScan(){if(page==='scan'){let r=await api('/api/scan/results');scanRows=r.generation===state.connection_generation?r.rows:[];document.getElementById('scanStatus').textContent=r.status+(r.stats&&r.stats.duration?` — ${Number(r.stats.duration).toFixed(1)}s, first result ${Number.isFinite(Number(r.stats.time_to_first_result))?Number(r.stats.time_to_first_result).toFixed(2)+"s":"unavailable"}`:'');renderScanRows()}}setInterval(pollScan,1500);function renderScanRows(){let el=document.getElementById('scanRows');if(!el)return;document.querySelectorAll('.scanSel').forEach(x=>x.checked?selectedScan.add(x.value):selectedScan.delete(x.value));let rows=scanRows.filter(p=>!scanFilter||p.toLowerCase().includes(scanFilter.toLowerCase()));el.innerHTML=rows.slice(0,10000).map(p=>`<tr><td><input type=checkbox class=scanSel value="${esc(p)}" ${selectedScan.has(p)?'checked':''}> ${esc(p)}</td></tr>`).join('')}
function selectAllScan(){document.querySelectorAll('.scanSel').forEach(x=>x.checked=true)}function downloadScan(){let rows=scanRows.filter(p=>!scanFilter||p.toLowerCase().includes(scanFilter.toLowerCase()));let blob=new Blob([rows.join('\n')],{type:'text/plain'});let a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download='storage-scan-results.txt';a.click()}
function fetchScanSelected(){return reviewSelection([...document.querySelectorAll('.scanSel:checked')].map(x=>x.value))}
function selectOp(id){selectedOp=id;render()}async function opAction(a){if(selectedOp)await post('/api/operation/'+a,{id:selectedOp});refresh()}async function retryFailed(){for(let o of state.operations||[])if(['failed','interrupted','cancelled'].includes(o.state)&&o.kind!=='reviewed-transfer'&&(o.progress||{}).command)await post('/api/operation/retry',{id:o.id});refresh()}
async function newTerminal(){
  if(page!=='terminal')show('terminal');
  if(state.state!=='connected')return;
  try{
    const result=await post('/api/terminal/new',{generation:state.connection_generation});
    activeTerm=result.id;
    focusShellOnReady=result.id;
    await refreshTerminals(true);
  }catch(error){status(error.message)}
}
function selectTerminal(id){
  activeTerm=id;
  focusShellOnReady=null;
  render();
  document.getElementById('termOut')?.focus();
}
async function refreshTerminals(force){
  const revision=++terminalPoll;
  const result=await api('/api/terminal/list');
  if(revision!==terminalPoll)return;
  const oldSignature=terminalSignature;
  const focus=document.activeElement?.id;
  const selected=activeTerm;
  terminals=Object.fromEntries(result.sessions.map(session=>[session.id,session]));
  if(!terminals[activeTerm])activeTerm=result.sessions[0]?.id??null;
  invalidateInput();
  terminalSignature=JSON.stringify([state.state,state.connection_generation,result.sessions.map(session=>[session.id,session.state,session.error])]);
  if(page!=='terminal')return;
  if(force||oldSignature!==terminalSignature){
    const out=document.getElementById('termOut');
    const scroll=out&&out.scrollHeight-out.scrollTop-out.clientHeight>=30?out.scrollTop:null;
    const focusedButton=document.activeElement?.dataset.session;
    render();
    if(scroll!==null&&selected===activeTerm&&document.getElementById('termOut'))document.getElementById('termOut').scrollTop=scroll;
    if(focus&&document.getElementById(focus)&&!document.getElementById(focus).disabled){
      document.getElementById(focus).focus({preventScroll:true});
    }else if(focusedButton){
      [...document.querySelectorAll('[data-session]')].find(tab=>tab.dataset.session===focusedButton)?.focus();
    }else if(['termCommandInput','term-interrupt','term-close'].includes(focus)){
      document.getElementById('termOut')?.focus();
    }
  }else{
    const el=document.getElementById('termOut');
    if(el){
      const bottom=el.scrollHeight-el.scrollTop-el.clientHeight<30;
      const raw=terminals[activeTerm]?.scrollback||'';
      const shown=termSearch?raw.split('\n').filter(x=>x.toLowerCase().includes(termSearch.toLowerCase())).join('\n'):raw;
      if(el.textContent!==shown&&!getSelection()?.containsNode(el,true)){
        el.textContent=shown;
        if(bottom)el.scrollTop=el.scrollHeight;
      }
    }
  }
  if(focusShellOnReady===activeTerm&&terminalCanInput(terminals[activeTerm])){
    if(document.activeElement===document.body||['new-shell','termOut'].includes(document.activeElement.id))document.getElementById('termOut')?.focus();
    focusShellOnReady=null;
  }
}
function invalidateInput(){
  for(const [id,session] of Object.entries(terminals)){
    if(terminalCanInput(session))continue;
    delete terminalDrafts[id];
    const channel=terminalChannels.get(id);
    if(channel)channel.closed=true;
    terminalChannels.delete(id);
  }
  const field=document.getElementById('termCommandInput');
  if(field&&!terminalCanInput(terminals[activeTerm]))field.value='';
}
function sendTerminal(data,action='input'){
  const id=activeTerm;
  const session=terminals[id];
  if(!terminalCanInput(session))return;
  const generation=session.connection_generation;
  let channel=terminalChannels.get(id);
  if(!channel){
    channel={closed:false,tail:Promise.resolve(),pending:0};
    terminalChannels.set(id,channel);
  }
  if(channel.pending>=256){
    status('Terminal input queue is full. Wait for it to drain.');
    return;
  }
  channel.pending++;
  channel.tail=channel.tail.then(async()=>{
    if(channel.closed||!terminalCanInput(terminals[id]))return;
    try{
      await post('/api/terminal/'+action,{id,generation,data});
    }catch{
      // The request may have reached the PTY. Drop queued input instead of replaying it.
      channel.closed=true;
      if(terminalChannels.get(id)===channel)terminalChannels.delete(id);
      delete terminalDrafts[id];
      if(id===activeTerm){
        const field=document.getElementById('termCommandInput');
        if(field)field.value='';
      }
    }
  }).finally(()=>channel.pending--);
}
function termKey(e){
  if(e.key==='Escape'){
    e.preventDefault();
    (document.querySelector('.term-tab.active')||document.getElementById('new-shell'))?.focus();
    return;
  }
  if(e.metaKey||e.altKey||e.isComposing||e.shiftKey&&e.key==='Tab'||!terminalCanInput(terminals[activeTerm]))return;
  if(e.ctrlKey&&e.key.toLowerCase()==='v')return;
  if(e.ctrlKey&&e.key.toLowerCase()==='c'){
    e.preventDefault();
    sendTerminal('', 'interrupt');
    return;
  }
  const keys={Enter:'\n',Backspace:'\x7f',Tab:'\t',ArrowLeft:'\x1b[D',ArrowRight:'\x1b[C',ArrowUp:'\x1b[A',ArrowDown:'\x1b[B'};
  const asciiControl=e.ctrlKey&&/^[a-z]$/i.test(e.key)?String.fromCharCode(e.key.toUpperCase().charCodeAt(0)-64):null;
  const data=asciiControl??keys[e.key]??([...e.key].length===1&&!e.ctrlKey?e.key:null);
  if(data!==null){e.preventDefault();sendTerminal(data)}
}
function termPaste(e){
  if(terminalCanInput(terminals[activeTerm])){
    e.preventDefault();
    sendTerminal((e.clipboardData||window.clipboardData).getData('text'));
  }
}
async function termAction(action){
  if(!activeTerm)return;
  if(action==='interrupt'){
    sendTerminal('',action);
    return;
  }
  try{
    await post('/api/terminal/'+action,{id:activeTerm});
    await refreshTerminals(true);
  }catch(error){status(error.message)}
}
async function exportTerm(){if(!activeTerm)return;let blob=new Blob([terminals[activeTerm].scrollback||''],{type:'text/plain'});let a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download='terminal-output.txt';a.click()}
async function openCase(p){await post('/api/open_case',{path:p})}async function resumeCase(p){await post('/api/settings',{active_case:p});await refresh();show('rescue')}
async function runAdvanced(a){if(!needAuth())return alert('Open Rescue and confirm authorization first');await post('/api/worker',{action:a,extra:[]});show('operations')}async function scrcpy(){await post('/api/scrcpy');show('operations')}
let reviewedTransfer=null, transferList=[], selectedTransfer=null, transferDetail=null, macTab=null;
const transferStates=['interrupted','partial','failed','cancelled'];
const copyCategories=[['photos','Photos'],['videos','Videos'],['audio','Audio'],['documents','Documents'],['downloads','Downloads'],['app-media','App media'],['backups','Backups / archives']];
function quickCategories(){
  return copyCategories.map(([id,label])=>`<label><input type="checkbox" name="copy-category" value="${id}"> ${label}</label>`).join(' ');
}
async function reviewSelection(paths,categories=[]){
  try{
    status('Checking the selection…');
    const review=await post('/api/transfers/review',{generation:state.connection_generation,paths,categories});
    displayReview(review);status('Review ready');
  }catch(error){status(error.message)}
}
function displayReview(review,tab=null){
  reviewedTransfer={...review,tab};
  let dialog=document.getElementById('transferReview');
  if(!dialog){
    dialog=document.createElement('dialog');
    dialog.id='transferReview';
    dialog.addEventListener('close',()=>{
      const closed=reviewedTransfer;
      if(closed)post('/api/transfers/invalidate',{review:closed.review,generation:closed.generation,...(closed.tab?{tab:closed.tab}:{})}).catch(e=>status(e.message));
    });
    document.body.append(dialog);
  }
  dialog.setAttribute('aria-labelledby','reviewTitle');
  const {scope,files}=review;
  dialog.innerHTML=`<h2 id="reviewTitle">Review copy</h2>
    <p>${esc(scope.device.model)} (${esc(scope.device.serial)}) → ${esc(scope.destination)}</p>
    <p>${files.length} files · ${fmtSize(scope.known_bytes)} known · ${scope.unknown_sizes} with unknown size</p>
    ${scope.partial?'<p>Preflight was incomplete. Only the files listed here can be copied.</p>':''}
    <div class="scrollbox" style="max-height:38vh"><ul>${files.map(f=>`<li>${esc(f.path)} · ${fmtSize(f.size)}</li>`).join('')}</ul>
    ${scope.exclusions.length?`<h3>Exclusions</h3><ul>${scope.exclusions.map(f=>`<li>${esc(f.path)} · ${esc(f.reason)} ${esc(f.detail)}</li>`).join('')}</ul>`:''}</div>
    <label><input id="approveTransfer" type="checkbox" onchange="document.getElementById('confirmCopy').disabled=!this.checked||!reviewedTransfer.files.length"> I own this phone or have permission, and approve this exact selection and destination.</label>
    <div class="toolbar"><button onclick="document.getElementById('transferReview').close()">Back</button>
    <button class="primary" id="confirmCopy" onclick="acceptTransfer()" disabled>Start copy</button></div>`;
  if(!dialog.open)dialog.showModal();
}
async function acceptTransfer(){
  const dialog=document.getElementById('transferReview'),review=reviewedTransfer;
  const button=document.getElementById('confirmCopy');
  button.disabled=true;
  try{
    const accepted=await post('/api/transfers/start',{review:review.review,generation:review.generation,acknowledged:document.getElementById('approveTransfer').checked,...(review.tab?{tab:review.tab}:{})});
    dialog.close();
    selectedTransfer=accepted.id;await loadTransfers(true);
  }catch(error){status(error.message);dialog.close()}
}
async function loadTransfers(navigate=false){
  const list=await api('/api/transfers');
  transferList=list.transfers;
  transferDetail=selectedTransfer?await api('/api/transfers?id='+encodeURIComponent(selectedTransfer)):null;
  if(navigate)show('transfers');
  else if(page==='transfers'&&document.activeElement.tagName!=='BUTTON')render();
}
function transfersView(){
  const detail=transferDetail, latest=detail?.attempts.at(-1), scope=detail?.scope;
  return card('Transfers','Reviewed selections and file-level recovery',`
    <div class="toolbar">${transferList.map(t=>`<button onclick="selectedTransfer='${esc(t.id)}';loadTransfers(true)">${esc(t.scope.mode==='mac'?'Mac ADB':'Copy')} · ${esc(t.state)} · ${t.unique_saved} saved</button>`).join('')||'No reviewed transfers yet.'}</div>
    ${detail?`<h3>${esc(detail.state)} · ${esc(scope.device.model)}</h3><p>${esc(scope.destination)}</p>
      <p>${detail.unique_saved} unique saved · ${latest.counts.copied} copied this attempt · ${latest.counts.reused} checked and reused · ${detail.failed} failed · ${detail.pending} pending · ${detail.excluded} excluded</p>
      <div class="toolbar">${transferStates.includes(detail.state)?'<button onclick="resumeReviewed()">Resume copy</button>':''}
      ${['queued','preparing','copying','checking'].includes(detail.state)?'<button onclick="cancelReviewed()">Cancel copy</button>':''}</div>
      <h3>Attempts</h3><ul>${detail.attempts.map(a=>`<li>Attempt ${a.number} · ${esc(a.state)} · ${a.counts.copied} copied · ${a.counts.reused} reused · ${a.counts.failed} failed · ${a.counts.pending} pending ${esc(a.detail)}</li>`).join('')}</ul>
      <h3>Files</h3><div class="scrollbox"><ul>${detail.files.map(f=>`<li>${esc(f.path)} · ${esc(f.result.status)} · local ${esc(f.result.local_integrity||'not checked')} · phone ${esc(f.result.comparison||'not checked')}
       ${f.result.local_rel?`<div>${esc(scope.destination+'/'+f.result.local_rel)} <button onclick="revealSaved(${f.seq})">Show in Finder</button></div>`:''}
       ${esc(f.result.detail||'')}</li>`).join('')}</ul></div>
      ${scope.exclusions.length?`<h3>Exclusions from review</h3><ul>${scope.exclusions.map(f=>`<li>${esc(f.path)} · ${esc(f.reason)} ${esc(f.detail)}</li>`).join('')}</ul>`:''}`:''}`);
}
async function resumeReviewed(){
  try{
    await post('/api/transfers/resume',{id:selectedTransfer,generation:state.connection_generation,
      ...(transferDetail.scope.mode==='mac'?{tab:macTab?.id}:{})});
    await loadTransfers(true);
  }catch(error){status(error.message)}
}
async function cancelReviewed(){
  try{await post('/api/operation/cancel',{id:transferDetail.attempts.at(-1).operation});await loadTransfers(true)}
  catch(error){status(error.message)}
}
async function revealSaved(seq){
  try{await post('/api/transfers/reveal',{id:selectedTransfer,seq})}catch(error){status(error.message)}
}
function macView(){
  const ready=macTab&&macTab.generation===state.connection_generation&&state.state==='connected';
  return card('Mac ADB','Pull one exact phone file into a reviewed Mac directory',`
    <div class="toolbar"><button onclick="openMacTab()">New Mac ADB tab</button>
    <span>${macTab?esc(macTab.phone)+(ready?' · Ready':' · Disconnected'):'No tab open'}</span></div>
    <form onsubmit="event.preventDefault();runMacCommand()">
      <label for="macCommand">Mac ADB command</label>
      <input id="macCommand" class="grow" placeholder='pull "phone file" "Mac folder/"' ${ready?'':'disabled'}
       onkeydown="if(event.ctrlKey&&!event.metaKey&&event.key.toLowerCase()==='c'){event.preventDefault();interruptMac()}">
      <button ${ready?'':'disabled'}>Run</button>
      <button type="button" ${ready?'':'disabled'} onclick="interruptMac()">Interrupt copy</button></form>
    <p>Commands are pull, help and exit. Results appear in Transfers.</p>`);
}
async function openMacTab(){
  if(!confirm('I own this phone or have explicit authorization for this Mac ADB tab.'))return;
  try{macTab=await post('/api/mac-adb/new',{generation:state.connection_generation,authorized:true});render();document.getElementById('macCommand')?.focus()}
  catch(error){status(error.message)}
}
async function runMacCommand(){
  const field=document.getElementById('macCommand');
  try{
    const result=await post('/api/mac-adb/command',{tab:macTab.id,generation:macTab.generation,command:field.value});
    if(result.review)displayReview(result,macTab.id);
    else if(result.closed){macTab=null;render()}
    else status(result.message);
  }catch(error){status(error.message)}
}
async function interruptMac(){
  try{const result=await post('/api/mac-adb/interrupt',{tab:macTab.id,generation:macTab.generation});status(result.ok?'Stopping this tab’s copy…':'No active copy in this tab')}
  catch(error){status(error.message)}
}

async function refreshDiag(){state.diagnostics=await (await fetch('/api/diagnostics',{headers:{'X-Rescue-Token':TOKEN}})).text();render()}async function exportDiag(){let redacted=await (await fetch('/api/diagnostics/export',{headers:{'X-Rescue-Token':TOKEN}})).text();let blob=new Blob([redacted],{type:'text/plain'});let a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download='diagnostics.txt';a.click()}
async function saveSettings(){await post('/api/settings',{output_dir:outDir.value,case_name:caseName.value,max_workers:Number(maxWorkers.value)});status('Settings saved');refresh()}
document.addEventListener('click',e=>{let dr=e.target.closest('tr[data-serial]');if(dr){selectDevice(dr.dataset.serial);return}let b=e.target.closest('button[data-path]');if(b){if(b.className==='case-open')openCase(b.dataset.path);else resumeCase(b.dataset.path)}let c=e.target.closest('[data-crumb]');if(c){e.preventDefault();openEntry(c.dataset.crumb,'D')}});document.addEventListener('dblclick',e=>{let tr=e.target.closest('tr[data-path]');if(tr)openEntry(tr.dataset.path,tr.dataset.kind)});render();refresh();
</script></body></html>'''
