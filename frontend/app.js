// DNSForge dashboard — talks to Wails bindings (window.go.main.App),
// with a browser-preview fallback so the UI can be tested outside the app.
"use strict";

const $ = id => document.getElementById(id);
let S = null, lang = "fa", editing = null, resolverSets = [], pendingDelete = null;
let theme = localStorage.getItem("dnsforge-theme") === "light" ? "light" : "dark";
let logOptionsSig = "", refreshBusy = false;
let logRaw = "", logViewName = "", logViewAll = false, logRefreshBusy = false;
let selected = new Set();          // server names checked for bulk actions
let rowMap = new Map();            // server name -> table row
let structSig = "";                // what the row set depends on (names, sets, language)
let rebuildPending = false;        // rows change while a resolver dropdown is open
let connFilter = "all";            // all | alive | failed | unknown

const I18N = {
  fa: {
    themeDark:"تیره", themeLight:"روشن", selectAll:"انتخاب همه", selectedN:"مورد انتخاب شده", applyResolver:"اعمال ریزولور", deleteSelected:"حذف انتخاب‌شده", clearSelection:"لغو انتخاب", sortBy:"چینش کانفیگ‌ها بر اساس:", testingNow:"در حال تست", colActions:"عملیات", groupProxy:"پراکسی محلی", groupTest:"تست کانفیگ‌ها", groupEngine:"موتورها و پایداری", chooseResolver:"ریزولور را انتخاب کن", pickServers:"اول کانفیگ‌ها را انتخاب کن", bulkDone:"انجام شد", bulkFailed:"ناموفق", network:"تنظیمات", networkHint:"تنظیم SOCKS5 برای دسترسی دستگاه‌های شبکه محلی.", bindAddress:"آدرس اتصال", proxyPort:"پورت", socksUser:"نام کاربری SOCKS5", socksPass:"رمز عبور SOCKS5", saveNetwork:"ذخیره تنظیمات", networkSecurity:"برای اشتراک LAN هر دو مشخصه احراز هویت اجباری است.", clearSocksAuth:"حذف مشخصات ذخیره‌شده SOCKS5", probeCount:"تعداد Probe", probeTimeout:"مهلت هر Probe (ثانیه)", downloadSize:"حجم تست سرعت (KB)", testConcurrency:"تعداد تست هم‌زمان", instanceWait:"مهلت راه‌اندازی موتور (ثانیه)", portBase:"پورت پایه موتور", monitorInterval:"فاصله بررسی سلامت (ثانیه)", restartLimit:"حداکثر ریستارت در هر بازه پایداری", autoRestart:"راه‌اندازی مجدد خودکار موتور", showAll:"نمایش همه", resolverSet:"مجموعه Resolver", loadSet:"بارگذاری", saveSet:"ذخیره مجموعه", deleteSet:"حذف مجموعه", legacyResolvers:"Resolverهای legacy",
    test:"تست هوشمند", best:"اتصال بهترین سرور", multi:"اتصال چندسروره", stop:"قطع همه",
    soarKeyHint:"کلید عمومی Ed25519 به‌صورت Base64 (۳۲ بایت)",
    resolvers:"Resolverهای مشترک", saveResolvers:"ذخیره Resolverها", resolverNote:"برای همه کانفیگ‌ها مشترک است؛ Soar به حداقل یک Resolver واقعی نیاز دارد.",
    workspace:"فضای کاری", dashboard:"داشبورد", localService:"سرویس محلی DNSForge", serviceStatus:"وضعیت سرویس", pageTitle:"داشبورد شبکه", pageSubtitle:"مدیریت تونل‌ها، کانفیگ‌ها و وضعیت اتصال", statusHint:"نمای کلی عملکرد و اتصال فعلی", live:"زنده", currentMode:"حالت عملیاتی", proxyEndpoint:"نقطه اتصال پروکسی", activeTunnels:"تونل‌های فعال", activeHint:"موتورهایی که الان در حال اتصال هستند", noActive:"هیچ تونل فعالی نیست", lastTestTime:"زمان آخرین بررسی", connectionsHint:"کانفیگ‌های تونل DNS، وضعیت و ریزولور هر کدام",
    importSub:"لینک‌های SOAR، MasterDNS، StormDNS یا CottenDNS را هر کدام در یک خط وارد کنید.", importLabel:"کانفیگ‌ها", importLegacy:"گزینه‌های لینک legacy", importLegacyEngine:"موتور برای خطوط دامنه و کلید ساده", importCancel:"انصراف", importDo:"واردکردن", importEmpty:"لینک کانفیگ را وارد کن", importTitle:"واردکردن کانفیگ‌ها", importConfigs:"واردکردن", newConfig:"کانفیگ جدید", total:"مجموع", testAll:"تست همه", testOne:"تست", filterAll:"همه", reachable:"در دسترس", failed:"ناموفق", notChecked:"تست نشده", colProfile:"کانفیگ", active:"فعال", staleResult:"نتیجه قدیمی",
    smTitleNew:"کانفیگ جدید", smTitleEdit:"ویرایش کانفیگ", smSub:"کانفیگ تونل DNS", smName:"نام", smEngine:"نوع ورود (موتور)", smDomains:"دامنه‌های تونل DNS", smDomainsHint:"هر دامنه در یک خط؛ همه باید به یک سرور تونل اشاره کنند.", smKey:"کلید رمزنگاری", smEncryption:"رمزنگاری", smResolver:"پروفایل ریزولور", smAdvanced:"گزینه‌های پیشرفته (JSON)", smCancel:"انصراف", smSave:"ذخیره", showPw:"نمایش", hidePw:"پنهان", errName:"نام کانفیگ الزامی است", errDomains:"حداقل یک دامنه معتبر لازم است", errKey:"کلید رمزنگاری الزامی است", errOverrides:"فرمت JSON این بخش نامعتبر است",
    ctxPaste:"جای‌گذاری", ctxCopy:"کپی", ctxCut:"برش", ctxSelectAll:"انتخاب همه", pasteFailed:"خواندن کلیپ‌بورد انجام نشد",
    status:"وضعیت", mode:"حالت", balancer:"پروکسی واحد (بالانسر)", instances:"نمونه‌های فعال",
    lasttest:"آخرین تست", servers:"کانفیگ‌ها", noresults:"کانفیگی وجود ندارد. با «کانفیگ جدید» یا «واردکردن» شروع کن.",
    colDomains:"دامنه‌ها", colState:"وضعیت", colRes:"ریزولور",
    name:"نام", engine:"موتور", method:"متد", domains:"دامنه‌ها", key:"کلید",
    engines:"موتورها و باینری‌ها", logs:"لاگ سرور", show:"نمایش",
    modes:{idle:"خاموش",testing:"در حال تست",connecting:"در حال اتصال",best:"بهترین سرور",multi:"چندسروره"},
    srcCustom:"مسیر دستی", srcEmbedded:"داخل برنامه", srcDev:"clients/ (توسعه)", srcMissing:"پیدا نشد",
    staleCustom:"⚠️ مسیر دستی ذخیره‌شده وجود ندارد؛ نسخه داخل برنامه استفاده می‌شود",
    missingResolverSet:"مجموعه Resolver پیدا نشد", saveFailed:"ذخیره انجام نشد", done:"انجام شد", filterServers:"جستجوی کانفیگ‌ها...", filterLogs:"جستجوی لاگ...", autoRefreshLogs:"به‌روزرسانی خودکار", sortName:"نام", sortLatency:"کمترین تأخیر", sortSpeed:"بیشترین سرعت", noFilterResults:"موردی پیدا نشد", deleteButton:"حذف", deleteConfirmTitle:"حذف کانفیگ", cancelDelete:"انصراف", confirmDelete:"حذف قطعی", noKey:"بدون کلید", notUsedSoar:"برای Soar استفاده نمی‌شود",
    resetEngine:"بازگشت به نسخه داخل برنامه", browseButton:"انتخاب فایل", saveButton:"ذخیره", preview:"(حالت پیش‌نمایش مرورگر — داده قلابی)", noLog:"(لاگی موجود نیست)", saved:"ذخیره شد",
    multiNote:"اتصال‌های جدید بین تونل‌ها توزیع می‌شوند؛ پهنای‌باند یک اتصال واحد با هم جمع نمی‌شود.",
    resolverDescription:"فهرست Resolver مشترک برای همه کانفیگ‌ها", engineManageHint:"مدیریت موتورها و مسیر فایل‌های اجرایی", logsHint:"گزارش اجرای موتور انتخاب‌شده", footerText:"مدیریت تونل DNS هوشمند",
  },
  en: {
    themeDark:"Dark", themeLight:"Light", selectAll:"Select all", selectedN:"selected", applyResolver:"Apply resolver", deleteSelected:"Delete selected", clearSelection:"Clear selection", sortBy:"Sort configs by:", testingNow:"Testing", colActions:"Actions", groupProxy:"Local proxy", groupTest:"Config testing", groupEngine:"Engines & stability", chooseResolver:"Choose a resolver", pickServers:"Select configs first", bulkDone:"Done", bulkFailed:"Failed", network:"Settings", networkHint:"Configure the local SOCKS5 endpoint for LAN devices.", bindAddress:"Bind address", proxyPort:"Port", socksUser:"SOCKS5 username", socksPass:"SOCKS5 password", saveNetwork:"Save settings", networkSecurity:"Both credentials are required for LAN sharing.", clearSocksAuth:"Clear saved SOCKS5 credentials", probeCount:"Probe count", probeTimeout:"Probe timeout (seconds)", downloadSize:"Speed test size (KB)", testConcurrency:"Test concurrency", instanceWait:"Engine startup timeout (seconds)", portBase:"Engine port base", monitorInterval:"Monitor interval (seconds)", restartLimit:"Max restarts per stability window", autoRestart:"Automatic engine restart", showAll:"Show all", resolverSet:"Resolver set", loadSet:"Load", saveSet:"Save set", deleteSet:"Delete set", legacyResolvers:"Legacy resolvers",
    test:"Smart test", best:"Connect best", multi:"Multi-server", stop:"Stop all",
    soarKeyHint:"Base64 Ed25519 public key (32 bytes)",
    resolvers:"Resolvers (shared)", saveResolvers:"Save resolvers", resolverNote:"Shared by all profiles; Soar requires at least one concrete resolver.",
    workspace:"WORKSPACE", dashboard:"Dashboard", localService:"DNSForge local service", serviceStatus:"Service status", pageTitle:"Network dashboard", pageSubtitle:"Manage tunnels, configs and connection health", statusHint:"Overview of current activity and connectivity", live:"LIVE", currentMode:"Operating mode", proxyEndpoint:"Proxy endpoint", activeTunnels:"Active tunnels", activeHint:"Engines currently connected", noActive:"No active tunnels", lastTestTime:"Last check time", connectionsHint:"DNS tunnel configs, their status and resolver", resolverDescription:"Shared resolver list for all profiles", engineManageHint:"Manage engines and executable binaries", logsHint:"Execution log for the selected engine", footerText:"Smart DNS tunnel management", networkHint:"Configure the local SOCKS5 endpoint for LAN devices.",
    importSub:"Paste SOAR, MasterDNS, StormDNS or CottenDNS links, one per line.", importLabel:"Configs", importLegacy:"Legacy link options", importLegacyEngine:"Engine for plain domain and key lines", importCancel:"Cancel", importDo:"Import", importEmpty:"Paste config links first", importTitle:"Import configs", importConfigs:"Import", newConfig:"New config", total:"Total", testAll:"Test all", testOne:"Test", filterAll:"All", reachable:"Reachable", failed:"Failed", notChecked:"Not checked", colProfile:"Config", active:"Active", staleResult:"stale result",
    smTitleNew:"New config", smTitleEdit:"Edit config", smSub:"DNS tunnel config", smName:"Name", smEngine:"Import type (engine)", smDomains:"DNS tunnel domains", smDomainsHint:"One domain per line; every domain must point to the same DNS tunnel server.", smKey:"Encryption key", smEncryption:"Encryption", smResolver:"Resolver profile", smAdvanced:"Advanced options (JSON)", smCancel:"Cancel", smSave:"Save", showPw:"Show", hidePw:"Hide", errName:"Config name is required", errDomains:"At least one valid domain is required", errKey:"Encryption key is required", errOverrides:"Overrides must be a JSON object",
    ctxPaste:"Paste", ctxCopy:"Copy", ctxCut:"Cut", ctxSelectAll:"Select all", pasteFailed:"Could not read the clipboard",
    status:"Status", mode:"Mode", balancer:"Balancer (single port)", instances:"Running instances",
    lasttest:"Last test", servers:"Connections", noresults:"No configs yet. Start with “New config” or “Import”.",
    colDomains:"Domains", colState:"Status", colRes:"Resolver",
    name:"Name", engine:"Engine", method:"Method", domains:"Domains", key:"Key",
    engines:"Engines & binaries", logs:"Server log", show:"Show",
    modes:{idle:"Idle",testing:"Testing",connecting:"Connecting",best:"Best server",multi:"Multi-server"},
    srcCustom:"custom path", srcEmbedded:"built into DNSForge", srcDev:"clients/ (dev)", srcMissing:"not found",
    staleCustom:"⚠️ the saved custom path does not exist; the built-in copy is used",
    missingResolverSet:"Resolver set missing", saveFailed:"Operation failed", done:"Done", filterServers:"Search configs...", filterLogs:"Search logs...", autoRefreshLogs:"Auto refresh", sortName:"Name", sortLatency:"Lowest latency", sortSpeed:"Highest speed", noFilterResults:"No matching configs", deleteButton:"Delete", deleteConfirmTitle:"Delete config", cancelDelete:"Cancel", confirmDelete:"Delete permanently", noKey:"no key", notUsedSoar:"Not used by Soar",
    resetEngine:"use built-in copy", browseButton:"Browse", saveButton:"Save", preview:"(browser preview mode — mock data)", noLog:"(no log)", saved:"Saved",
    multiNote:"New TCP connections are distributed across tunnels; one transfer is not bandwidth-aggregated.",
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
  getAllLogs: () => App.GetAllLogs(),
} : null;

function mockState(){
  const mk = (name, engine, dom) => ({
    name, engine, engine_label: engine, domains: dom,
    key_masked: "abcd…wxyz", has_key: true, port: 18100, listen_ip: "127.0.0.1",
    encryption_method: 1, resolvers_count: 12, binary: "mock", insecure_open_proxy: false,
    resolver_set: name === "demo-lossy" ? "office" : "",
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
const DOMAIN_RE = /^(?=.{1,253}$)(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/;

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
// Writes innerHTML only when the markup changes, so hover and focus survive refreshes.
function setHtml(el, html){ if(el && el._html !== html){ el.innerHTML = html; el._html = html; } }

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
  // The icon rail hides labels; each link keeps its label as a tooltip.
  document.querySelectorAll(".nav-link, .brand").forEach(a=>{ const l=a.querySelector("[data-i]")||a.querySelector("b"); if(l) a.title = l.textContent; });
  document.querySelectorAll("[data-placeholder-i]").forEach(el=>{ el.placeholder=t(el.dataset.placeholderI); });
  $("sv-key-eye").textContent = $("sv-key").type === "password" ? t("showPw") : t("hidePw");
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
    if(logViewAll)logRaw=await apiCall("getAllLogs");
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
  ["btn-test","btn-best","btn-multi","btn-test-all"].forEach(id=>$(id).disabled = busy);
  $("btn-stop").disabled = !busy && S.mode==="idle" && !(S.instances||[]).length;
  const pw = $("progress-wrap");
  if (S.mode==="testing"){
    pw.style.display="block";
    $("test-progress").textContent = S.test_progress || "…";
    $("progress-bar").style.width = Math.max(0,Math.min(100,Number(S.test_progress_percent)||0)) + "%";
  } else pw.style.display = "none";
  renderActive();
  renderServers();
  // selects
  const enames = Object.keys(S.engines||{});
  const sel = $("sv-engine");
  if (sel.options.length !== enames.length || [...sel.options].some((o,i)=>o.value!==enames[i])){
    const keep = sel.value;
    sel.innerHTML = enames.map(n=>`<option value="${esc(n)}">${esc(S.engines[n].label||n)}</option>`).join("");
    if (enames.includes(keep)) sel.value = keep;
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
}

function renderActive(){
  const runs = (S.instances||[]).filter(i=>i.mode==="run");
  $("active-count").textContent = String(runs.length);
  const html = runs.length
    ? runs.map(i=>`<div class="active-item"><span class="profile"><b>${esc(i.name)}</b><span class="badge ${i.status==="online"?"b-ok":i.status==="unhealthy"?"b-warn":"b-bad"}">${esc(i.status)}</span></span><span class="ltr">127.0.0.1:${esc(i.port)}${i.median_ms?` · ${Math.round(i.median_ms)}ms`:""}</span></div>`).join("")
    : `<div class="empty-line">${esc(t("noActive"))}</div>`;
  setHtml($("active-list"), html);
}

// ---------------- connections table ----------------
function serverView(sv){
  const res = (S.results||{})[sv.name] || {};
  const inst = (S.instances||[]).find(i=>i.name===sv.name && i.mode==="run");
  const testedAt = Number(res.tested_at || S.last_test_ts || 0);
  const stale = testedAt > 0 && (Date.now()/1000 - testedAt) > 900;
  let status = "unknown";
  if (res.alive === true) status = "alive";
  else if (res.alive === false || res.reason) status = "failed";
  return {
    res, inst, stale, status,
    running: !!inst && inst.status === "online",
    testing: (S.testing_servers||[]).includes(sv.name),
    latency: res.median_ms ?? inst?.median_ms ?? null,
    speed: res.speed_bps ?? inst?.speed_bps ?? 0,
    loss: res.loss_pct ?? inst?.loss_pct ?? null,
  };
}

// Everything that changes the row set or the resolver dropdowns. Live metrics are not in here.
function structKey(){
  return JSON.stringify({
    lang,
    sets: resolverSets.map(x=>x.name),
    servers: (S.servers||[]).map(sv=>[sv.name, sv.engine, sv.engine_label, sv.domains, sv.has_key, sv.resolver_set||"", !!sv.resolver_set_missing]),
  });
}

function buildRow(sv){
  const tr = document.createElement("tr");
  tr.dataset.name = sv.name;
  tr.innerHTML = `
    <td class="col-check"><input type="checkbox" data-select="${esc(sv.name)}" aria-label="${esc(sv.name)}"></td>
    <td class="c-profile"></td>
    <td class="c-domain"></td>
    <td class="c-res"><select class="server-resolver" data-resolver="${esc(sv.name)}" aria-label="${esc(t("resolverSet"))}" title="${esc(t("resolverSet"))}">
      <option value="">Default</option>${resolverOptionsHtml(sv)}
    </select><div class="mut small res-meta c-resmeta"></div></td>
    <td class="c-state"></td>
    <td class="col-actions"><div class="row-actions"><button class="small" data-test="${esc(sv.name)}">${esc(t("testOne"))}</button><button class="small red" data-del="${esc(sv.name)}">${esc(t("deleteButton"))}</button></div></td>`;
  return tr;
}

// Options for a row's resolver dropdown. A profile pointing at a set that no longer exists
// gets its own, clearly marked option, so the dropdown never shows a value that is not real.
function resolverOptionsHtml(sv){
  const current = sv.resolver_set || "";
  const known = resolverSets.some(x=>x.name===current);
  const missing = current && !known
    ? `<option value="${esc(current)}" selected>${esc(t("missingResolverSet"))}: ${esc(current)}</option>` : "";
  return missing + resolverSets.map(x=>`<option value="${esc(x.name)}"${current===x.name?" selected":""}>${esc(x.name)}</option>`).join("");
}

function updateRow(tr, sv){
  const v = serverView(sv);
  // 5.1: keep the dropdown equal to the stored value, except while the user is using it.
  const sel = tr.querySelector("select[data-resolver]");
  const want = sv.resolver_set || "";
  if (sel && document.activeElement !== sel && sel.value !== want && [...sel.options].some(o=>o.value===want)) sel.value = want;
  const domains = (sv.domains||[]).join(", ");
  const profile = `<span class="profile"><b title="${esc(sv.name)}">${esc(sv.name)}</b><span class="badge b-mut plain">${esc(sv.engine_label||sv.engine)}</span>${v.running?`<span class="badge b-ok">${esc(t("active"))}</span>`:""}${v.testing?`<span class="badge b-info">${esc(t("testingNow"))}</span>`:""}${sv.has_key?"":`<span class="badge b-bad">${esc(t("noKey"))}</span>`}</span>`;
  setHtml(tr.querySelector(".c-profile"), profile);
  setHtml(tr.querySelector(".c-domain"), `<span class="domain" title="${esc(domains)}">${esc(domains||"—")}</span>`);
  const resMeta = `${sv.resolver_set_missing?`<span class="badge b-warn">${esc(t("missingResolverSet"))}</span>`:""}${v.res.resolvers_alive!=null?` ${v.res.resolvers_alive}/${v.res.resolvers_total}`:(sv.resolvers_count?` ${sv.resolvers_count}`:"")}`;
  setHtml(tr.querySelector(".c-resmeta"), resMeta);
  let badge;
  if (v.stale) badge = `<span class="badge b-warn" title="${esc(t("staleResult"))}">${esc(t("staleResult"))}</span>`;
  else if (v.status==="alive") badge = `<span class="badge b-ok">${esc(t("reachable"))}</span>`;
  else if (v.status==="failed") badge = `<span class="badge b-bad" title="${esc(v.res.reason||"")}">${esc(t("failed"))}</span>`;
  else badge = `<span class="badge b-mut">${esc(t("notChecked"))}</span>`;
  const detail = [v.speed?fmtSp(v.speed):"", v.loss!=null?`loss ${v.loss}%`:""].filter(Boolean).join(" · ");
  const lat = v.latency ? `<span class="latency" title="${esc(detail)}">${fmtMs(v.latency)}</span>` : "";
  setHtml(tr.querySelector(".c-state"), `<span class="state" title="${esc(detail)}">${badge}${lat}</span>`);
  tr.dataset.status = v.status;
  tr.dataset.latency = String(Number(v.latency ?? Number.POSITIVE_INFINITY));
  tr.dataset.speed = String(Number(v.speed ?? 0));
  tr.dataset.search = `${sv.name} ${sv.engine} ${sv.engine_label||""} ${domains}`.toLowerCase();
  tr.classList.toggle("is-testing", v.testing);
}

function renderServers(){
  const tb = $("tbody");
  const key = structKey();
  const focusedSelect = document.activeElement?.tagName === "SELECT" && tb.contains(document.activeElement);
  if (key !== structSig) {
    if (focusedSelect) rebuildPending = true;      // never replace an open dropdown
    else rebuildRows(key);
  }
  for (const sv of S.servers||[]) {
    const tr = rowMap.get(sv.name);
    if (tr) updateRow(tr, sv);
  }
  applyServerFilters();
}

function rebuildRows(key){
  const tb = $("tbody");
  tb.innerHTML = "";
  rowMap = new Map();
  for (const sv of S.servers||[]) {
    const tr = buildRow(sv);
    rowMap.set(sv.name, tr);
    tb.appendChild(tr);
    updateRow(tr, sv);
  }
  structSig = key;
  rebuildPending = false;
}

function applyServerFilters(){
  const q = ($("server-filter")?.value||"").trim().toLowerCase();
  const sort = $("server-sort")?.value || "name";
  const tbody = $("tbody");
  const rows = [...tbody.children];
  const count = s => rows.filter(r=>r.dataset.status===s).length;
  $("cnt-all").textContent = String(rows.length);
  $("cnt-alive").textContent = String(count("alive"));
  $("cnt-failed").textContent = String(count("failed"));
  $("cnt-unknown").textContent = String(count("unknown"));
  document.querySelectorAll("#conn-tabs .tab").forEach(b=>b.classList.toggle("active", b.dataset.filter===connFilter));
  const visible = rows.filter(r=>(connFilter==="all"||r.dataset.status===connFilter) && (!q || r.dataset.search.includes(q)));
  visible.sort((a,b)=>{
    if(sort==="latency") return Number(a.dataset.latency)-Number(b.dataset.latency);
    if(sort==="speed") return Number(b.dataset.speed)-Number(a.dataset.speed);
    return a.dataset.name.localeCompare(b.dataset.name);
  });
  rows.forEach(r=>{ r.style.display = visible.includes(r) ? "" : "none"; });
  // Reorder only when the order really changed: moving a row drops focus from its dropdown.
  const desired = [...visible, ...rows.filter(r=>!visible.includes(r))];
  if (desired.some((r,i)=>tbody.children[i]!==r)) desired.forEach(r=>tbody.appendChild(r));
  $("no-results").style.display = visible.length ? "none" : "block";
  if (!visible.length) $("no-results").textContent = (q || connFilter!=="all") ? t("noFilterResults") : t("noresults");
  $("server-count").textContent = String(rows.length);
  syncSelectionUI();
}

function syncSelectionUI(){
  const names = new Set((S?.servers||[]).map(sv=>sv.name));
  for (const n of [...selected]) if (!names.has(n)) selected.delete(n);
  const tbody = $("tbody");
  for (const tr of tbody.children) {
    const on = selected.has(tr.dataset.name);
    const cb = tr.querySelector("input[data-select]");
    if (cb && cb.checked !== on) cb.checked = on;
    tr.classList.toggle("is-selected", on);
  }
  const vis = [...tbody.children].filter(tr=>tr.style.display!=="none");
  const onVis = vis.filter(tr=>selected.has(tr.dataset.name)).length;
  const all = $("select-all");
  all.checked = vis.length>0 && onVis===vis.length;
  all.indeterminate = onVis>0 && onVis<vis.length;
  $("bulk-count").textContent = String(selected.size);
  $("bulk-bar").style.display = selected.size ? "flex" : "none";
}
$("server-filter").addEventListener("input", applyServerFilters);
$("server-sort").addEventListener("change", applyServerFilters);
document.querySelectorAll("#conn-tabs .tab").forEach(b=>b.addEventListener("click", ()=>{ connFilter=b.dataset.filter; applyServerFilters(); }));
$("tbody").addEventListener("focusout", ()=>{ if (rebuildPending) setTimeout(()=>{ if(S) renderServers(); }, 0); });

// ---------------- engines form ----------------
function syncEngineForm(){
  const isSoar = $("sv-engine").value === "soar";
  $("sv-method").disabled = isSoar;
  $("sv-method").title = isSoar ? t("notUsedSoar") : "";
  $("sv-key").placeholder = isSoar ? t("soarKeyHint") : (editing ? (lang==="fa"?"برای حفظ کلید فعلی خالی بگذار":"Leave blank to keep saved key") : "");
}

let engSig = "";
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
      $("global-resolvers").value = await apiCall("getResolvers");
      $("global-resolvers").dataset.loaded = "1";
    }
  } catch(e) {
    console.warn(e);
    toast(e?.message || String(e));
  } finally {
    refreshBusy = false;
  }
}

// ---------------- modals ----------------
const isOpen = id => $(id).style.display !== "none";
function openModal(id){ $(id).style.display = "grid"; }
function closeModal(id){ $(id).style.display = "none"; }

function clearFieldErrors(){
  document.querySelectorAll(".field-err").forEach(el=>{ el.textContent=""; el.classList.remove("show"); });
  document.querySelectorAll(".has-err").forEach(el=>el.classList.remove("has-err"));
}
function fieldError(id, message){
  const el = $("err-"+id);
  if (el){ el.textContent = message; el.classList.add("show"); el.closest("label")?.classList.add("has-err"); }
}

async function openServerModal(name){
  clearFieldErrors();
  $("sv-key").value = ""; $("sv-key").type = "password";
  if (name) {
    const d = await apiCall("serverDetail", name);
    if (d.error) { toast(d.error); return; }
    editing = name;
    $("sm-title").dataset.i = "smTitleEdit";
    $("sv-name").value = name; $("sv-name").disabled = true;
    $("sv-engine").value = d.engine; $("sv-engine").disabled = true;
    $("sv-method").value = String(d.method ?? "1");
    $("sv-domains").value = (d.domains||[]).join("\n");
    $("sv-overrides").value = JSON.stringify(d.overrides || {});
    const selectedSet = d.resolver_set || "";
    if (selectedSet && !Array.from($("sv-resolver-set").options).some(o=>o.value===selectedSet)) {
      const option = document.createElement("option"); option.value = selectedSet;
      option.textContent = t("missingResolverSet")+": "+selectedSet; $("sv-resolver-set").append(option);
    }
    $("sv-resolver-set").value = selectedSet;
    $("sv-editing").textContent = name;
  } else {
    editing = null;
    $("sm-title").dataset.i = "smTitleNew";
    $("sv-name").value = ""; $("sv-name").disabled = false;
    $("sv-engine").disabled = false;
    $("sv-domains").value = ""; $("sv-method").value = "1";
    $("sv-overrides").value = "{}"; $("sv-resolver-set").value = "";
    $("sv-editing").textContent = "";
  }
  $("sm-title").textContent = t(editing ? "smTitleEdit" : "smTitleNew");
  syncEngineForm();
  openModal("server-modal");
  (editing ? $("sv-domains") : $("sv-name")).focus();
}
function closeServerModal(){
  editing = null;
  clearFieldErrors();
  $("sv-name").disabled = false; $("sv-engine").disabled = false;
  closeModal("server-modal");
}

$("btn-sv-save").onclick = async ()=>{
  clearFieldErrors();
  const name = editing || $("sv-name").value.trim();
  const domains = $("sv-domains").value.split(/[\s,]+/).map(x=>x.trim()).filter(Boolean);
  const key = $("sv-key").value.trim();
  let overrides = null, firstBad = null;
  const bad = (id, msg) => { fieldError(id, msg); firstBad = firstBad || id; };
  if (!name) bad("name", t("errName"));
  if (!domains.length || domains.some(d=>!DOMAIN_RE.test(d))) bad("domains", t("errDomains"));
  if (!editing && !key) bad("key", t("errKey"));
  try {
    overrides = JSON.parse($("sv-overrides").value || "{}");
    if (!overrides || Array.isArray(overrides) || typeof overrides !== "object") throw new Error("not an object");
  } catch(e) { bad("overrides", t("errOverrides")); }
  if (firstBad) { $("sv-"+firstBad).focus(); return; }
  const body = { name, engine: $("sv-engine").value, method: parseInt($("sv-method").value, 10),
    domains: domains.join(","), key, resolver_set: $("sv-resolver-set").value, overrides: JSON.stringify(overrides) };
  const r = editing ? await apiCall("updateServer", body) : await apiCall("createServer", body);
  toast(r.msg || r.error || "");
  if (r.ok) { closeServerModal(); refresh(); }
};
$("btn-sv-cancel").onclick = closeServerModal;
$("sm-close").onclick = closeServerModal;
$("sv-key-eye").onclick = ()=>{
  const input = $("sv-key");
  input.type = input.type === "password" ? "text" : "password";
  $("sv-key-eye").textContent = input.type === "password" ? t("showPw") : t("hidePw");
};
$("sv-engine").addEventListener("change", syncEngineForm);
["sv-name","sv-domains","sv-key","sv-overrides"].forEach(id=>$(id).addEventListener("input", ()=>{
  const el = $(id).closest("label"); if (el) { el.classList.remove("has-err"); const e = el.querySelector(".field-err"); if (e) { e.classList.remove("show"); e.textContent=""; } }
}));

function openImportModal(){ openModal("import-modal"); $("import-links").focus(); }
function closeImportModal(){ closeModal("import-modal"); }
$("btn-import-open").onclick = openImportModal;
$("btn-import-cancel").onclick = closeImportModal;
$("im-close").onclick = closeImportModal;
$("btn-new-open").onclick = ()=>openServerModal(null);
$("btn-test-all").onclick = async ()=>{ const r = await apiCall("startTest"); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); refresh(); };

$("btn-import").onclick = async ()=>{
  const raw = $("import-links").value.trim();
  if (!raw) { toast(t("importEmpty")); return; }
  const r = await apiCall("importProfiles", raw, $("import-engine").value);
  toast(r.msg || r.error || (r.ok ? t("done") : t("saveFailed")));
  if (r.ok) { $("import-links").value = ""; closeImportModal(); $("global-resolvers").dataset.loaded = ""; refresh(); }
};

$("btn-delete-cancel").onclick = ()=>{ pendingDelete = null; closeModal("delete-modal"); };
$("btn-delete-confirm").onclick = async ()=>{
  if (!pendingDelete) return;
  const names = Array.isArray(pendingDelete) ? pendingDelete : [pendingDelete];
  pendingDelete = null;
  closeModal("delete-modal");
  const failed = []; let last = null;
  for (const n of names) {
    const r = await apiCall("deleteServer", n);
    last = r;
    if (r?.ok) selected.delete(n); else failed.push(`${n}: ${r?.msg||r?.error||""}`.trim());
  }
  if (names.length === 1) toast(last?.msg || last?.error || (last?.ok ? t("done") : t("saveFailed")));
  else toast(`${t("bulkDone")}: ${names.length-failed.length}/${names.length}${failed.length ? ` — ${t("bulkFailed")}: ${failed.join(" | ")}` : ""}`);
  refresh();
};

$("btn-resolvers-save").onclick = async ()=>{ const r=await apiCall("saveResolvers",$("global-resolvers").value); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-log").onclick = async ()=>{
  logViewAll=false; logViewName=$("log-server").value; await refreshLogs(); if(!logRaw)$("log-out").textContent=t("noLog");
};
$("btn-log-all").onclick = async ()=>{
  logViewAll=true; logViewName=""; await refreshLogs(); if(!logRaw)$("log-out").textContent=t("noLog");
};
$("log-filter").addEventListener("input", applyLogFilter);
$("log-auto-refresh").addEventListener("change", ()=>{ if($("log-auto-refresh").checked) refreshLogs(); });

// ---------------- bulk actions ----------------
$("btn-bulk-clear").onclick = ()=>{ selected.clear(); syncSelectionUI(); };
$("btn-bulk-delete").onclick = ()=>{
  if (!selected.size) { toast(t("pickServers")); return; }
  pendingDelete = [...selected];
  $("delete-modal-name").textContent = pendingDelete.join(", ");
  openModal("delete-modal");
  $("btn-delete-confirm").focus();
};
$("btn-bulk-resolver").onclick = async ()=>{
  const sel = $("bulk-resolver");
  if (!selected.size) { toast(t("pickServers")); return; }
  if (sel.selectedIndex === 0) { toast(t("chooseResolver")); return; }
  const names = [...selected];
  const failed = [];
  for (const n of names) {
    const r = await apiCall("setServerResolver", n, sel.value);
    if (!r?.ok) failed.push(n);
  }
  toast(`${t("bulkDone")}: ${names.length-failed.length}/${names.length}${failed.length ? ` — ${t("bulkFailed")}: ${failed.join(", ")}` : ""}`);
  refresh();
};
$("select-all").addEventListener("change", e=>{
  const on = e.target.checked;
  [...$("tbody").children].filter(tr=>tr.style.display!=="none").forEach(tr=>{ if (on) selected.add(tr.dataset.name); else selected.delete(tr.dataset.name); });
  syncSelectionUI();
});

// ---------------- resolver sets ----------------
$("btn-resolver-set-save").onclick = async ()=>{
  const r = await apiCall("saveResolverSet", $("resolver-set-name").value, $("resolver-set-text").value);
  toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed")));
  if (r.ok) { resolverSets = await apiCall("getResolverSets"); $("sv-resolver-set").dataset.loaded=""; renderResolverSetOptions(); render(); }
};
$("btn-resolver-set-load").onclick = ()=>{ const x = resolverSets.find(x=>x.name===$("resolver-set-list").value); if (x) { $("resolver-set-name").value = x.name; $("resolver-set-text").value = x.text || ""; } };
$("btn-resolver-set-delete").onclick = async ()=>{
  const n = $("resolver-set-list").value;
  if (!n) { toast(lang==="fa"?"یک مجموعه Resolver انتخاب کن":"Select a resolver set"); return; }
  const r = await apiCall("deleteResolverSet", n);
  toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed")));
  if (r.ok) { resolverSets = await apiCall("getResolverSets"); $("sv-resolver-set").dataset.loaded=""; renderResolverSetOptions(); render(); }
};
function renderResolverSetOptions(){
  const opts = resolverSets.map(x=>`<option value="${esc(x.name)}">${esc(x.name)}</option>`).join("");
  $("bulk-resolver").innerHTML = `<option value="" disabled selected>${esc(t("chooseResolver"))}</option><option value="">Default</option>${opts}`;
  $("resolver-set-list").innerHTML = `<option value="">New resolver set</option>${opts}`;
  $("sv-resolver-set").innerHTML = `<option value="">Default</option>${opts}`;
}
async function loadResolverSets(){ try { resolverSets = await apiCall("getResolverSets"); renderResolverSetOptions(); if (S) render(); } catch(e){ console.warn(e); } }

// ---------------- settings ----------------
$("btn-network-save").onclick = async ()=>{
  const numeric = [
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
  const clearAuth = $("clear-socks-auth").checked;
  const settings = {balancer_bind:$("set-bind").value, socks_user: clearAuth ? "" : $("set-user").value.trim(), socks_pass: clearAuth ? "" : $("set-pass").value, clear_socks_auth: clearAuth, auto_restart: $("set-auto-restart").checked};
  for (const [id,key,min,max] of numeric) {
    const n = Number($(id).value);
    if (!Number.isInteger(n) || n<min || n>max) { toast(key+" must be "+min+".."+max); $(id).focus(); return; }
    settings[key] = n;
  }
  const r = await apiCall("saveSettings", settings);
  if (!r?.ok) { toast(r?.error || "Could not save settings"); return; }
  toast(lang==="fa" ? "تنظیمات ذخیره شد" : "Settings saved");
  $("network-panel").dataset.loaded = "";
  refresh();
};

// ---------------- text input: paste, copy, cut ----------------
const NON_TEXT = ["checkbox","radio","button","submit","reset","range","color","file","hidden"];
function editableField(el){
  if (!el || el.disabled || el.readOnly) return false;
  if (el.tagName === "TEXTAREA") return true;
  return el.tagName === "INPUT" && !NON_TEXT.includes(el.type);
}
async function clipboardRead(){
  try { if (window.runtime?.ClipboardGetText) return await window.runtime.ClipboardGetText(); } catch(_){}
  if (navigator.clipboard?.readText) return await navigator.clipboard.readText();
  throw new Error("clipboard unavailable");
}
async function clipboardWrite(text){
  try { if (window.runtime?.ClipboardSetText) { await window.runtime.ClipboardSetText(text); return; } } catch(_){}
  try { await navigator.clipboard.writeText(text); return; } catch(_){}
  const ta = document.createElement("textarea"); ta.value = text; ta.style.position = "fixed"; ta.style.opacity = "0";
  document.body.appendChild(ta); ta.select(); document.execCommand("copy"); ta.remove();
}
function selectionOf(el){
  const s = el.selectionStart ?? 0, e = el.selectionEnd ?? 0;
  return { s, e, text: el.value.slice(s, e) };
}
// Replaces the selection (or inserts at the caret) and fires `input` so the form sees it.
function insertAtCursor(el, text){
  const { s, e } = selectionOf(el);
  const v = el.value;
  el.value = v.slice(0, s) + text + v.slice(e);
  const pos = s + text.length;
  try { el.setSelectionRange(pos, pos); } catch(_){}
  el.dispatchEvent(new Event("input", { bubbles: true }));
}
async function pasteInto(el){
  try { insertAtCursor(el, await clipboardRead() || ""); }
  catch(err){ toast(t("pasteFailed")); }
}
async function copyFrom(el, cut){
  const { text } = selectionOf(el);
  if (!text) return;
  await clipboardWrite(text);
  if (cut) insertAtCursor(el, "");
}

document.addEventListener("keydown", async event => {
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
  const el = event.target;
  if (!editableField(el)) return;
  const key = event.key.toLowerCase();
  if (key === "v") { event.preventDefault(); await pasteInto(el); }
  else if (key === "c" || key === "x") {
    const { text } = selectionOf(el);
    if (!text) return;
    event.preventDefault();
    await copyFrom(el, key === "x");
  }
}, true);

const ctxMenu = $("ctx-menu");
let ctxTarget = null;
function hideCtx(){ ctxMenu.style.display = "none"; ctxTarget = null; }
document.addEventListener("contextmenu", e => {
  if (!editableField(e.target)) return;
  e.preventDefault();
  ctxTarget = e.target;
  ctxMenu.innerHTML = [["paste", t("ctxPaste")], ["cut", t("ctxCut")], ["copy", t("ctxCopy")], ["all", t("ctxSelectAll")]]
    .map(([a,l])=>`<button type="button" data-ctx="${a}">${esc(l)}</button>`).join("");
  ctxMenu.style.display = "grid";
  const w = 170, h = 150;
  ctxMenu.style.left = Math.max(4, Math.min(e.clientX, innerWidth - w)) + "px";
  ctxMenu.style.top = Math.max(4, Math.min(e.clientY, innerHeight - h)) + "px";
});
ctxMenu.addEventListener("click", async e => {
  const action = e.target?.dataset?.ctx;
  const el = ctxTarget;
  hideCtx();
  if (!action || !el) return;
  el.focus();
  if (action === "paste") await pasteInto(el);
  else if (action === "copy") await copyFrom(el, false);
  else if (action === "cut") await copyFrom(el, true);
  else if (action === "all") el.select();
});
document.addEventListener("mousedown", e => { if (ctxMenu.style.display !== "none" && !ctxMenu.contains(e.target)) hideCtx(); });

// ---------------- events ----------------
$("btn-test").onclick = async ()=>{ const r = await apiCall("startTest"); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-best").onclick = async ()=>{ const r = await apiCall("connectBest"); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-multi").onclick = async ()=>{
  const n = parseInt($("multi-count").value, 10) || 2;
  const r = await apiCall("connectMulti", n); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed")));
};
$("btn-stop").onclick = async ()=>{ const r = await apiCall("stopAll"); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); };
$("btn-lang").onclick = ()=>{ lang = lang==="fa" ? "en" : "fa"; applyLang(); renderResolverSetOptions(); render(); };
$("btn-theme").onclick = ()=>{ theme = theme==="dark" ? "light" : "dark"; localStorage.setItem("dnsforge-theme", theme); applyTheme(); };

window.addEventListener("error", event => { toast(event.message || "Unexpected UI error"); });
window.addEventListener("keydown", async event => {
  if (event.key === "Escape") {
    if (ctxMenu.style.display !== "none") { hideCtx(); return; }
    if (isOpen("delete-modal")) { pendingDelete = null; closeModal("delete-modal"); return; }
    if (isOpen("server-modal")) { closeServerModal(); return; }
    if (isOpen("import-modal")) { closeImportModal(); return; }
    // Escape inside a form field only leaves the field; it must not stop tunnels.
    if (/^(INPUT|TEXTAREA|SELECT)$/.test(event.target?.tagName || "")) return;
    if (S?.busy) { await apiCall("stopAll"); refresh(); return; }
    if (editing) { closeServerModal(); return; }
  }
  if (event.ctrlKey && !event.shiftKey && event.key.toLowerCase() === "t" && !event.target?.matches?.("input,textarea")) {
    event.preventDefault();
    if (S?.busy) { toast(lang==="fa"?"یک عملیات در حال اجراست":"An operation is already running"); return; }
    await apiCall("startTest");
    refresh();
  }
  if (event.ctrlKey && event.shiftKey && event.key.toLowerCase() === "l") {
    event.preventDefault();
    setView("logs-panel");
  }
});

document.addEventListener("change", async e=>{
  const el = e.target;
  if (el?.matches?.("input[data-select]")) {
    if (el.checked) selected.add(el.dataset.select); else selected.delete(el.dataset.select);
    syncSelectionUI();
    return;
  }
  if (!el?.matches?.("select[data-resolver]")) return;
  const name = el.dataset.resolver, value = el.value;
  const r = await apiCall("setServerResolver", name, value);
  if (!r?.ok) {
    // Revert to the stored value; the failed choice must not stay on screen.
    const stored = (S?.servers || []).find(sv => sv.name === name);
    el.value = stored?.resolver_set || "";
    toast(r?.msg || r?.error || t("saveFailed"));
  } else toast(t("saved"));
  refresh();
});

document.addEventListener("click", async e=>{
  const d = e.target?.dataset || {};
  if (d.test) { const r = await apiCall("testServer", d.test); toast(r.msg||r.error||(r.ok?t("done"):t("saveFailed"))); return; }
  if (d.del) {
    pendingDelete = d.del;
    $("delete-modal-name").textContent = d.del;
    openModal("delete-modal");
    $("btn-delete-confirm").focus();
    return;
  }
  if (d.binbrowse) {
    const r = await apiCall("selectEngineBinary", d.binbrowse);
    if (!r?.ok) { if (!r?.cancelled) toast(r?.error || "Could not select executable"); return; }
    engSig = ""; toast(t("saved")); refresh(); return;
  }
  if (d.binsave) {
    const inp = [...document.querySelectorAll("input[data-bin]")].find(i => i.dataset.bin === d.binsave);
    const r = await apiCall("saveEngine", d.binsave, inp ? inp.value.trim() : "");
    if (!r?.ok) { toast(r?.error || "Could not save engine path"); return; }
    engSig = ""; toast(t("saved")); refresh(); return;
  }
  if (d.binreset) {
    const r = await apiCall("saveEngine", d.binreset, "");
    if (!r?.ok) { toast(r?.error || "Could not reset engine path"); return; }
    engSig = ""; toast(t("saved")); refresh(); return;
  }
});


// ---------------- navigation ----------------
const FIXED_VIEWS = new Set(["overview", "servers-panel"]);   // these fit the window; everything else scrolls
function setView(target){
  target = target || "overview";
  const content = document.querySelector(".content");
  [...content.children].forEach(el=>el.style.display="none");
  const show = id => { const el=$(id); if (el) el.style.display=""; };
  if (target === "overview") ["overview","status-panel","active-panel"].forEach(show);
  else show(target);
  if (!FIXED_VIEWS.has(target)) show("app-footer");
  document.querySelectorAll(".nav-link").forEach(a=>a.classList.toggle("active", a.getAttribute("href")==="#"+target));
  const active = document.querySelector(".nav-link.active [data-i]");
  if (active) document.querySelector(".crumb b").textContent = active.textContent;
  content.classList.toggle("scrollable", !FIXED_VIEWS.has(target));
}
document.querySelectorAll(".nav-link").forEach(a=>a.addEventListener("click", e=>{ e.preventDefault(); setView(a.getAttribute("href").slice(1)); }));

applyLang(); loadResolverSets(); setView("overview");
async function refreshLoop(){ await refresh(); setTimeout(refreshLoop, S?.busy ? 1000 : 5000); }
refreshLoop();
window.addEventListener("unhandledrejection", e=>{ console.warn(e.reason); toast(e.reason?.message || String(e.reason || "Unexpected error")); });
if (!bridge) {
  document.body.insertAdjacentHTML("afterbegin",
    `<div id="preview-banner" class="warn-note" style="max-width:1040px;margin:12px auto">${t("preview")}</div>`);
}
