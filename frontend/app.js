// DNSForge dashboard — talks to Wails bindings (window.go.main.App),
// with a browser-preview fallback so the UI can be tested outside the app.
"use strict";

const $ = id => document.getElementById(id);
let S = null, lang = "fa", editing = null, resolverSets = [], pendingDelete = null;
let theme = localStorage.getItem("dnsforge-theme") === "light" ? "light" : "dark";
let serverTableSig = "", logOptionsSig = "", refreshBusy = false;
let logRaw = "", logViewName = "", logViewAll = false, logRefreshBusy = false;
let selected = new Set(); // server names checked for bulk actions

const I18N = {
  fa: {
    themeDark:"تیره", themeLight:"روشن", selectAll:"انتخاب همه", selectedN:"مورد انتخاب شده", applyResolver:"اعمال ریزولور", deleteSelected:"حذف انتخاب‌شده", clearSelection:"لغو انتخاب", sortBy:"چینش کانفیگ‌ها بر اساس:", testingNow:"در حال تست", colActions:"عملیات", groupProxy:"پراکسی محلی", groupTest:"تست کانفیگ‌ها", groupEngine:"موتورها و پایداری", chooseResolver:"ریزولور را انتخاب کن", pickServers:"اول کانفیگ‌ها را انتخاب کن", bulkDone:"انجام شد", bulkFailed:"ناموفق", network:"تنظیمات", networkHint:"تنظیم SOCKS5 برای دسترسی دستگاه‌های شبکه محلی.", bindAddress:"آدرس اتصال", proxyPort:"پورت", socksUser:"نام کاربری SOCKS5", socksPass:"رمز عبور SOCKS5", saveNetwork:"ذخیره تنظیمات شبکه", networkSecurity:"برای اشتراک LAN هر دو مشخصه احراز هویت اجباری است.", clearSocksAuth:"حذف مشخصات ذخیره‌شده SOCKS5", probeCount:"تعداد Probe", probeTimeout:"مهلت هر Probe (ثانیه)", downloadSize:"حجم تست سرعت (KB)", testConcurrency:"تعداد تست هم‌زمان", instanceWait:"مهلت راه‌اندازی موتور (ثانیه)", portBase:"پورت پایه موتور", monitorInterval:"فاصله بررسی سلامت (ثانیه)", restartLimit:"حداکثر ریستارت در هر بازه پایداری", autoRestart:"راه‌اندازی مجدد خودکار موتور", deleteAll:"حذف همه سرورها", showAll:"نمایش همه", resolverSet:"مجموعه Resolver", loadSet:"بارگذاری", saveSet:"ذخیره مجموعه", deleteSet:"حذف مجموعه", legacyResolvers:"Resolverهای قدیمی",
    test:"تست هوشمند", best:"اتصال بهترین سرور", multi:"اتصال چندسروره", stop:"قطع همه",
    multiNote:"اتصال‌های جدید بین تونل‌ها توزیع می‌شوند؛ پهنای‌باند یک اتصال واحد با هم جمع نمی‌شود.",
    soarKeyHint:"Base64 Ed25519 public key (32 bytes)",
    soarResolverHint:"Resolvers are shared globally; leave empty to use automatic discovery.",
    resolvers:"Resolverهای مشترک", saveResolvers:"ذخیره Resolverها", resolverNote:"برای همه کانفیگ‌ها مشترک است؛ Soar به حداقل یک Resolver واقعی نیاز دارد.",
    importTitle:"واردکردن کانفیگ‌های تجمیعی", importEngine:"موتور مقصد", importBtn:"واردکردن کانفیگ‌ها",
    workspace:"فضای کاری", dashboard:"داشبورد", localService:"سرویس محلی DNSForge", serviceStatus:"وضعیت سرویس", pageTitle:"داشبورد شبکه", pageSubtitle:"مدیریت تونل‌ها، سرورها و وضعیت اتصال", statusHint:"نمای کلی عملکرد و اتصال فعلی", live:"زنده", currentMode:"حالت عملیاتی", proxyEndpoint:"نقطه اتصال پروکسی", activeTunnels:"تونل فعال", lastTestTime:"زمان آخرین بررسی", serversHint:"وضعیت و کیفیت اتصال سرورها", serverList:"فهرست سرورها", importHint:"چند لینک را هم‌زمان وارد کنید؛ هر لینک در یک خط", resolverDescription:"فهرست مشترک برای تمام پروفایل‌ها", engineManageHint:"مدیریت موتور‌ها و فایل‌های اجرایی", logsHint:"گزارش اجرای موتور انتخاب‌شده", footerText:"مدیریت هوشمند تونل‌های DNS",
    status:"وضعیت", mode:"حالت", balancer:"پروکسی واحد (بالانسر)", instances:"نمونه‌های فعال",
    lasttest:"آخرین تست", servers:"سرورها و نتایج", noresults:"هنوز تستی اجرا نشده — «تست هوشمند» را اجرا کن.",
    colServer:"سرور", colEngine:"موتور", colDomains:"دامنه‌ها", colState:"وضعیت",
    colLat:"تاخیر", colLoss:"Loss", colSpeed:"سرعت", colRes:"ریزولور",
    addserver:"افزودن / ویرایش سرور", addhint:"(قالب مشترک؛ فقط دامنه/کلید/متد تفاوت دارد)",
    name:"نام", engine:"موتور", method:"متد", domains:"دامنه‌ها", key:"کلید",
    overrides:"override ها (JSON):", save:"ذخیره", cancel:"انصراف از ویرایش",
    engines:"موتورها و باینری‌ها", logs:"لاگ سرور", show:"نمایش",
    modes:{idle:"خاموش",testing:"در حال تست",connecting:"در حال اتصال",best:"بهترین سرور",multi:"چندسروره"},
    srcCustom:"مسیر دستی", srcEmbedded:"داخل برنامه", srcDev:"clients/ (توسعه)", srcMissing:"پیدا نشد",
    staleCustom:"⚠️ مسیر دستی ذخیره‌شده وجود ندارد؛ نسخه داخل برنامه استفاده می‌شود", staleResult:"نتیجه قدیمی", statusAlive:"آنلاین", statusFailed:"ناموفق", statusUnknown:"تست نشده", missingResolverSet:"مجموعه Resolver پیدا نشد", saveFailed:"ذخیره انجام نشد", done:"انجام شد", filterServers:"جستجوی سرورها...", filterLogs:"جستجوی لاگ...", autoRefreshLogs:"به‌روزرسانی خودکار", sortName:"نام", sortLatency:"کمترین تأخیر", sortSpeed:"بیشترین سرعت", noFilterResults:"موردی پیدا نشد", logButton:"لاگ", editButton:"ویرایش", deleteButton:"حذف", deleteConfirmTitle:"حذف سرور", cancelDelete:"انصراف", confirmDelete:"حذف قطعی", saveButton:"ذخیره", browseButton:"انتخاب فایل", noKey:"بدون کلید", notUsedSoar:"برای Soar استفاده نمی‌شود",
    resetEngine:"بازگشت به نسخه داخل برنامه", sureDel:"مطمئنی؟", reasonLbl:"علت:",
    openProxy:"⚠️ سرور با 0.0.0.0 و بدون احراز هویت — پروکسی باز روی شبکه!",
    delQ:"سرور حذف شود؟", multiQ:"چند سرور فعال شود؟", saved:"ذخیره شد",
    preview:"(حالت پیش‌نمایش مرورگر — داده قلابی)", noLog:"(لاگی موجود نیست)",
  },
  en: {
    themeDark:"Dark", themeLight:"Light", selectAll:"Select all", selectedN:"selected", applyResolver:"Apply resolver", deleteSelected:"Delete selected", clearSelection:"Clear selection", sortBy:"Sort configs by:", testingNow:"Testing", colActions:"Actions", groupProxy:"Local proxy", groupTest:"Config testing", groupEngine:"Engines & stability", chooseResolver:"Choose a resolver", pickServers:"Select configs first", bulkDone:"Done", bulkFailed:"Failed", network:"Settings", networkHint:"Configure the local SOCKS5 endpoint for LAN devices.", bindAddress:"Bind address", proxyPort:"Port", socksUser:"SOCKS5 username", socksPass:"SOCKS5 password", saveNetwork:"Save network settings", networkSecurity:"Both credentials are required for LAN sharing.", clearSocksAuth:"Clear saved SOCKS5 credentials", probeCount:"Probe count", probeTimeout:"Probe timeout (seconds)", downloadSize:"Speed test size (KB)", testConcurrency:"Test concurrency", instanceWait:"Engine startup timeout (seconds)", portBase:"Engine port base", monitorInterval:"Monitor interval (seconds)", restartLimit:"Max restarts per stability window", autoRestart:"Automatic engine restart", deleteAll:"Delete all servers", showAll:"Show all", resolverSet:"Resolver set", loadSet:"Load", saveSet:"Save set", deleteSet:"Delete set", legacyResolvers:"Legacy resolvers",
    test:"Smart test", best:"Connect best", multi:"Multi-server", stop:"Stop all",
    multiNote:"New TCP connections are distributed across tunnels; one transfer is not bandwidth-aggregated.",
    soarKeyHint:"Base64 Ed25519 public key (32 bytes)",
    soarResolverHint:"Resolvers are shared globally; leave empty to use automatic discovery.",
    resolvers:"Resolvers (shared)", saveResolvers:"Save resolvers", resolverNote:"Shared by all profiles; Soar requires at least one concrete resolver.",
    importTitle:"Import aggregate configs", importEngine:"Target engine", importBtn:"Import configs",
    workspace:"WORKSPACE", dashboard:"Dashboard", localService:"DNSForge local service", serviceStatus:"Service status", pageTitle:"Network dashboard", pageSubtitle:"Manage tunnels, servers and connection health", statusHint:"Overview of current activity and connectivity", live:"LIVE", currentMode:"Operating mode", proxyEndpoint:"Proxy endpoint", activeTunnels:"Active tunnels", lastTestTime:"Last check time", serversHint:"Server status and connection quality", serverList:"SERVER LIST", importHint:"Import multiple links at once, one link per line", resolverDescription:"Shared resolver list for all profiles", engineManageHint:"Manage engines and executable binaries", logsHint:"Execution log for the selected engine", footerText:"Smart DNS tunnel management",
    status:"Status", mode:"Mode", balancer:"Balancer (single port)", instances:"Running instances",
    lasttest:"Last test", servers:"Servers & results", noresults:"No test yet — run the Smart test.",
    colServer:"Server", colEngine:"Engine", colDomains:"Domains", colState:"State",
    colLat:"Latency", colLoss:"Loss", colSpeed:"Speed", colRes:"Resolvers",
    addserver:"Add / edit server", addhint:"(shared template; only domain/key/method differ)",
    name:"Name", engine:"Engine", method:"Method", domains:"Domains", key:"Key",
    overrides:"Overrides (JSON):", save:"Save", cancel:"Cancel edit",
    engines:"Engines & binaries", logs:"Server log", show:"Show",
    modes:{idle:"Idle",testing:"Testing",connecting:"Connecting",best:"Best server",multi:"Multi-server"},
    srcCustom:"custom path", srcEmbedded:"built into DNSForge", srcDev:"clients/ (dev)", srcMissing:"not found",
    staleCustom:"⚠️ the saved custom path does not exist; the built-in copy is used", staleResult:"stale result", statusAlive:"Online", statusFailed:"Failed", statusUnknown:"Not tested", missingResolverSet:"Resolver set missing", saveFailed:"Operation failed", done:"Done", filterServers:"Search servers...", filterLogs:"Search logs...", autoRefreshLogs:"Auto refresh", sortName:"Name", sortLatency:"Lowest latency", sortSpeed:"Highest speed", noFilterResults:"No matching servers", logButton:"log", editButton:"edit", deleteButton:"delete", deleteConfirmTitle:"Delete server", cancelDelete:"Cancel", confirmDelete:"Delete permanently", saveButton:"save", browseButton:"Browse", noKey:"no key", notUsedSoar:"Not used by Soar",
    resetEngine:"use built-in copy", sureDel:"Sure?", reasonLbl:"Reason:",
    openProxy:"⚠️ Server with 0.0.0.0 and no auth — open proxy on your LAN!",
    delQ:"Delete this server?", multiQ:"How many servers?", saved:"Saved",
    preview:"(browser preview mode — mock data)", noLog:"(no log)",
  }
};

// ---------------- bridge (Wails or fallback) ----------------
const App = window.go?.main?.App;
const bridge = App ? {
  getState: () => App.GetState(),
  startTest: () => App.StartTest(),
  testServer: n => App.TestServer(n),
  setServerResolver: (n,v) => App.UpdateServer({name:n,resolver_set:v}),
  connectBest: () => App.ConnectBest(),
  connectMulti: n => App.ConnectMulti(n),
  stopAll: () => App.DisconnectAll(),
  createServer: p => App.CreateServer(p),
  updateServer: p => App.UpdateServer(p),
  deleteServer: n => App.DeleteServer(n),
  serverDetail: n => App.GetServerDetail(n),
  saveEngine: (e,b) => App.SaveEngineBinary(e,b),
  selectEngineBinary: e => App.SelectEngineBinary(e),
  getTemplate: e => App.GetTemplate(e),
  saveTemplate: (e,t) => App.SaveTemplate(e,t),
  saveSettings: s => App.SaveSettings(s),
  getLog: n => App.GetLog(n),
  getResolvers: () => App.GetResolvers(),
  importProfiles: (s,e) => App.ImportProfiles(s,e),
  saveResolvers: s => App.SaveResolvers(s),
  getResolverSets: () => App.GetResolverSets(),
  saveResolverSet: (n,s) => App.SaveResolverSet(n,s),
  deleteResolverSet: n => App.DeleteResolverSet(n),
  deleteAllServers: () => App.DeleteAllServers(),
  getAllLogs: () => App.GetAllLogs(),
} : null;

function mockState(){
  const mk = (name, engine, dom, alive, med, loss, sp) => ({
    name, engine, engine_label: engine, domains: dom,
    key_masked: "abcd…wxyz", has_key: true, port: 18100, listen_ip: "127.0.0.1",
    encryption_method: 1, resolvers_count: 12, binary: "mock", insecure_open_proxy: false,
  });
  return {
    mode:"multi", busy:false, mode_detail:"2 instance(s) up — balancer on 127.0.0.1:1080",
    testing_servers:[], test_progress:"", last_test_ts: Date.now()/1000 - 120, version:"preview",
    servers:[ mk("demo-turbo","masterdns",["t1.demo.test"]),
      mk("demo-normal","masterdns",["t2.demo.test"]),
      mk("demo-lossy","cottendns",["t3.demo.test"]),
      mk("demo-dead","stormdns",["t4.demo.test"]) ],
    instances:[
      {name:"demo-turbo",mode:"run",status:"online",port:18100,median_ms:92,loss_pct:0,restart_count:0},
      {name:"demo-normal",mode:"run",status:"online",port:18101,median_ms:180,loss_pct:4,restart_count:1}],
    balancer:{port:1080,bind:"127.0.0.1",running:true,healthy:["demo-turbo","demo-normal"]},
    settings:{balancer_port:1080,probes:5,download_kb:200,test_concurrency:3},
    results:{
      "demo-turbo":{alive:true,median_ms:91,loss_pct:0,speed_bps:4.7e6,latencies:[88,94,90,95,89]},
      "demo-normal":{alive:true,median_ms:180,loss_pct:4,speed_bps:1.4e6,latencies:[178,183,190,175,182]},
      "demo-lossy":{alive:true,median_ms:320,loss_pct:22,speed_bps:8.9e5,latencies:[300,360,330]},
      "demo-dead":{alive:false,reason:"port never came up"}},
    engines:{
      masterdns:{key:"masterdns",label:"MasterDNS",binary:"",note:""},
      stormdns:{key:"stormdns",label:"StormDNS",binary:"",note:""},
      cottendns:{key:"cottendns",label:"CottenDNS / CottenMax",binary:"",note:""},
      soar:{key:"soar",label:"Soar (custom)",binary:"",note:""}},
  };
}

const api = bridge ? bridge : {
  async getState(){ return mockState(); },
  async startTest(){ return {ok:true,msg:"(preview)"}; },
  async testServer(){ return {ok:true,msg:"(preview)"}; },
  async setServerResolver(){ return {ok:true,msg:"(preview)"}; },
  async connectBest(){ return {ok:true,msg:"(preview)"}; },
  async connectMulti(){ return {ok:true,msg:"(preview)"}; },
  async stopAll(){ return {ok:true,msg:"(preview)"}; },
  async createServer(){ return {ok:false,msg:"(preview only)"}; },
  async updateServer(){ return {ok:false,msg:"(preview only)"}; },
  async deleteServer(){ return {ok:true}; },
  async serverDetail(){ return {error:"preview"}; },
  async saveEngine(){ return {ok:true}; },
  async selectEngineBinary(){ return {ok:false,error:"Native file picker is available in the desktop app"}; },
  async saveSettings(){ return {ok:true}; },
  async getLog(){ return "(preview) no log"; },
  async getResolvers(){ return ""; },
  async importProfiles(){ return {ok:false,msg:"(preview only)"}; },
  async saveResolvers(){ return {ok:true,msg:"(preview)"}; },
  async getResolverSets(){ return []; },
  async saveResolverSet(){ return {ok:true,msg:"(preview)"}; },
  async deleteResolverSet(){ return {ok:true,msg:"(preview)"}; },
  async deleteAllServers(){ return {ok:true,msg:"(preview)"}; },
  async getAllLogs(){ return "(preview)"; },
};

// ---------------- helpers ----------------
const t = k => I18N[lang][k];
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
const fmtMs = x => x ? Math.round(x)+"ms" : "—";
const fmtSp = x => !x ? "—" : x > 1048576 ? (x/1048576).toFixed(2)+" MB/s" : Math.round(x/1024)+" KB/s";
const ago = ts => { if(!ts) return "—"; const d = (Date.now()/1000 - ts)|0;
  if(d<60) return d+"s"; if(d<3600) return (d/60|0)+"m"; if(d<86400) return (d/3600|0)+"h";
  return (d/86400|0)+"d"; };
function toast(m){ const el=document.getElementById("toast")||mkToast(); el.textContent=m; el.classList.add("show");
  clearTimeout(el._h); el._h=setTimeout(()=>el.classList.remove("show"),2600); }
function mkToast(){ const el=document.createElement("div"); el.id="toast"; el.className="toast";
  document.body.appendChild(el); return el; }
async function apiCall(method, ...args){
  try { return await api[method](...args); }
  catch(error){
    const message=error?.message||String(error);
    console.warn("DNSForge API:",method,message);
    toast(message);
    if(method==="getState")return null;
    if(method==="getResolvers"||method==="getLog"||method==="getAllLogs")return "";
    if(method==="getResolverSets")return [];
    if(method==="serverDetail")return {error:message};
    return {ok:false,msg:message,error:message};
  }
}

function applyTheme(){
  document.body.classList.toggle("light", theme === "light");
  $("btn-theme").textContent = theme === "light" ? t("themeLight") : t("themeDark");
}

function applyLang(){
  document.documentElement.lang = lang;
  document.documentElement.dir = lang === "fa" ? "rtl" : "ltr";
  $("btn-lang").textContent = lang === "fa" ? "فارسی" : "English";
  applyTheme();
  document.querySelectorAll("[data-i]").forEach(el => {
    const v = t(el.dataset.i);
    if (typeof v === "string") el.textContent = v;
  });
  const pb = document.getElementById("preview-banner"); if (pb) pb.textContent = t("preview");
  const title = $("t-title"); if (title) title.textContent = "DNSForge";
  document.querySelectorAll("[data-placeholder-i]").forEach(el=>{ el.placeholder=t(el.dataset.placeholderI); });
  document.querySelectorAll("button, input, select, textarea").forEach(el=>{
    if (el._i) el.placeholder = el._i[lang] ?? el.placeholder;
  });
}

function spark(lat){
  if(!lat||!lat.length) return "";
  const w=110,h=34,mx=Math.max(...lat),mn=Math.min(...lat);
  const pts=lat.map((v,i)=>{
    const x=lat.length===1?w/2:(i*w/(lat.length-1));
    const y=h-4-((v-mn)/Math.max(1,mx-mn))*(h-10);
    return x.toFixed(1)+","+y.toFixed(1);}).join(" ");
  return `<svg style="height:34px;width:110px" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none">
    <polyline points="${pts}" fill="none" stroke="#22d3ee" stroke-width="2"/></svg>`;
}

function applyLogFilter(){
  const q=($("log-filter")?.value||"").toLowerCase();
  if(!q){$("log-out").textContent=logRaw;return;}
  $("log-out").textContent=logRaw.split(/\r?\n/).filter(line=>line.toLowerCase().includes(q)).join("\n");
}
async function refreshLogs(){
  if(logRefreshBusy)return;
  logRefreshBusy=true;
  try{
    if(logViewAll)logRaw=await apiCall("getAllLogs",);
    else {
      const name=logViewName||$("log-server").value;
      if(!name)return;
      logViewName=name;
      logRaw=await apiCall("getLog",name);
    }
    applyLogFilter();
  }catch(e){toast(e?.message||String(e));}
  finally{logRefreshBusy=false;}
}
// ---------------- render ----------------
function render(){
  if(!S) return;
  if(!document.getElementById("toast")) mkToast();
  applyLang();
  $("ver").textContent = "v"+(S.version||"");
  $("hdot").classList.toggle("on", (S.instances||[]).some(i=>i.status==="online"&&i.mode==="run"));
  $("st-mode").textContent = t("modes")[S.mode] || S.mode;
  const b = S.balancer || {};
  $("st-bal").textContent = b.running ? `${b.bind}:${b.port}` : "—";
  $("st-bal").style.color = b.running ? "var(--ok)" : "var(--mut)";
  $("st-inst").textContent = (S.instances||[]).filter(i=>i.mode==="run").length;
  $("st-last").textContent = ago(S.last_test_ts);
  $("mode-detail").textContent = S.mode_detail || "";
  const busy = S.busy;
  ["btn-test","btn-best","btn-multi"].forEach(id=>$(id).disabled = busy);
  $("btn-stop").disabled = !busy && S.mode==="idle" && !(S.instances||[]).length;
  const pw = $("progress-wrap");
  if (S.mode==="testing"){
    pw.style.display="block";
    $("test-progress").textContent = S.test_progress || "…";
    $("progress-bar").style.width = Math.max(0,Math.min(100,Number(S.test_progress_percent)||0)) + "%";
  } else pw.style.display = "none";
  const bindAddress = S.settings?.balancer_bind || "127.0.0.1";
  const isLoopback = ["127.0.0.1","::1","localhost"].includes(bindAddress);
  if (!isLoopback && !S.settings?.socks_auth_enabled) {
    $("open-proxy-warning").style.display="block";
    $("open-proxy-warning").textContent = t("openProxy");
  } else $("open-proxy-warning").style.display="none";

  const res = S.results || {};
  const tableSig = JSON.stringify({servers:S.servers||[],results:res,instances:(S.instances||[]).filter(i=>i.mode==="run"),testing:S.testing_servers||[],lang});
  if (tableSig !== serverTableSig) {
  const tb = $("tbody"); tb.innerHTML="";
  (S.servers||[]).forEach(sv=>{
    const r = res[sv.name] || {};
    const inst = (S.instances||[]).find(i=>i.name===sv.name && i.mode==="run");
    const testedAt = Number(r.tested_at || S.last_test_ts || 0);
    const stale = testedAt > 0 && (Date.now()/1000-testedAt) > 900;
    const state = stale ? `<span class="badge b-warn" title="${esc(t("staleResult"))}: ${esc(ago(testedAt))}">${esc(t("staleResult"))}</span>`
      : r.alive ? `<span class="badge b-ok">${esc(t("statusAlive"))}</span>`
      : r.reason ? `<span class="badge b-bad" title="${esc(r.reason)}">${esc(t("statusFailed"))}</span>
          <div class="mut small" style="white-space:normal">${esc(r.reason)}</div>` : `<span class="badge b-mut">${esc(t("statusUnknown"))}</span>`;
    const run = inst ? ` <span class="badge ${inst.status==="online"?"b-ok":inst.status==="unhealthy"?"b-warn":"b-bad"}">${inst.status}</span>` : "";
    const isSel = selected.has(sv.name);
    const testingNow = (S.testing_servers||[]).includes(sv.name);
    const tr = document.createElement("tr");
    tr.dataset.name=String(sv.name||"").toLowerCase();
    tr.dataset.engine=String(sv.engine_label||sv.engine||"").toLowerCase();
    tr.dataset.latency=String(Number(r.median_ms ?? inst?.median_ms ?? Number.POSITIVE_INFINITY));
    tr.dataset.speed=String(Number(r.speed_bps ?? inst?.speed_bps ?? 0));
    tr.classList.toggle("is-testing", testingNow);
    tr.innerHTML = `
      <td class="col-check"><input type="checkbox" data-select="${esc(sv.name)}" aria-label="${esc(sv.name)}" ${isSel?"checked":""}></td>
      <td><b>${esc(sv.name)}</b>${sv.has_key?"":` <span class="badge b-bad">${esc(t("noKey"))}</span>`}${testingNow?` <span class="badge b-info">${esc(t("testingNow"))}</span>`:""}</td>
      <td class="col-engine"><span class="badge b-mut">${esc(sv.engine_label||sv.engine)}</span></td>
      <td class="col-domains mut small">${(sv.domains||[]).map(esc).join("<br>")||"—"}${sv.resolver_set_missing?`<div><span class="badge b-warn">${esc(t("missingResolverSet"))}</span></div>`:""}</td>
      <td>${state}${run}</td>
      <td class="col-lat"><div>${fmtMs(r.median_ms ?? inst?.median_ms)}</div>${spark(r.latencies)}</td>
      <td class="col-loss">${r.loss_pct!=null?r.loss_pct+"%":"—"}</td>
      <td class="col-speed">${fmtSp(r.speed_bps ?? inst?.speed_bps)}</td>
      <td class="col-res">
        <select class="small server-resolver" data-resolver="${esc(sv.name)}" title="${esc(t("resolverSet"))}" aria-label="${esc(t("resolverSet"))}">
          <option value="">Default</option>${resolverSets.map(x=>`<option value="${esc(x.name)}" ${sv.resolver_set===x.name?"selected":""}>${esc(x.name)}</option>`).join("")}
        </select>
        <div class="mut small">${r.resolvers_alive!=null?`${r.resolvers_alive}/${r.resolvers_total}`:(sv.resolvers_count||"—")}</div></td>
      <td class="col-actions"><button class="small" data-test="${esc(sv.name)}" title="${esc(t("test"))}">▶</button> <button class="small" data-del="${esc(sv.name)}" title="${esc(t("deleteButton"))}">🗑</button></td>`;
    tb.appendChild(tr);
  });
  serverTableSig = tableSig;
  }
  applyServerFilters();
  // selects
  const enames = Object.keys(S.engines||{});
  const sel = $("sv-engine");
  if (sel.options.length !== enames.length){
    sel.innerHTML = enames.map(n=>`<option value="${esc(n)}">${esc(S.engines[n].label||n)}</option>`).join("");
  }
  syncEngineForm();
  const logSig = JSON.stringify((S.servers||[]).map(s=>s.name));
  if (logSig !== logOptionsSig) {
    const previousLog = $("log-server").value;
    $("log-server").innerHTML = (S.servers||[]).map(s=>`<option value="${esc(s.name)}">${esc(s.name)}</option>`).join("");
    if ((S.servers||[]).some(s=>s.name===previousLog)) $("log-server").value=previousLog;
    logOptionsSig = logSig;
  }
  renderEngines(enames);
  // settings inputs
  const st = S.settings || {};
  if (!$("network-panel").dataset.loaded) {
    $("set-bind").value=st.balancer_bind||"127.0.0.1"; $("set-port").value=st.balancer_port||1080;
    $("set-user").value=st.socks_user||""; $("set-pass").value=""; $("clear-socks-auth").checked=false;
    $("set-pass").placeholder=st.socks_auth_enabled?(lang==="fa"?"رمز ذخیره شده؛ برای حفظ آن خالی بگذار":"Saved password; leave blank to keep it"):(lang==="fa"?"رمز عبور پراکسی":"Proxy password");
    $("set-probes").value=st.probes??5;
    $("set-probe-timeout").value=st.probe_timeout_s??8;
    $("set-download-kb").value=st.download_kb??200;
    $("set-concurrency").value=st.test_concurrency??3;
    $("set-instance-wait").value=st.test_instance_wait_s??75;
    $("set-port-base").value=st.port_base??18100;
    $("set-monitor-interval").value=st.monitor_interval_s??5;
    $("set-restart-max").value=st.auto_restart_max??3;
    $("set-auto-restart").checked=st.auto_restart!==false;
    $("network-panel").dataset.loaded="1";
  }
  if (!$("sv-resolver-set").dataset.loaded) {
    $("sv-resolver-set").innerHTML='<option value="">Default</option>'+resolverSets.map(x=>'<option value="'+esc(x.name)+'">'+esc(x.name)+'</option>').join("");
    $("sv-resolver-set").dataset.loaded="1";
  }
}

function applyServerFilters(){
  const q=($("server-filter")?.value||"").trim().toLowerCase();
  const sort=$("server-sort")?.value||"name";
  const tbody=$("tbody");
  const rows=[...tbody.querySelectorAll("tr")];
  const visible=rows.filter(row=>!q||row.dataset.name.includes(q)||row.dataset.engine.includes(q)||row.textContent.toLowerCase().includes(q));
  visible.sort((a,b)=>{
    if(sort==="latency")return Number(a.dataset.latency)-Number(b.dataset.latency);
    if(sort==="speed")return Number(b.dataset.speed)-Number(a.dataset.speed);
    return a.dataset.name.localeCompare(b.dataset.name);
  });
  rows.forEach(row=>row.style.display=visible.includes(row)?"":"none");
  visible.forEach(row=>tbody.appendChild(row));
  $("no-results").style.display=visible.length?"none":"block";
  if(!visible.length)$("no-results").textContent=q?t("noFilterResults"):t("noresults");
  $("server-count").textContent=`${visible.length} / ${rows.length}`;
  syncSelectionUI();
}

// ---------------- server selection (bulk actions) ----------------
function rowCheckboxes(visibleOnly){
  return [...$("tbody").querySelectorAll("tr")]
    .filter(r=>!visibleOnly || r.style.display!=="none")
    .map(r=>r.querySelector("input[data-select]")).filter(Boolean);
}
function syncSelectionUI(){
  const names=new Set((S?.servers||[]).map(sv=>sv.name));
  for(const n of [...selected]) if(!names.has(n)) selected.delete(n);
  rowCheckboxes(false).forEach(cb=>{ cb.checked=selected.has(cb.dataset.select); });
  const vis=rowCheckboxes(true);
  const on=vis.filter(cb=>cb.checked).length;
  const all=$("select-all");
  all.checked=vis.length>0 && on===vis.length;
  all.indeterminate=on>0 && on<vis.length;
  $("bulk-count").textContent=String(selected.size);
  $("bulk-bar").style.display=selected.size?"flex":"none";
}
$("server-filter").addEventListener("input",applyServerFilters);
$("server-sort").addEventListener("change",applyServerFilters);

// Engine rows are rebuilt only when the data changes and the user is not typing
// in one of them (a 2-second re-render used to wipe the path being edited).
let engSig = "";
function syncEngineForm(){
  const isSoar = $("sv-engine").value === "soar";
  $("sv-method").disabled = isSoar;
  $("sv-method").title = isSoar ? t("notUsedSoar") : "";
  $("sv-key").placeholder = isSoar ? t("soarKeyHint") : (editing ? (lang==="fa"?"برای حفظ کلید فعلی خالی بگذار":"Leave blank to keep saved key") : "");

}

function renderEngines(enames){
  const sig = JSON.stringify(S.engines || {}) + lang;
  if (sig === engSig) return;
  const active = document.activeElement;
  if (active && active.dataset && active.dataset.bin) return;
  engSig = sig;
  const er = $("engines-rows"); er.innerHTML = "";
  const srcLabel = { custom: t("srcCustom"), embedded: t("srcEmbedded"), dev: t("srcDev"), missing: t("srcMissing") };
  enames.forEach(n=>{
    const e = S.engines[n];
    const row = document.createElement("div");
    row.className = "row"; row.style.marginBottom = "6px"; row.style.flexWrap = "wrap";
    const warn = e.custom_missing ? `<div class="warn-note small" style="width:100%">${t("staleCustom")}</div>` : "";
    row.innerHTML = `<b class="small" style="min-width:170px">${esc(e.label||n)}</b>
      <span class="badge b-mut">${esc(srcLabel[e.source] || e.source || "")}</span>
      <input dir="ltr" style="width:300px" data-bin="${esc(n)}" value="${esc(e.binary||"")}"
        placeholder="(${esc(t("srcEmbedded"))})">
      <button class="small" data-binbrowse="${esc(n)}">${esc(t("browseButton"))}</button>
      <button class="small" data-binsave="${esc(n)}">${esc(t("saveButton"))}</button>
      <button class="small" data-binreset="${esc(n)}" title="${esc(t("resetEngine"))}">↺</button>
      <span class="mut small">${esc(e.note||"")}</span>${warn}`;
    er.appendChild(row);
  });
}

async function refresh(){
  if (refreshBusy) return;
  refreshBusy = true;
  try {
    S = await apiCall("getState");
    if (!S) return;
    render();
    if ($("log-auto-refresh")?.checked && $("logs-panel").style.display !== "none" && (logViewAll || logViewName || $("log-server").value)) refreshLogs();
    if (!$("global-resolvers").dataset.loaded) {
      $("global-resolvers").value=await apiCall("getResolvers",);
      $("global-resolvers").dataset.loaded="1";
    }
  } catch(e) {
    console.warn(e);
    toast(e?.message || String(e));
  } finally {
    refreshBusy = false;
  }
}

window.addEventListener("error", event => {
  toast(event.message || "Unexpected UI error");
});
window.addEventListener("keydown", async event => {
  if (event.key === "Escape") {
    if ($("delete-modal").style.display !== "none") {
      pendingDelete=null;
      $("delete-modal").style.display="none";
      return;
    }
    // Escape inside a form field only leaves the field; it must not stop tunnels.
    if (/^(INPUT|TEXTAREA|SELECT)$/.test(event.target?.tagName || "")) return;
    if (S?.busy) { await apiCall("stopAll",); refresh(); return; }
    if (editing) { resetForm(); return; }
  }
  if (event.ctrlKey && !event.shiftKey && event.key.toLowerCase() === "t") {
    event.preventDefault();
    if (S?.busy) { toast(lang==="fa"?"یک عملیات در حال اجراست":"An operation is already running"); return; }
    await apiCall("startTest",);
    refresh();
  }
  if (event.ctrlKey && event.shiftKey && event.key.toLowerCase() === "l") {
    event.preventDefault();
    setView("logs-panel");
  }
});

// ---------------- events ----------------
$("btn-test").onclick = async ()=>{ const r = await apiCall("startTest"); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-best").onclick = async ()=>{ const r = await apiCall("connectBest"); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
// prompt()/confirm() are not available in the Wails WebView, so inputs are inline.
$("btn-multi").onclick = async ()=>{
  const n = parseInt($("multi-count").value, 10) || 2;
  const r = await apiCall("connectMulti",n); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-stop").onclick = async ()=>{ const r = await apiCall("stopAll"); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-lang").onclick = ()=>{ lang = lang==="fa" ? "en" : "fa"; applyLang(); renderResolverSetOptions(); render(); };
$("btn-theme").onclick = ()=>{ theme = theme==="dark" ? "light" : "dark"; localStorage.setItem("dnsforge-theme",theme); applyTheme(); };
$("sv-engine").addEventListener("change", syncEngineForm);

$("btn-sv-save").onclick = async ()=>{
  const name=editing||$("sv-name").value.trim();
  const domains=$("sv-domains").value.split(",").map(x=>x.trim()).filter(Boolean);
  const domainPattern=/^(?=.{1,253}$)(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/;
  if(!name){toast(lang==="fa"?"نام سرور الزامی است":"Server name is required");$("sv-name").focus();return;}
  if(!domains.length||domains.some(d=>!domainPattern.test(d))){toast(lang==="fa"?"دامنه نامعتبر است":"Invalid domain");$("sv-domains").focus();return;}
  const key=$("sv-key").value.trim();
  if(!editing&&!key){toast(lang==="fa"?"کلید الزامی است":"Key is required");$("sv-key").focus();return;}
  let overrides;
  try{
    overrides=JSON.parse($("sv-overrides").value||"{}");
    if(!overrides||Array.isArray(overrides)||typeof overrides!=="object")throw new Error("Overrides must be a JSON object");
  }catch(e){toast(e.message||"Invalid overrides JSON");$("sv-overrides").focus();return;}
  const body = { name, engine: $("sv-engine").value, method: parseInt($("sv-method").value),
    domains: domains.join(","), key, resolver_set: $("sv-resolver-set").value, overrides: JSON.stringify(overrides) };
  const r = editing ? await apiCall("updateServer",body) : await apiCall("createServer",body);
  toast(r.msg || r.error || "");
  if (r.ok){ resetForm(); refresh(); }
};
$("btn-sv-cancel").onclick = ()=> resetForm();
document.addEventListener("change", e=>{
  const el=e.target;
  if(el?.id==="select-all"){
    rowCheckboxes(true).forEach(cb=>{ if(el.checked) selected.add(cb.dataset.select); else selected.delete(cb.dataset.select); });
    syncSelectionUI();
    return;
  }
  if(el?.matches?.("input[data-select]")){
    if(el.checked) selected.add(el.dataset.select); else selected.delete(el.dataset.select);
    syncSelectionUI();
  }
});
function resetForm(){
  ["sv-name","sv-domains","sv-key"].forEach(id=>$(id).value="");
  $("sv-name").disabled=false; $("sv-engine").disabled=false;
  $("sv-method").value="1"; syncEngineForm(); $("sv-overrides").value="{}"; $("sv-resolver-set").value="";
  $("sv-editing").textContent=""; editing=null;
  $("btn-sv-cancel").style.display="none";
}
async function loadEdit(name){
  const d = await apiCall("serverDetail",name);
  if (d.error){ toast(d.error); return; }
  editing = name;
  setView("servers-panel");
  $("sv-name").value=name; $("sv-name").disabled=true;
  $("sv-engine").value=d.engine; $("sv-engine").disabled=true;
  syncEngineForm();
  $("sv-method").value=String(d.method??"1");
  $("sv-domains").value=(d.domains||[]).join(", ");
  $("sv-key").value="";
  $("sv-key").placeholder=lang==="fa"?"برای حفظ کلید فعلی خالی بگذار":"Leave blank to keep the saved key";
  $("sv-overrides").value=JSON.stringify(d.overrides||{});
  const selectedSet=d.resolver_set||"";
  if(selectedSet&&!Array.from($("sv-resolver-set").options).some(o=>o.value===selectedSet)){
    const option=document.createElement("option");option.value=selectedSet;option.textContent=t("missingResolverSet")+": "+selectedSet;$("sv-resolver-set").append(option);
  }
  $("sv-resolver-set").value=selectedSet;
  setView("servers-panel");
  $("sv-editing").textContent=name;
  $("btn-sv-cancel").style.display="inline-block";
}
$("btn-delete-cancel").onclick=()=>{
  pendingDelete=null;
  $("delete-modal").style.display="none";
};
$("btn-delete-confirm").onclick=async()=>{
  if(!pendingDelete)return;
  const names=Array.isArray(pendingDelete)?pendingDelete:[pendingDelete];
  pendingDelete=null;
  $("delete-modal").style.display="none";
  const failed=[];let last=null;
  for(const n of names){
    const r=await apiCall("deleteServer",n);
    last=r;
    if(r?.ok) selected.delete(n); else failed.push(`${n}: ${r?.msg||r?.error||""}`.trim());
  }
  if(names.length===1) toast(last?.msg||last?.error||(last?.ok?t("done"):t("saveFailed")));
  else toast(`${t("bulkDone")}: ${names.length-failed.length}/${names.length}${failed.length?` — ${t("bulkFailed")}: ${failed.join(" | ")}`:""}`);
  serverTableSig="";
  refresh();
};
$("btn-resolvers-save").onclick = async ()=>{ const r=await apiCall("saveResolvers",$("global-resolvers").value); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-import").onclick = async ()=>{ const raw=$("import-links").value.trim(); if(!raw){toast(lang==="fa"?"لینک کانفیگ را وارد کن":"Paste config links first");return;} const r=await apiCall("importProfiles",raw,$("import-engine").value); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); if(r.ok){$("import-links").value="";$("global-resolvers").dataset.loaded="";refresh();} };
$("btn-log").onclick = async ()=>{
  logViewAll=false; logViewName=$("log-server").value; await refreshLogs(); if(!logRaw)$("log-out").textContent=t("noLog");
};
$("btn-log-all").onclick=async()=>{
  logViewAll=true; logViewName=""; await refreshLogs(); if(!logRaw)$("log-out").textContent=t("noLog");
};
$("log-filter").addEventListener("input",applyLogFilter);
$("log-auto-refresh").addEventListener("change",()=>{if($("log-auto-refresh").checked)refreshLogs();});
$("btn-bulk-clear").onclick=()=>{ selected.clear(); syncSelectionUI(); };
$("btn-bulk-delete").onclick=()=>{
  if(!selected.size){toast(t("pickServers"));return;}
  pendingDelete=[...selected];
  $("delete-modal-name").textContent=pendingDelete.join(", ");
  $("delete-modal").style.display="grid";
  $("btn-delete-confirm").focus();
};
$("btn-bulk-resolver").onclick=async()=>{
  const sel=$("bulk-resolver");
  if(!selected.size){toast(t("pickServers"));return;}
  if(sel.selectedIndex===0){toast(t("chooseResolver"));return;}
  const names=[...selected];
  const failed=[];
  for(const n of names){
    const r=await apiCall("setServerResolver",n,sel.value);
    if(!r?.ok) failed.push(n);
  }
  toast(`${t("bulkDone")}: ${names.length-failed.length}/${names.length}${failed.length?` — ${t("bulkFailed")}: ${failed.join(", ")}`:""}`);
  serverTableSig="";
  refresh();
};
$("btn-resolver-set-save").onclick=async()=>{
 const r=await apiCall("saveResolverSet",$("resolver-set-name").value,$("resolver-set-text").value);toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed")));
 if(r.ok){resolverSets=await apiCall("getResolverSets",);$("sv-resolver-set").dataset.loaded="";serverTableSig="";render();renderResolverSetOptions();}
};
$("btn-resolver-set-load").onclick=()=>{const x=resolverSets.find(x=>x.name===$("resolver-set-list").value);if(x){$("resolver-set-name").value=x.name;$("resolver-set-text").value=x.text||"";}};
$("btn-resolver-set-delete").onclick=async()=>{
 const n=$("resolver-set-list").value;if(!n){toast(lang==="fa"?"یک مجموعه Resolver انتخاب کن":"Select a resolver set");return;}const r=await apiCall("deleteResolverSet",n);toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed")));
 if(r.ok){resolverSets=await apiCall("getResolverSets",);$("sv-resolver-set").dataset.loaded="";serverTableSig="";render();renderResolverSetOptions();}
};
$("btn-network-save").onclick=async()=>{
 const numeric=[
  ["set-port","balancer_port",1,65535],
  ["set-probes","probes",1,50],
  ["set-probe-timeout","probe_timeout_s",1,120],
  ["set-download-kb","download_kb",1,50000],
  ["set-concurrency","test_concurrency",1,32],
  ["set-instance-wait","test_instance_wait_s",5,300],
  ["set-port-base","port_base",1024,60000],
  ["set-monitor-interval","monitor_interval_s",1,300],
  ["set-restart-max","auto_restart_max",0,20]
 ];
 const clearAuth=$("clear-socks-auth").checked;
 const settings={balancer_bind:$("set-bind").value,socks_user:clearAuth?"":$("set-user").value.trim(),socks_pass:clearAuth?"":$("set-pass").value,clear_socks_auth:clearAuth,auto_restart:$("set-auto-restart").checked};
 for(const [id,key,min,max] of numeric){
  const n=Number($(id).value);
  if(!Number.isInteger(n)||n<min||n>max){toast(key+" must be "+min+".."+max);$(id).focus();return;}
  settings[key]=n;
 }
 const r=await apiCall("saveSettings",settings);
 if(!r?.ok){toast(r?.error||"Could not save settings");return;}
 toast(lang==="fa"?"تنظیمات ذخیره شد":"Settings saved");
 $("network-panel").dataset.loaded="";
 refresh();
};


document.addEventListener("change", async e=>{
  const select=e.target;
  if(!select?.matches("select[data-resolver]")) return;
  const name=select.dataset.resolver, value=select.value;
  select.disabled=true;
  const r=await apiCall("setServerResolver",name,value);
  if(!r?.ok){toast(r?.msg||r?.error||t("saveFailed"));refresh();}
  else {toast(t("saved"));refresh();}
  select.disabled=false;
});
document.addEventListener("click", async e=>{
  const d = e.target?.dataset || {};
  if (d.test){ const r=await apiCall("testServer",d.test); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); }
  if (d.del){
    pendingDelete = d.del;
    $("delete-modal-name").textContent = d.del;
    $("delete-modal").style.display = "grid";
    $("btn-delete-confirm").focus();
    return;
  }
  if (d.binbrowse){
    const r = await apiCall("selectEngineBinary",d.binbrowse);
    if (!r?.ok) { if (!r?.cancelled) toast(r?.error || "Could not select executable"); return; }
    engSig = ""; toast(t("saved")); refresh(); return;
  }
  if (d.binsave){
    const inp = [...document.querySelectorAll("input[data-bin]")].find(i => i.dataset.bin === d.binsave);
    const r = await apiCall("saveEngine",d.binsave, inp ? inp.value.trim() : "");
    if (!r?.ok) { toast(r?.error || "Could not save engine path"); return; }
    engSig = ""; toast(t("saved")); refresh(); return;
  }
  if (d.binreset){
    const r = await apiCall("saveEngine",d.binreset, "");
    if (!r?.ok) { toast(r?.error || "Could not reset engine path"); return; }
    engSig = ""; toast(t("saved")); refresh(); return;
  }
});

function renderResolverSetOptions(){
 $("bulk-resolver").innerHTML='<option value="" disabled selected>'+esc(t("chooseResolver"))+'</option><option value="">Default</option>'+resolverSets.map(x=>'<option value="'+esc(x.name)+'">'+esc(x.name)+'</option>').join("");
 $("resolver-set-list").innerHTML='<option value="">New resolver set</option>'+resolverSets.map(x=>'<option value="'+esc(x.name)+'">'+esc(x.name)+'</option>').join("");
 $("sv-resolver-set").innerHTML='<option value="">Default</option>'+resolverSets.map(x=>'<option value="'+esc(x.name)+'">'+esc(x.name)+'</option>').join("");
}
async function loadResolverSets(){try{resolverSets=await apiCall("getResolverSets",);renderResolverSetOptions();serverTableSig="";if(S)render();}catch(e){console.warn(e);}}
function setView(target){
 const content=document.querySelector(".content");[...content.children].forEach(el=>el.style.display="none");
 const show=id=>{const el=$(id);if(el)el.style.display="";};
 if(!target||target==="overview"){["overview","status-panel","servers-panel"].forEach(show);target="overview";}
 else if(target==="servers-panel"){["servers-panel","profile-panel"].forEach(show);}
 else show(target);
 document.querySelectorAll(".nav-link").forEach(a=>a.classList.toggle("active",a.getAttribute("href")==="#"+target));
 const active=document.querySelector(".nav-link.active [data-i]");if(active)document.querySelector(".crumb b").textContent=active.textContent;
 document.querySelector(".content").classList.toggle("scrollable", target!=="overview");
}
document.querySelectorAll(".nav-link").forEach(a=>a.addEventListener("click",e=>{e.preventDefault();setView(a.getAttribute("href").slice(1));}));
applyLang();loadResolverSets();setView("overview");
async function refreshLoop(){ await refresh(); setTimeout(refreshLoop, S?.busy ? 1000 : 5000); }
refreshLoop();
window.addEventListener("unhandledrejection", e=>{ console.warn(e.reason); toast(e.reason?.message || String(e.reason || "Unexpected error")); });
if (!bridge) {
  document.body.insertAdjacentHTML("afterbegin",
    `<div id="preview-banner" class="warn-note" style="max-width:1040px;margin:12px auto">${t("preview")}</div>`);
}
