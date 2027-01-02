// ── Small helpers ──────────────────────────────────────────────────────────

// The program has one display language: the server writes it in <html lang>.
let currentLang = I18N[document.documentElement.lang] ? document.documentElement.lang : 'en';

const $ = id => document.getElementById(id);
const t = key => I18N[currentLang][key] || key;

// tn picks "one|many" and fills in the number: French counts 0 as one.
function tn(key, n) {
  const forms = t(key).split('|');
  const one = new Intl.PluralRules(currentLang).select(n) === 'one';
  return (one ? forms[0] : forms[forms.length - 1]).replace('{n}', num(n));
}

const num = (v, digits = 0) => Number(v || 0).toLocaleString(currentLang, {minimumFractionDigits: digits, maximumFractionDigits: digits});
const pct = (part, whole) => whole > 0 ? num(part / whole * 100) + ' %' : '0 %';

function fmtBytes(b, onAxis) {
  const u = t('units').split(' ');
  let i = 0, v = Math.max(0, b || 0);
  while (v >= 1000 && i < u.length - 1) { v /= 1024; i++; }
  const text = onAxis ? Number(v.toFixed(1)).toLocaleString(currentLang) : num(v, i >= 2 && v < 100 ? 1 : 0);
  return text + '\u00a0' + u[i];
}

function fmtDuration(secs) {
  const s = Math.max(0, Math.round(secs)), h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60);
  if (h > 0) return h + '\u00a0h\u00a0' + String(m).padStart(2, '0');
  if (m > 0) return m + '\u00a0min' + (m < 10 && s % 60 ? '\u00a0' + s % 60 + '\u00a0s' : '');
  return s + '\u00a0s';
}

function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
}

const icon = name => '<svg class="ico" aria-hidden="true"><use href="#i-' + name + '"/></svg>';
const tag = (cls, text) => '<span class="tag ' + cls + '">' + esc(text) + '</span>';
const leaf = p => String(p || '').split(/[\\/]/).filter(Boolean).pop() || String(p || '');

function parentOf(p) {
  const cut = Math.max(p.lastIndexOf('\\'), p.lastIndexOf('/'));
  return cut > 0 ? p.slice(0, cut) : '';
}

// put changes the content only when it differs, so that an update from the
// server does not disturb a button that is being pressed.
const lastPut = new WeakMap();
function put(el, html) {
  if (lastPut.get(el) === html) return false;
  lastPut.set(el, html);
  el.innerHTML = html;
  return true;
}

function setText(el, text) { if (el.textContent !== text) el.textContent = text; }

// Times are stored in UTC and shown in the time zone of the browser.
function fmtDate(stored, opts) {
  const d = new Date(stored || '');
  return isNaN(d) ? String(stored || '') : d.toLocaleString(currentLang, opts);
}
const dayTime = {day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit'};
const clock = {hour: 'numeric', minute: '2-digit'};

function fmtCodec(raw) {
  const s = String(raw || '').trim();
  if (!s || s === '[0][0][0][0]' || ['0x0000', 'unknown'].includes(s.toLowerCase())) return '?';
  const known = {'[27][0][0][0]': 'H.264', '[36][0][0][0]': 'H.265', '[2][0][0][0]': 'MPEG-2', '[1][0][0][0]': 'MPEG-2',
    h264: 'H.264', hevc: 'H.265', h265: 'H.265', av1: 'AV1', mpeg2video: 'MPEG-2', mpeg4: 'MPEG-4', vp9: 'VP9'};
  return known[s.toLowerCase()] || s.toUpperCase();
}
// "auto" is AV1 when the graphics card makes it, as resolveEncoder in the program.
function encoderFamily(enc) {
  const gpu = (latestSnap && latestSnap.capabilities || {}).bestAv1;
  if (!enc || enc === 'auto') enc = gpu === 'libsvtav1' ? '' : gpu;
  return /av1/i.test(enc || '') ? 'av1' : 'hevc';
}
const familyName = fam => fam === 'av1' ? 'AV1' : 'H.265';

// noteLabel names a result code of the database, such as low_quality. Anything
// else is a message of FFmpeg.
function noteLabel(text) {
  const code = String(text).split(':')[0];
  return I18N[currentLang]['note_' + code] || t('note_failed');
}

// ── Messages ───────────────────────────────────────────────────────────────

let toastTimer = 0;
let undoAction = null; // {run, undo}

function showToast(msg, undoable) {
  settleUndo();
  setText($('toastText'), msg);
  $('toastUndo').hidden = !undoable;
  undoAction = undoable || null;
  $('toast').classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(hideToast, undoable ? 5000 : 3600);
}

function hideToast() {
  settleUndo();
  $('toast').classList.remove('show');
}

// settleUndo carries out what can no longer be undone.
function settleUndo() {
  const action = undoAction;
  undoAction = null;
  if (action) action.run();
}
window.addEventListener('pagehide', settleUndo);

// ── Language and theme ─────────────────────────────────────────────────────

function applyI18n() {
  document.documentElement.lang = currentLang;
  document.querySelectorAll('[data-i18n]').forEach(el => { el.textContent = t(el.dataset.i18n); });
  ['placeholder', 'aria-label'].forEach(attr => {
    document.querySelectorAll('[data-i18n-' + attr + ']').forEach(el => el.setAttribute(attr, t(el.getAttribute('data-i18n-' + attr))));
  });
  document.querySelectorAll('[data-step]').forEach(b => b.setAttribute('aria-label', t(b.dataset.step === '-1' ? 'step_less' : 'step_more')));
  check('[data-lang]', b => b.dataset.lang === currentLang);
  renderClearPIN();
  renderTitle();
}

// check marks one button of a group of choices.
function check(selector, chosen) {
  document.querySelectorAll(selector).forEach(b => {
    const on = chosen(b);
    b.setAttribute('aria-checked', on);
    b.tabIndex = on ? 0 : -1;
  });
}

async function setLang(lang) {
  if (lang === currentLang) return;
  const d = await send('./api/language', {language: lang});
  if (!d) return;
  if (latestSnap) latestSnap.language = lang;
  showLang(lang);
}

function showLang(lang) {
  if (!I18N[lang] || lang === currentLang) return;
  currentLang = lang;
  applyI18n();
  lastQueueSig = '';
  showMenu();
  if (latestSnap) renderSnapshot(latestSnap);
  if (drives) renderDrives();
  if (dirListing) renderDir();
  renderSelectedPaths();
  renderLaunchChoices();
  if (activeTab === 'runs') showRuns();
  if (cachedDashboard) renderDashboard();
  if (originals) { renderOriginals(); renderOriginalsOffer(); }
  if (duplicates) renderDuplicates();
  if (lastAdvisorReport) renderAdvisorReport();
}

function setTheme(choice) {
  try { localStorage.setItem('theme', choice); } catch (e) { /* private mode: only for this visit */ }
  document.documentElement.dataset.theme = choice;
  showTheme();
}

function showTheme() {
  const choice = document.documentElement.dataset.theme;
  check('[data-theme-choice]', b => b.dataset.themeChoice === choice);
  document.querySelector('meta[name="theme-color"]').content = getComputedStyle(document.body).backgroundColor;
}
matchMedia('(prefers-color-scheme: dark)').addEventListener('change', showTheme);

// On a tablet or PC the menu can shrink to its icons, which then get their name as a tooltip.
function showMenu() {
  const mini = document.documentElement.dataset.menu === 'mini';
  const fold = $('navFold');
  setText(fold.querySelector('span'), t(mini ? 'menu_unfold' : 'menu_fold'));
  fold.setAttribute('aria-expanded', String(!mini));
  document.querySelectorAll('.nav-item').forEach(el => { el.title = mini ? el.querySelector('span').textContent : ''; });
}

function foldMenu() {
  const next = document.documentElement.dataset.menu === 'mini' ? 'full' : 'mini';
  try { localStorage.setItem('menu', next); } catch (e) { /* private mode: only for this visit */ }
  document.documentElement.dataset.menu = next;
  showMenu();
}

// ── Pages: #live, #launch, #runs, #runs/42, #dashboard, #originals, #config ─

const pages = {live: 'tab_live', launch: 'tab_launch', runs: 'tab_runs', dashboard: 'tab_dashboard', originals: 'tab_originals', duplicates: 'tab_duplicates', config: 'tab_config'};
let activeTab = '';
let openRun = 0;

function renderTitle() {
  setText($('pageTitle'), activeTab === 'runs' && openRun && !wideScreen.matches ? t('run_word') + ' ' + openRun : t(pages[activeTab] || 'tab_live'));
}

const wideScreen = matchMedia('(min-width: 900px)');
wideScreen.addEventListener('change', () => { renderTitle(); if (activeTab === 'runs') showRuns(); });

function showPage() {
  const [name, arg] = location.hash.slice(1).split('/');
  const tab = pages[name] ? name : 'live';
  const change = () => {
    const moved = tab !== activeTab;
    activeTab = tab;
    openRun = tab === 'runs' ? parseInt(arg, 10) || 0 : 0;
    document.body.dataset.tab = tab;
    document.body.classList.toggle('run-open', openRun > 0);
    document.querySelectorAll('[data-nav]').forEach(a => {
      if (a.dataset.nav === (tab === 'duplicates' ? 'originals' : tab)) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
    });
    renderTitle();
    return moved;
  };
  const before = activeTab;
  const scrollBack = tab === 'runs' && !arg ? runsScroll : 0;
  if (before === 'runs' && !openRun) runsScroll = scrollY;
  const keepScroll = before === 'runs' && tab === 'runs' && wideScreen.matches;
  const go = () => {
    change();
    if (!keepScroll) scrollTo(0, scrollBack);
    loadPage(tab);
  };
  if (before && document.startViewTransition && !matchMedia('(prefers-reduced-motion: reduce)').matches) document.startViewTransition(go); else go();
}
let runsScroll = 0;

function loadPage(tab) {
  if (tab === 'launch') initLaunch();
  if (tab === 'runs') showRuns();
  if (tab === 'dashboard') loadDashboard();
  if (tab === 'originals') { loadOriginals(); loadDuplicates(); }
  if (tab === 'duplicates') loadDuplicates();
  if (tab === 'config' && !configDirty) loadConfig();
  if (tab === 'live' && latestSnap) { renderSnapshot(latestSnap); refreshOriginalsOffer(); }
}
window.addEventListener('hashchange', showPage);

// ── Server ─────────────────────────────────────────────────────────────────

async function apiFetch(url, opts) {
  let res;
  try { res = await fetch(url, opts); } catch (e) { throw new Error(t('err_network')); }
  if (res.status === 401) {
    askPIN(null, sseConnected); // let in without PIN, but not for this action
    throw new Error(t('auth_required'));
  }
  return res;
}

const post = body => ({method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body), keepalive: true});

// send posts a request and returns the answer, or null after telling the error.
async function send(url, body) {
  try {
    const r = await apiFetch(url, post(body));
    const d = await r.json().catch(() => ({}));
    if (r.ok) return d;
    showToast(d.error || t('err_action'));
  } catch (e) {
    showToast(e.message);
  }
  return null;
}

async function get(url) {
  const r = await apiFetch(url);
  const d = await r.json();
  if (!r.ok) throw new Error(d.error || t('err_action'));
  return d;
}

// failed says in place that a page could not be loaded, with a way to retry.
function failed(box, message, act) {
  lastPut.delete(box);
  box.innerHTML = '<div class="empty"><p>' + esc(message) + '</p><button class="btn" data-act="' + act + '">' + esc(t('btn_retry')) + '</button></div>';
}

let hasPIN = false;
let afterLogin = null; // what to do once the PIN is right

// The Back button of the phone closes a sheet, like a page of its own.
function openSheet(sheet) {
  if (sheet.open) return;
  sheet.showModal();
  history.pushState({sheet: sheet.id}, '');
}
function closeSheets() { document.querySelectorAll('dialog[open]').forEach(d => { if (d.matches(':modal') && !isLocked(d)) d.close(); }); }
const isLocked = sheet => sheet.id === 'authModal' && $('authCancel').hidden;
window.addEventListener('popstate', () => { if (!(history.state && history.state.sheet)) closeSheets(); });
document.querySelectorAll('dialog').forEach(d => d.addEventListener('close', () => {
  if (history.state && history.state.sheet === d.id) history.back();
}));

function askPIN(next, canCancel) {
  afterLogin = next;
  $('authTokenInput').value = '';
  $('authError').textContent = '';
  $('authCancel').hidden = !canCancel;
  if (!$('authModal').open) $('authModal').showModal();
}

function closeLogin() {
  afterLogin = null;
  $('authModal').close();
}

async function submitLogin(ev) {
  ev.preventDefault();
  const r = await fetch('./api/auth/login', post({token: $('authTokenInput').value})).catch(() => null);
  if (!r || !r.ok) {
    $('authError').textContent = t(!r ? 'conn_reconn' : r.status === 429 ? 'login_locked' : 'login_wrong');
    $('authTokenInput').select();
    return;
  }
  const next = afterLogin;
  closeLogin();
  bootRealtime();
  loadPage(activeTab);
  if (next) next();
}

let evtSource = null;
let sseConnected = false;
let reconnectTimer = 0, watchdogTimer = 0, pollTimer = 0;
let latestSnap = null, pendingSnap = null, snapAt = 0, frameId = 0;

function connectionLost() {
  sseConnected = false;
  renderState();
  if (!pollTimer) {
    pollTimer = setInterval(async () => {
      if (sseConnected) return;
      try { takeSnapshot(await get('./api/status')); } catch (e) { /* still away: the page says so */ }
    }, 5000);
  }
}

function watchdog() {
  clearTimeout(watchdogTimer);
  watchdogTimer = setTimeout(() => { connectionLost(); bootRealtime(); }, 30000);
}

function bootRealtime() {
  if (evtSource) evtSource.close();
  evtSource = new EventSource('./api/events');
  evtSource.addEventListener('status', e => {
    sseConnected = true;
    clearInterval(pollTimer);
    pollTimer = 0;
    watchdog();
    takeSnapshot(JSON.parse(e.data));
  });
  evtSource.onerror = () => {
    connectionLost();
    if (evtSource.readyState === EventSource.CLOSED && !reconnectTimer) {
      reconnectTimer = setTimeout(() => { reconnectTimer = 0; bootRealtime(); }, 3000);
    }
  };
  watchdog();
}

function takeSnapshot(s) {
  pendingSnap = s;
  if (frameId) return;
  frameId = requestAnimationFrame(() => {
    frameId = 0;
    snapAt = Date.now();
    renderSnapshot(pendingSnap);
  });
}

// ── Live ───────────────────────────────────────────────────────────────────

const busyStates = ['setup', 'running', 'paused', 'stopping_after_current', 'stopping_now'];
const isBusy = () => !!latestSnap && busyStates.includes(latestSnap.state);
let lastQueueSig = '';
let fullQueue = null; // {files, sig, at}: every waiting file, when an update does not hold them all

const autoPaused = s => s.state === 'running' && (s.activity || {}).effective === 'auto_paused';

function renderState() {
  const el = $('hdrState');
  const lost = !sseConnected && !!latestSnap;
  if (lost !== document.body.classList.contains('offline')) {
    document.body.classList.toggle('offline', lost);
    if (latestSnap && activeTab === 'live') renderRun(latestSnap);
    if (latestSnap) renderDock(latestSnap);
  }
  if (!sseConnected) {
    el.className = 'state wait';
    setText($('hdrStateTxt'), t(latestSnap ? 'conn_reconn' : 'conn_connecting'));
    return;
  }
  const look = {running: 'run', setup: 'wait', paused: 'wait', stopping_after_current: 'wait', stopping_now: 'end'};
  const waits = autoPaused(latestSnap);
  el.className = 'state ' + (waits ? 'wait' : look[latestSnap.state] || '');
  setText($('hdrStateTxt'), t(waits ? 'state_paused' : 'state_' + latestSnap.state));
}

function runProgress(s) {
  return s.totalBytes > 0 ? Math.min(1, s.doneBytes / s.totalBytes) : s.totalFiles > 0 ? s.doneFiles / s.totalFiles : 0;
}

function renderSnapshot(s) {
  latestSnap = s;
  if (s.language && s.language !== currentLang) { showLang(s.language); return; }
  renderState();
  const busy = isBusy();
  document.title = busy && s.totalFiles > 0 ? Math.round(runProgress(s) * 100) + ' % Reforge' : 'Reforge';
  setText($('aboutVersion'), 'Reforge ' + String(s.version || '').replace(/^v/, ''));
  renderDock(s);
  renderLaunchChoices();
  refreshOriginalsOffer();
  if (activeTab !== 'live') return;
  renderRun(s);
  renderJobs(s.jobs || []);
  renderQueue(s);
  renderActivity(s.activity);
  renderResults(s);
  renderLog(s.logs || []);
  const conc = s.concurrency || [];
  $('liveConcurrencyCard').hidden = conc.length < 2;
  if (conc.length > 1) concurrencyChart($('chartLiveConcurrency'), conc);
}

function pauseButton(el, paused, big) {
  el.setAttribute('aria-label', t(paused ? 'btn_resume' : 'btn_pause'));
  put(el, icon(paused ? 'play' : 'pause') + (big ? '<span>' + esc(t(paused ? 'btn_resume' : 'btn_pause')) + '</span>' : ''));
}

const etaText = s => s.etaSecs > 0 ? fmtDuration(s.etaSecs) : '';

function renderRun(s) {
  const busy = isBusy();
  const meta = s.runMeta || {};
  $('run').classList.toggle('idle', !(s.totalFiles > 0));
  $('jobsBlock').hidden = !busy;

  const waits = autoPaused(s);
  const eta = etaText(s);
  document.body.classList.toggle('cold', s.state === 'paused' || waits);
  $('run').classList.toggle('done', s.state === 'completed');
  const saved = (s.stats || {}).savedBytes || 0;
  const files = t('run_files').replace('{done}', num(s.doneFiles)).replace('{total}', num(s.totalFiles));
  const work = eta ? t('run_work_left').replace('{t}', eta) : '';
  let big, sub = [];
  if (s.state === 'setup' && s.preparing) { big = t(s.waitingFor ? 'run_waiting_drive' : 'run_preparing'); sub = [s.waitingFor && t('run_waiting_drive_sub').replace('{d}', s.waitingFor)]; }
  else if (s.state === 'setup') { big = t(s.measuring ? 'run_measuring' : 'run_setup'); sub = [s.measuring && t('run_measuring_sub')]; }
  else if (s.state === 'stopping_now') big = t('run_stopping_now');
  else if (s.state === 'stopping_after_current') { big = t('run_stopping_after'); sub = [tn('files_in_progress', (s.jobs || []).length)]; }
  else if (s.state === 'paused') { big = t('state_paused'); sub = [files, work]; }
  else if (waits) { big = t('run_waits'); sub = [t('run_waits_sub').replace('{n}', num(s.activity.idleMinutes)), work]; }
  else if (busy) {
    const c = s.check || {}, before = !(s.jobs || []).length && !eta;
    big = eta ? t('run_left').replace('{t}', eta) : before && c.searching ? t('run_searching') : before && c.total ? t('run_checking') : t('run_estimating');
    sub = [c.searching ? '' : before && c.total ? t('run_checked').replace('{done}', num(c.done)).replace('{total}', num(c.total)) : files, s.etaSecs > 60 && t('run_end').replace('{t}', new Date(Date.now() + s.etaSecs * 1000).toLocaleTimeString(currentLang, clock))];
  } else if (s.state === 'completed') {
    big = saved > 0 ? t('run_saved').replace('{s}', fmtBytes(saved)) : t('run_done');
    sub = [saved > 0 && t('run_done'), files, s.elapsedText && t('run_took').replace('{t}', fmtDuration(s.elapsedSecs))];
  } else { big = t('run_idle'); sub = [t('run_idle_sub')]; }
  if (busy && meta.encoder && !waits && s.state !== 'setup') sub.push(familyName(encoderFamily(meta.encoder)) + ' ' + t('preset_' + (meta.qualityPreset || 'balanced')).toLowerCase());
  if (document.body.classList.contains('offline')) sub = [t('run_offline').replace('{t}', new Date(snapAt).toLocaleTimeString(currentLang, clock))];
  setText($('runTime'), big);
  setText($('runSub'), sub.filter(Boolean).join(', '));

  const actions = $('runActions');
  const offline = document.body.classList.contains('offline');
  if (!busy) {
    put(actions, s.canStartRun ? '<a class="btn btn-go btn-big" href="#launch">' + icon('plus') + esc(t('run_start')) + '</a>' : '');
  } else {
    if (!$('btnPauseResume')) { lastPut.delete(actions); put(actions, '<button class="btn btn-big" id="btnPauseResume"></button>' +
      '<button class="btn btn-big" id="btnStop" data-act="stopSheet">' + icon('stop') + '<span>' + esc(t('btn_stop')) + '</span></button>'); }
    const button = $('btnPauseResume'), resume = s.state === 'paused' || waits;
    button.dataset.act = waits ? 'fullSpeed' : 'pause';
    if (waits) put(button, icon('play') + '<span>' + esc(t('btn_anyway')) + '</span>'); else pauseButton(button, s.state === 'paused', true);
    if (waits) button.removeAttribute('aria-label');
    setText($('btnStop').querySelector('span'), t('btn_stop'));
    button.classList.toggle('btn-go', resume);
    button.disabled = offline || !s.canControl || s.state === 'stopping_after_current';
    $('btnStop').disabled = offline || !s.canStop;
  }
  renderIdle(s, busy);
  renderCheck(s, busy);
  renderBillet(s);
}

// renderCheck shows what comes before the conversions: the search for videos,
// then the check of each one, which goes on beside the first conversions.
let checkSig = '', checkMovedAt = 0, readStart = null;
function renderCheck(s, busy) {
  const c = s.check || {}, on = busy && s.state !== 'setup' && (c.searching || c.total > 0);
  $('checkBox').hidden = !on;
  if (!on) return;
  const reading = c.read > 0 && c.size > 0, sig = JSON.stringify(c);
  if (sig !== checkSig || s.state === 'paused' || autoPaused(s)) { checkSig = sig; checkMovedAt = Date.now(); }
  const still = Math.floor((Date.now() - checkMovedAt) / 1000);
  $('checkStalled').hidden = c.searching || still < 20;
  setText($('checkStalled'), t('check_stalled').replace('{n}', num(still)));
  setText($('checkTitle'), c.searching ? t('run_searching') : t('run_checking'));
  setText($('checkCount'), c.searching ? tn('check_found', c.done) : t('check_count').replace('{done}', num(c.done)).replace('{total}', num(c.total)));
  $('checkBar').hidden = !!c.searching;
  const done = c.searching ? 0 : (c.done + (reading ? c.read / c.size : 0)) / c.total * 100;
  $('checkBar').firstElementChild.style.clipPath = 'inset(0 ' + (100 - done) + '% 0 0)';
  $('checkBar').setAttribute('aria-valuenow', Math.floor(done));
  setText($('checkName'), c.searching ? '' : c.name);
  if (!reading || !readStart || readStart.name !== c.name) readStart = reading ? {name: c.name, at: Date.now(), read: c.read} : null;
  const secs = readStart ? (Date.now() - readStart.at) / 1000 : 0;
  const speed = secs > 2 ? ', ' + fmtBytes((c.read - readStart.read) / secs) + '/s' : '';
  setText($('checkRead'), reading ? t('check_read').replace('{done}', fmtBytes(c.read)).replace('{size}', fmtBytes(c.size)) + speed : '');
}

// What can be done when nothing runs: see the last run, take a folder again.
async function renderIdle(s, busy) {
  const on = !busy && s.state !== 'completed';
  $('idleBox').hidden = !on;
  document.body.classList.toggle('idle', !busy);
  if (!on) return;
  if (!cachedRuns) {
    cachedRuns = []; // one request, not one per update
    try { cachedRuns = await get('./api/runs?limit=100') || []; } catch (e) { cachedRuns = null; return; }
  }
  const last = cachedRuns[0];
  put($('idleBox'), !last ? '' : '<section class="block"><h2>' + esc(t('idle_last')) + '</h2>' + runItem(last) + '</section>' +
    '<section class="block"><h2>' + esc(t('idle_again')) + '</h2><div class="chips">' + recentFolders().map(p => '<button class="chip" data-act="again" data-path="' + esc(p) + '" title="' + esc(p) + '"><span>' + esc(leaf(p)) + '</span><small>' + esc(parentOf(p)) + '</small></button>').join('') + '</div></section>');
}

// recentFolders lists the folders of the latest runs, each once.
function recentFolders() {
  const seen = new Map();
  (cachedRuns || []).forEach(r => (r.SourcePaths || []).forEach(p => { if (!seen.has(p.toLowerCase())) seen.set(p.toLowerCase(), p); }));
  return [...seen.values()].slice(0, 5);
}

// The billet is the whole run, to scale: what became smaller, the space that
// this freed, what is in progress and what waits.
function renderBillet(s) {
  const st = s.stats || {};
  const made = st.finalBytes || 0, freed = Math.max(0, st.savedBytes || 0);
  const same = Math.max(0, (s.doneBytes || 0) - made - freed);
  const left = Math.max(0, (s.totalBytes || 0) - Math.max(s.doneBytes || 0, made + freed));
  const hot = Math.min(left, (s.queueFiles || []).filter(f => f.status === 'active').reduce((n, f) => n + (f.sizeBytes || 0), 0));
  const parts = [['new', made], ['freed', freed], ['same', same], ['hot', hot], ['wait', left - hot]];
  const total = parts.reduce((n, p) => n + p[1], 0);
  const bar = $('billet');
  parts.forEach(([name, size]) => {
    let el = bar.querySelector('.b-' + name);
    if (size <= 0 || !total) { if (el) el.remove(); return; }
    if (!el) {
      el = document.createElement('i');
      el.className = 'b-' + name;
      const order = parts.map(p => 'b-' + p[0]);
      const next = [...bar.children].find(c => order.indexOf(c.className) > order.indexOf(el.className));
      bar.insertBefore(el, next || null);
    }
    el.style.flexBasis = size / total * 100 + '%';
  });
  const shown = parts.filter(p => p[1] > 0);
  put($('billetKey'), shown.map(([name, size]) => '<li class="key-' + name + '"><b>' + fmtBytes(size) + '</b>' + esc(t('billet_' + name)) + '</li>').join(''));
  renderLeftOut(s);
  bar.setAttribute('aria-label', shown.map(([name, size]) => t('billet_' + name) + ' ' + fmtBytes(size)).join(', '));
}

// The files that the progress leaves out (skipped) and those whose original
// stays. Their names are only loaded while the list is open.
let leftOutSig = '';
function renderLeftOut(s) {
  const n = s.notConverted || {};
  const text = [['skipped', 'n_skipped'], ['discard', 'n_rejected'], ['error', 'n_failed']].filter(([k]) => n[k] > 0).map(([k, word]) => tn(word, n[k])).join(', ');
  $('leftOut').hidden = !text;
  setText($('leftOutText'), t('left_out').replace('{list}', text));
  const sig = JSON.stringify([currentLang, s.runMeta, n]);
  if (text && $('leftOut').open && sig !== leftOutSig) { leftOutSig = sig; loadLeftOut(); }
}

async function loadLeftOut() {
  let groups;
  try { groups = await get('./api/queue/notconverted'); } catch (e) { leftOutSig = ''; return; }
  const open = new Set([...$('leftOutBox').querySelectorAll('details[open]')].map(d => d.dataset.key));
  put($('leftOutBox'), groups.map(g => '<details class="group" data-key="' + esc(g.status + g.label) + '"' + (open.has(g.status + g.label) ? ' open' : '') + '><summary><div class="group-text"><b>' + esc(g.label) + '</b><span>' + esc(tn('files', g.files.length)) + '</span></div>' + icon('next').replace('"ico"', '"ico caret"') + '</summary>' +
    (g.help ? '<p>' + esc(g.help) + '</p>' : '') + '<ul>' + g.files.map(f => '<li>' + esc(f.name) + '<span>' + esc([f.folder, fmtBytes(f.sizeBytes)].filter(Boolean).join(', ')) + '</span>' + (f.sameAs ? '<span>' + esc(t('dup_same_as').replace('{name}', () => f.sameAs)) + '</span>' : '') + '</li>').join('') + '</ul></details>').join(''));
}

$('leftOut').addEventListener('toggle', () => { if ($('leftOut').open && latestSnap) { leftOutSig = ''; renderLeftOut(latestSnap); } });

function renderJobs(jobs) {
  const box = $('activeJobsList');
  setText($('activeJobsCount'), jobs.length ? num(jobs.length) : '');
  if (!jobs.length) { put(box, '<p class="empty">' + esc(t(latestSnap && latestSnap.check && (latestSnap.check.total || latestSnap.check.searching) ? 'no_jobs_yet' : 'no_active_jobs')) + '</p>'); return; }
  put(box, jobs.map(j =>
    '<article class="job" data-jid="' + j.id + '"><div class="job-top"><div><div class="job-name">' + esc(j.label) + '</div><div class="job-stage"></div></div><div class="job-pct"></div></div>' +
    '<div class="heat" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-label="' + esc(j.label) + '"><i></i></div>' +
    '<div class="job-foot"><span class="job-eta"></span><span class="job-elapsed"></span></div></article>').join(''));
  jobs.forEach(j => {
    const row = box.querySelector('[data-jid="' + j.id + '"]');
    setText(row.querySelector('.job-stage'), [j.stage || t('stage_encoding'), j.heightP > 0 ? j.heightP + 'p' : ''].filter(Boolean).join(', '));
    setText(row.querySelector('.job-pct'), j.pct + ' %');
    row.querySelector('.heat').setAttribute('aria-valuenow', j.pct);
    row.querySelector('.heat i').style.clipPath = 'inset(0 ' + (100 - j.pct) + '% 0 0 round 7px)';
    setText(row.querySelector('.job-eta'), j.etaSecs > 0 ? t('run_left').replace('{t}', fmtDuration(j.etaSecs)) : t('run_estimating'));
    setText(row.querySelector('.job-elapsed'), t('job_elapsed').replace('{t}', fmtDuration(j.elapsedSecs || 0)));
  });
}

const hiddenFiles = new Set(); // removed on the page, not yet on the server
const hiddenFolders = new Set();
const hiddenBatches = new Set();
// What the person opened or closed. all is '' (only the first folder is open),
// 'open' or 'closed', and folders has the ones that differ.
const queueView = {all: '', folders: new Map()};
try {
  const saved = JSON.parse(sessionStorage.getItem('queueView') || '{}');
  queueView.all = saved.all || '';
  queueView.folders = new Map(saved.folders || []);
} catch (e) { /* start with the usual view */ }

function setQueueView(all, folder, open) {
  if (folder === undefined) { queueView.all = all; queueView.folders.clear(); } else queueView.folders.set(folder, open);
  try { sessionStorage.setItem('queueView', JSON.stringify({all: queueView.all, folders: [...queueView.folders]})); } catch (e) { /* private mode: only until a reload */ }
  lastQueueSig = '';
  if (latestSnap) renderQueue(latestSnap);
}

// An update holds the first files of the queue only. Those after them come from
// the full list, which is read again when the queue changed.
function queueFilesOf(s) {
  const first = s.queueFiles || [], waiting = first.filter(f => f.status !== 'active').length;
  if ((s.queueCount || 0) <= waiting) { fullQueue = null; return first; }
  const sig = s.queueCount + '/' + s.queueBytes, list = fullQueue ? fullQueue.files : [];
  if (!fullQueue || fullQueue.sig !== sig && Date.now() - fullQueue.at > Math.max(2000, list.length * 2)) loadFullQueue(sig);
  const last = first.reduce((n, f) => Math.max(n, f.fileNum), 0);
  return first.concat(list.filter(f => f.fileNum > last));
}

function renderQueue(s) {
  const batches = (s.queuedBatches || []).filter(b => !hiddenBatches.has(b.id));
  const waiting = queueFilesOf(s).filter(f => f.status !== 'active');
  const isGone = f => hiddenFiles.has(f.fileNum) || hiddenFolders.has(f.folder || '');
  const files = waiting.filter(f => !isGone(f)), gone = waiting.filter(isGone);
  const count = Math.max(0, (s.queueCount || 0) - gone.length);
  $('queueBlock').hidden = !files.length && !batches.length;
  setText($('queueCount'), count ? tn('files', count) + ', ' + fmtBytes(s.queueBytes - gone.reduce((n, f) => n + (f.sizeBytes || 0), 0)) : '');

  const sig = JSON.stringify([currentLang, batches, files.map(f => [f.fileNum, f.status, f.detail])]);
  if (sig === lastQueueSig) return;
  lastQueueSig = sig;
  put($('queuedBatchesBox'), batches.map(b => {
    const req = b.request || {};
    return '<div class="group"><div class="file"><div class="file-name"><b>' + esc((req.paths || []).map(leaf).join(', ')) + '</b></div>' +
      '<div class="file-meta">' + esc(t('batch_after') + ', ' + familyName(encoderFamily(req.encoder)) + ', ' + t('preset_' + (req.qualityPreset || 'balanced'))) + '</div>' +
      '<div class="file-end"><button class="icon-btn" data-act="removeBatch" data-id="' + b.id + '" aria-label="' + esc(t('btn_remove')) + '">' + icon('close') + '</button></div></div></div>';
  }).join(''));
  const groups = new Map();
  files.forEach(f => {
    const key = f.folder || '';
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(f);
  });
  // Each folder keeps its element, so that an update moves neither the page nor the focus.
  const box = $('queueFilesBox'), old = new Map([...box.children].map(el => [el.dataset.folder, el]));
  let at = box.firstElementChild, opened = 0;
  [...groups].forEach(([folder, list], i) => {
    const el = old.get(folder) || document.createElement('details');
    if (!old.delete(folder)) {
      el.className = 'group';
      el.dataset.folder = folder;
      el.innerHTML = '<summary></summary><div></div>';
    }
    if (el === at) at = at.nextElementSibling; else box.insertBefore(el, at);
    const open = queueView.folders.has(folder) ? queueView.folders.get(folder) : queueView.all ? queueView.all === 'open' : i === 0;
    opened += open;
    el.dataset.opened = open ? 'yes' : '';
    el.open = open;
    put(el.firstChild, icon('folder') +
      '<div class="group-text"><b>' + esc(leaf(folder) || t('root_folder')) + '</b><span>' + esc(tn('files', list.length) + ', ' + fmtBytes(list.reduce((n, f) => n + (f.sizeBytes || 0), 0))) + '</span></div>' +
      '<button class="btn btn-quiet" data-act="removeFolder" data-folder="' + esc(folder) + '" aria-label="' + esc(t('btn_remove_folder') + ' ' + leaf(folder)) + '">' + esc(t('btn_remove_all').replace('{n}', num(list.length))) + '</button>' + icon('next').replace('"ico"', '"ico caret"'));
    put(el.lastChild, !open ? '' : list.map(f => '<div class="swipe" data-label="' + esc(t('btn_remove')) + '"><div class="file" data-swipe="' + f.fileNum + '"><div class="file-name">' + esc(f.name) + '</div>' +
      '<div class="file-meta">' + esc([fmtBytes(f.sizeBytes), f.heightP > 0 ? f.heightP + 'p' : '', f.status === 'analyzing' ? t('status_analyzing') : f.detail].filter(Boolean).join(', ')) + '</div>' +
      '<div class="file-end"><button class="icon-btn" data-act="removeFile" data-id="' + f.fileNum + '" aria-label="' + esc(t('btn_remove') + ' ' + f.name) + '">' + icon('close') + '</button></div></div></div>').join(''));
  });
  old.forEach(el => el.remove());
  $('queueFolds').hidden = groups.size < 2;
  $('btnOpenFolders').disabled = opened === groups.size;
  $('btnCloseFolders').disabled = opened === 0;
}

// removeFromQueue hides the entry at once and tells the server when the time to
// undo has passed.
function removeFromQueue(hidden, key, body, message) {
  const redraw = () => { lastQueueSig = ''; if (latestSnap && activeTab === 'live') renderQueue(latestSnap); };
  const reveal = () => { hidden.delete(key); redraw(); };
  showToast(message, {
    undo: reveal,
    run: async () => {
      if (!await send('./api/queue/remove', body)) { reveal(); return; }
      setTimeout(() => hidden.delete(key), 3000); // the next updates no longer have it
    }
  });
  hidden.add(key);
  redraw();
}

async function loadFullQueue(sig) {
  fullQueue = {files: fullQueue ? fullQueue.files : [], sig, at: Date.now()};
  try {
    const files = (await get('./api/queue')).files || [];
    if (!fullQueue) return; // the queue became short meanwhile
    fullQueue.files = files;
    if (latestSnap && activeTab === 'live') renderQueue(latestSnap);
  } catch (e) { if (fullQueue) fullQueue.sig = ''; } // the next update tries again
}

function renderActivity(a) {
  if (!a) return;
  check('[data-act="activity"]', b => b.dataset.mode === (a.mode || 'eco'));
  const idle = $('actIdle');
  if (document.activeElement !== idle && !idleTimer && a.idleMinutes > 0) idle.value = a.idleMinutes;
  $('actIdleRow').hidden = a.mode === 'off';
  setText($('actExplain'), t('act_explain_' + (a.mode || 'eco')));
  const now = !a.supported ? 'act_unavail' : a.effective === 'auto_paused' ? 'act_auto_paused' : a.effective === 'eco_throttled' ? 'act_eco' : a.userActive ? 'act_active_off' : 'act_idle';
  setText($('actDetail'), t(now));
}

let idleTimer = 0;
async function applyActivity(mode) {
  clearTimeout(idleTimer);
  idleTimer = 0;
  const now = (latestSnap && latestSnap.activity) || {};
  const idle = Math.max(1, Math.min(120, parseInt($('actIdle').value, 10) || 3));
  check('[data-act="activity"]', b => b.dataset.mode === (mode || now.mode));
  const d = await send('./api/activity', {mode: mode || now.mode || 'eco', idleMinutes: idle});
  if (d && latestSnap) latestSnap.activity = d;
  renderActivity(d || now);
}

function squeeze(before, after) {
  return '<span class="before">' + fmtBytes(before) + '</span><span class="arrow" aria-hidden="true">\u2192</span><span>' + fmtBytes(after) + '</span>';
}

function facts(list) {
  return list.filter(Boolean).map(([name, value, cls]) => '<dt>' + esc(name) + '</dt><dd class="' + (cls || '') + '">' + esc(value) + '</dd>').join('');
}

function renderResults(s) {
  const st = s.stats || {};
  $('resultsCard').hidden = !(s.totalFiles > 0 || st.filesAnalyzed > 0);
  put($('resultsSqueeze'), st.originalBytes > 0 ? squeeze(st.originalBytes, st.finalBytes) : '');
  const rejected = st.filesDiscarded || 0; // with those of too low quality
  put($('resultsFacts'), facts([
    st.savedBytes > 0 && [t('freed'), fmtBytes(st.savedBytes) + ' (' + pct(st.savedBytes, st.originalBytes) + ')', 'good'],
    [t('fact_converted'), num(st.filesImproved)],
    rejected > 0 && [t('fact_rejected'), num(rejected), 'warn'],
    st.filesSkipped > 0 && [t('fact_left_out'), num(st.filesSkipped)],
    st.filesErrored > 0 && [t('fact_errors'), num(st.filesErrored), 'bad'],
    st.vmafCount > 0 && [t('fact_quality'), num(st.avgVmaf, 1) + ' (min ' + num(st.minVmaf, 1) + ')'],
  ]));
}

let lastLogSeq = 0;

// renderLog only adds the new lines, so that the scroll position stays.
function renderLog(logs) {
  const box = $('liveLogBox');
  const last = logs.length ? logs[logs.length - 1].seq : 0;
  if (last < lastLogSeq || !logs.length) { box.innerHTML = ''; lastLogSeq = 0; }
  $('logFold').hidden = !logs.length;
  if (last <= lastLogSeq) return;
  const atEnd = box.scrollHeight - box.scrollTop - box.clientHeight < 40;
  const kinds = {kept: 'log-kept', discard: 'log-discard', error: 'log-error', summary: 'log-summary'};
  logs.filter(l => l.seq > lastLogSeq).forEach(l => {
    const line = document.createElement('div');
    line.className = 'log-line ' + (kinds[l.kind] || '');
    line.innerHTML = '<span class="log-time">' + esc(l.time) + '</span>' + esc(l.text);
    box.appendChild(line);
  });
  while (box.children.length > 300) box.firstChild.remove();
  lastLogSeq = last;
  if (atEnd) box.scrollTop = box.scrollHeight;
}

function renderDock(s) {
  const on = isBusy();
  $('dock').hidden = !on;
  document.body.classList.toggle('has-dock', on);
  if (!on) return;
  const p = runProgress(s);
  setText($('dockTitle'), s.state === 'running' && !autoPaused(s) ? t('dock_files').replace('{done}', num(s.doneFiles)).replace('{total}', num(s.totalFiles)) : t(autoPaused(s) ? 'state_paused' : 'state_' + s.state));
  setText($('dockSub'), s.state === 'running' && s.etaSecs > 0 && !autoPaused(s) ? t('run_left').replace('{t}', etaText(s)) : s.state === 'setup' ? '' : Math.round(p * 100) + ' %');
  $('dockBar').style.clipPath = 'inset(0 ' + (100 - p * 100) + '% 0 0)';
  pauseButton($('dockPause'), s.state === 'paused', false);
  $('dockPause').hidden = autoPaused(s);
  $('dockPause').disabled = document.body.classList.contains('offline') || !s.canControl || s.state === 'stopping_after_current';
}

async function control(action) {
  await send('./api/control', {action});
}

// ── New run ────────────────────────────────────────────────────────────────

let drives = null;
let dirListing = null;
let selectedPaths = [];
let launchReady = false;

async function initLaunch() {
  renderLaunchChoices();
  renderSelectedPaths();
  if (launchReady) return;
  launchReady = true;
  try {
    const [found, cfg] = await Promise.all([get('./api/fs/drives'), get('./api/config')]);
    drives = found;
    renderDrives();
    prefillLaunch(cfg);
    if (drives.length) browsePath(drives[0].root);
  } catch (e) {
    launchReady = false;
    failed($('dirList'), e.message, 'retryLaunch');
  }
  if (!cachedRuns) cachedRuns = await get('./api/runs?limit=100').catch(() => null);
  renderRecentFolders();
}

function renderRecentFolders() {
  const list = recentFolders().filter(p => !isPicked(p));
  $('recentFolders').hidden = !list.length;
  put($('recentChips'), list.map(p => '<button class="chip" data-act="togglePath" data-path="' + esc(p) + '" title="' + esc(p) + '"><span>' + esc(leaf(p)) + '</span><small>' + esc(parentOf(p)) + '</small></button>').join(''));
}

// On a phone the folders of the PC open over the page, on a large screen they
// are a part of it.
function placeBrowser() {
  const box = $('browser');
  if (box.open) box.close();
  if (!narrowScreen.matches) box.setAttribute('open', '');
}
const narrowScreen = matchMedia('(max-width: 699px), (max-height: 500px)');
narrowScreen.addEventListener('change', placeBrowser);
placeBrowser();

const driveText = d => d.root + (d.freeBytes > 0 ? ' (' + t('drive_free').replace('{s}', fmtBytes(d.freeBytes)) + ')' : '');

function renderDrives() {
  const here = dirListing ? dirListing.path.toUpperCase() : '';
  put($('driveChips'), drives.length < 2 ? '' : drives.map(d => '<button class="chip" data-act="browse" data-path="' + esc(d.root) + '" aria-checked="' + here.startsWith(d.root.toUpperCase()) + '">' +
    esc(d.root) + '<small>' + (d.freeBytes > 0 ? esc(t('drive_free').replace('{s}', fmtBytes(d.freeBytes))) : '') + '</small></button>').join(''));
  fillDrives($('cfgOutputDrive'), [['', t('opt_same_drive')]]);
  fillDrives($('defOutputDrive'), [['', t('opt_ask_tui')], ['same', t('opt_same_drive')]]);
}

// fillDrives keeps the value of the list, also one that is not a known drive.
function fillDrives(list, first, value = list.value) {
  const options = first.concat((drives || []).map(d => [d.root, driveText(d)]));
  if (value && !options.some(o => o[0] === value)) options.push([value, value]);
  list.innerHTML = options.map(o => '<option value="' + esc(o[0]) + '">' + esc(o[1]) + '</option>').join('');
  list.value = value;
}

function prefillLaunch(c) {
  $('cfgEncoder').value = c.videoEncoder || 'auto';
  $('cfgFilmGrain').value = [0, 6, 10].includes(c.av1FilmGrain) ? c.av1FilmGrain : 0;
  $('cfgJobs').value = c.maxParallelJobs > 1 ? c.maxParallelJobs : 0;
  $('cfgTargetVmaf').value = c.targetVmaf || 95;
  $('cfgMinVmaf').value = c.minVmaf || 92;
  $('cfgForceHevc').checked = !!c.forceHevcByDefault;
  $('cfgForceAv1').checked = !!c.forceAv1ByDefault;
  $('cfgBypass').checked = !!c.bypassByDefault;
  $('cfgNoVerify').checked = !c.verifyQuality;
  launchPreset = c.qualityPreset || 'balanced';
  const out = c.defaultOutputDrive && c.defaultOutputDrive !== 'same' ? c.defaultOutputDrive : '';
  fillDrives($('cfgOutputDrive'), [['', t('opt_same_drive')]], out);
  renderLaunchChoices();
}

let launchPreset = 'balanced';

function renderLaunchChoices() {
  const enc = $('cfgEncoder').value;
  check('[data-act="codec"]', b => b.dataset.codec === encoderFamily(enc));
  check('[data-act="preset"]', b => b.dataset.preset === launchPreset);
  const caps = (latestSnap && latestSnap.capabilities) || {};
  $('fieldFilmGrain').hidden = enc !== 'libsvtav1' && !(enc === 'auto_av1' && caps.bestAv1 === 'libsvtav1');
  const how = e => !e ? '' : t(/^lib/.test(e) ? 'codec_cpu' : 'codec_gpu');
  setText($('bestHevc'), how(caps.bestHevc));
  setText($('bestAv1'), how(caps.bestAv1));

  // AV1 converts H.265 videos too. Only those that Reforge met before are counted.
  const av1 = encoderFamily(enc) === 'av1';
  $('fieldForceHevc').hidden = av1;
  $('redoNote').hidden = !av1 || $('cfgRetryRejected').checked;
  $('redoNote').className = hevcDone ? 'note' : 'hint';
  setText($('redoNote'), hevcDone ? tn('redo_hevc', hevcDone) : t('redo_hevc_any'));

  const s = latestSnap;
  const banner = $('launchBanner');
  const btn = $('btnStartRun');
  const blocked = s && !s.canStartRun;
  banner.hidden = !s || (s.canStartRun && !isBusy());
  if (!banner.hidden) setText(banner, t(blocked ? 'launch_unavailable' : 'launch_busy'));
  btn.disabled = !s || blocked || !selectedPaths.length;
  setText(btn, t(isBusy() ? 'btn_enqueue' : $('cfgDryRun').checked ? 'btn_simulate' : 'btn_start'));
}

// The videos of the chosen folders that are H.265 already: AV1 redoes them.
let hevcDone = 0;
async function countHevcDone() {
  const asked = selectedPaths;
  let n = 0;
  if (asked.length) {
    try { n = (await (await apiFetch('./api/runs/check', post({paths: asked}))).json()).hevcDone || 0; } catch (e) { /* only a hint */ }
  }
  if (asked !== selectedPaths) return; // other folders were chosen meanwhile
  hevcDone = n;
  renderLaunchChoices();
}

async function browsePath(path) {
  $('dirList').style.opacity = 0.5;
  try {
    dirListing = await get('./api/fs/list?path=' + encodeURIComponent(path));
    renderDir();
    $('dirList').scrollTop = 0;
  } catch (e) {
    showToast(e.message);
  }
  $('dirList').style.opacity = '';
}

const isPicked = p => selectedPaths.some(x => x.toLowerCase() === p.toLowerCase());

function renderDir() {
  const d = dirListing;
  const sep = d.path.includes('\\') ? '\\' : '/';
  const parts = d.path.split(/[\\/]/).filter(Boolean);
  let at = d.path.startsWith('/') ? '/' : '';
  const crumbs = (at ? [['/', '/']] : []).concat(parts.map((name, i) => {
    at += (at && !/[\\/]$/.test(at) ? sep : '') + name;
    return [name, !i && name.endsWith(':') ? at + sep : at];
  }));
  put($('crumbs'), crumbs.map(([name, path]) => '<button data-act="browse" data-path="' + esc(path) + '">' + esc(name) + '</button>').join('<span>\u203a</span>'));
  $('crumbs').scrollLeft = 1e5;
  $('btnUp').disabled = !d.parent;
  put($('dirList'), d.subdirs.length ? d.subdirs.map(sub => {
    const on = isPicked(sub.path);
    return '<div class="dir' + (on ? ' on' : '') + '"><button class="dir-tick" role="checkbox" data-act="togglePath" data-path="' + esc(sub.path) + '" aria-checked="' + on + '" aria-label="' + esc(t('btn_pick') + ' ' + sub.name) + '"><i>' + (on ? icon('check') : '') + '</i></button>' +
      '<button class="dir-open" data-act="browse" data-path="' + esc(sub.path) + '"><span>' + esc(sub.name) + '</span>' + icon('next') + '</button></div>';
  }).join('') : '<p class="empty">' + esc(t('no_subdirs')) + '</p>');
  const here = isPicked(d.path);
  setText($('btnAddOpen'), t(here ? 'btn_drop_open' : 'btn_add_open') + (d.directVideoFiles > 0 ? ' (' + tn('videos', d.directVideoFiles) + ', ' + fmtBytes(d.directVideoBytes) + ')' : ''));
  if (drives) renderDrives();
}

function togglePath(p) {
  selectedPaths = isPicked(p) ? selectedPaths.filter(x => x.toLowerCase() !== p.toLowerCase()) : selectedPaths.concat(p);
  renderSelectedPaths();
  if (dirListing) renderDir();
  renderLaunchChoices();
}

function renderSelectedPaths() {
  const n = selectedPaths.length;
  put($('selectedPathsList'), selectedPaths.map(p => '<div class="picked"><div><b>' + esc(leaf(p)) + '</b><span>' + esc(parentOf(p)) + '</span></div><button class="icon-btn" data-act="togglePath" data-path="' + esc(p) + '" aria-label="' + esc(t('btn_remove') + ' ' + p) + '">' + icon('close') + '</button></div>').join(''));
  put($('tray'), n ? '<b>' + esc(tn('folders', n)) + '</b><small>' + esc(selectedPaths.map(leaf).join(', ')) + '</small>' : esc(t('no_dirs_added')));
  setText($('btnBrowse'), t(n ? 'btn_browse_more' : 'btn_browse'));
  $('btnBrowse').classList.toggle('btn-go', !n);
  setText($('btnPicked'), n ? t('btn_picked').replace('{n}', num(n)) : t('btn_close'));
  renderRecentFolders();
  if (checkedPaths !== selectedPaths) { checkedPaths = selectedPaths; countHevcDone(); }
}
let checkedPaths = null;

// A retry handles the rejected files only, whatever their codec: the options
// that widen the selection do not apply to it.
function onRetryRejected() {
  ['cfgForceHevc', 'cfgForceAv1', 'cfgBypass'].forEach(id => { $(id).disabled = $('cfgRetryRejected').checked; });
  renderLaunchChoices();
}

async function startRun() {
  const btn = $('btnStartRun');
  btn.disabled = true;
  const d = await send('./api/runs/start', {
    paths: selectedPaths,
    encoder: $('cfgEncoder').value,
    qualityPreset: launchPreset,
    filmGrain: parseInt($('cfgFilmGrain').value, 10) || 0,
    parallelJobs: parseInt($('cfgJobs').value, 10) || 0,
    outputDrive: $('cfgOutputDrive').value,
    targetVmaf: parseFloat($('cfgTargetVmaf').value) || 95,
    minVmaf: parseFloat($('cfgMinVmaf').value) || 92,
    forceHevc: $('cfgForceHevc').checked,
    forceAv1: $('cfgForceAv1').checked,
    bypass: $('cfgBypass').checked,
    retryRejected: $('cfgRetryRejected').checked,
    noVerify: $('cfgNoVerify').checked,
    dryRun: $('cfgDryRun').checked
  });
  if (d) {
    selectedPaths = [];
    $('cfgRetryRejected').checked = false; // asked for once, not for the next run
    onRetryRejected();
    showToast(t(d.queued ? 'run_queued' : 'run_started'));
    location.hash = '#live';
  }
  renderLaunchChoices();
}

// ── History ────────────────────────────────────────────────────────────────

let cachedRuns = null;

async function showRuns() {
  if (!cachedRuns) put($('runsListPane'), '<p class="empty">' + esc(t('loading')) + '</p>');
  try {
    cachedRuns = await get('./api/runs?limit=100') || [];
  } catch (e) {
    if (!cachedRuns || !cachedRuns.length) { cachedRuns = null; failed($('runsListPane'), e.message, 'retryPage'); } else showToast(e.message);
    return;
  }
  if (activeTab !== 'runs') return;
  renderRunsList();
  const id = openRun || (wideScreen.matches && cachedRuns.length ? cachedRuns[0].ID : 0);
  if (id) showRun(id);
}

const runFreed = r => Math.max(0, (r.OriginalBytes || 0) - (r.ConvertedBytes || 0));
const shrinkBar = (before, after) => '<div class="shrink' + (after < before ? '' : ' none') + '" aria-hidden="true"><i style="width:' + (before > 0 ? Math.min(100, after / before * 100) : 100) + '%"></i></div>';

function folderNames(paths) {
  const names = (paths || []).map(leaf);
  return names.length > 2 ? names.slice(0, 2).join(', ') + ' +' + (names.length - 2) : names.join(', ');
}

function renderRunsList() {
  if (!cachedRuns.length) {
    put($('runsListPane'), '<div class="empty"><p>' + esc(t('runs_none')) + '</p><p class="hint">' + esc(t('runs_none_why')) + '</p></div>');
    return;
  }
  const shown = openRun || (wideScreen.matches ? cachedRuns[0].ID : 0);
  let month = '';
  put($('runsListPane'), cachedRuns.map(r => {
    const name = fmtDate(r.StartedAt, {month: 'long', year: 'numeric'});
    const head = name === month ? '' : '<div class="month">' + esc(name) + '</div>';
    month = name;
    return head + runItem(r, r.ID === shown);
  }).join(''));
}

function runItem(r, shown) {
  const freed = runFreed(r);
  return '<a class="run-item" href="#runs/' + r.ID + '"' + (shown ? ' aria-current="true"' : '') + '><b>' + esc(folderNames(r.SourcePaths) || t('run_word') + ' ' + r.ID) + '</b>' +
      '<b class="freed">' + (freed > 0 ? '\u2212' + fmtBytes(freed) : esc(t('no_gain'))) + '</b>' +
      '<span>' + esc(fmtDate(r.StartedAt, dayTime) + ', ' + tn('files', r.AttachedTotal || r.FileCount || 0)) + '</span><span class="pct">' + (freed > 0 ? pct(freed, r.OriginalBytes) : '') + '</span>' +
      shrinkBar(r.OriginalBytes, r.ConvertedBytes) + '</a>';
}

function fileBadge(f) {
  if (f.Error) return tag('er', f.Label || noteLabel(f.Error));
  if (f.Note === 'not_beneficial' || f.Note === 'low_quality') return tag('wa', f.Label || noteLabel(f.Note));
  return f.Note ? tag('', noteLabel(f.Note)) : tag('ok', t('kept_badge'));
}

const isKept = f => !f.Error && !f.Note && f.ConvertedSize > 0;

function fileRow(f, when) {
  const kept = isKept(f);
  const score = f.VMAFScore > 0 ? (f.QualityMetric === 'ssim' ? 'SSIM ' + num(f.VMAFScore, 3) : 'VMAF\u00a0' + num(f.VMAFScore, 1)) : '';
  const codecs = fmtCodec(f.SourceCodec) + (f.TargetCodec && !/^already/.test(f.Note || '') ? ' \u2192 ' + fmtCodec(f.TargetCodec) : '');
  return '<div class="file"><div class="file-name">' + esc(leaf(f.SourcePath) || f.FileHash) + (kept ? '' : ' ' + fileBadge(f)) + '</div>' +
    '<div class="file-meta">' + esc([when && fmtDate(f.ConvertedAt, dayTime), codecs, score, f.EffectiveCRF > 0 ? 'CRF\u00a0' + f.EffectiveCRF : ''].filter(Boolean).join(', ')) + '</div>' +
    '<div class="file-end">' + (kept ? '<b>\u2212' + pct(f.OriginalSize - f.ConvertedSize, f.OriginalSize) + '</b><small>' + fmtBytes(f.OriginalSize) + ' \u2192 ' + fmtBytes(f.ConvertedSize) + '</small>' : fmtBytes(f.OriginalSize)) + '</div>' +
    (f.Help ? '<p class="file-help">' + esc(f.Help) + '</p>' : '') + '</div>';
}

let runGroups = [];

async function showRun(id) {
  const box = $('runDetailPane');
  const meta = (cachedRuns || []).find(r => r.ID === id) || {};
  document.querySelectorAll('.run-item').forEach(a => {
    if (a.hash === '#runs/' + id) a.setAttribute('aria-current', 'true'); else a.removeAttribute('aria-current');
  });
  if (box.dataset.run !== String(id)) { box.dataset.run = id; put(box, '<p class="empty">' + esc(t('loading')) + '</p>'); }
  let files, samples;
  try {
    [files, samples] = await Promise.all([get('./api/runs/' + id + '/files'), get('./api/runs/' + id + '/concurrency').catch(() => [])]);
  } catch (e) {
    failed(box, e.message, 'retryPage');
    return;
  }
  if (box.dataset.run !== String(id)) return; // another run was opened meanwhile
  files = files || [];
  samples = samples || [];

  const groups = new Map();
  files.forEach(f => {
    const dir = parentOf(f.SourcePath || '') || f.DriveRoot || '';
    if (!groups.has(dir)) groups.set(dir, {dir, files: [], before: 0, after: 0, errors: 0});
    const g = groups.get(dir);
    g.files.push(f);
    g.before += f.OriginalSize || 0;
    g.after += isKept(f) ? f.ConvertedSize : f.OriginalSize || 0;
    if (f.Error) g.errors++;
  });
  runGroups = [...groups.values()].sort((a, b) => a.dir.localeCompare(b.dir));
  const freed = runFreed(meta);
  const took = (new Date(meta.EndedAt) - new Date(meta.StartedAt)) / 1000;
  const skipped = (meta.SkippedAlreadyHEVC || 0) + (meta.SkippedAlreadyAV1 || 0) + (meta.SkippedDolbyVision || 0);
  const rejected = (meta.NotBeneficialFiles || 0) + (meta.LowQualityFiles || 0);
  lastPut.delete(box);
  put(box, '<div class="detail-hero"><div class="squeeze">' + (freed > 0 ? squeeze(meta.OriginalBytes, meta.ConvertedBytes) : esc(t('no_gain'))) + '</div>' +
    (freed > 0 ? '<p class="freed-line">' + esc(t('freed') + ' ' + fmtBytes(freed) + ' (' + pct(freed, meta.OriginalBytes) + ')') + '</p>' + shrinkBar(meta.OriginalBytes, meta.ConvertedBytes) : '') + '</div>' +
    '<div class="offer" id="runOriginals" hidden></div>' +
    '<dl class="facts">' + facts([
      [t('fact_started'), fmtDate(meta.StartedAt, {dateStyle: 'long', timeStyle: 'short'})],
      took > 0 && [t('fact_duration'), fmtDuration(took)],
      meta.Encoder && [t('lbl_encoder'), meta.Encoder + (meta.QualityPreset ? ', ' + t('preset_' + meta.QualityPreset) : '')],
      [t('fact_converted'), num(meta.ConvertedKept)],
      rejected > 0 && [t('fact_rejected'), num(rejected), 'warn'],
      skipped > 0 && [t('fact_skipped'), num(skipped)],
      meta.ErroredFiles > 0 && [t('fact_errors'), num(meta.ErroredFiles), 'bad'],
      meta.VMAFCount > 0 && [t('fact_quality'), num(meta.AvgVMAF, 1) + ' (' + tn('files', meta.VMAFCount) + ')'],
    ]) + '</dl>' +
    '<section class="block"><h2>' + esc(t('col_files')) + '</h2>' + (files.length ? runGroups.map((g, i) => {
      const saved = g.before - g.after;
      return '<details class="group" data-group="' + i + '"' + (runGroups.length === 1 ? ' open' : '') + '><summary>' + icon('folder') + '<div class="group-text"><b>' + esc(leaf(g.dir)) + '</b><span>' +
        esc(tn('files', g.files.length) + (saved > 0 ? ', \u2212' + fmtBytes(saved) : '')) + (g.errors ? ', <span class="bad">' + esc(tn('errors', g.errors)) + '</span>' : '') + '</span></div>' + icon('next').replace('"ico"', '"ico caret"') + '</summary>' +
        '<div class="group-files">' + (runGroups.length === 1 ? g.files.map(f => fileRow(f)).join('') : '') + '</div></details>';
    }).join('') : '<p class="empty">' + esc(t('runs_no_files')) + '</p>') + '</section>' +
    (samples.length > 1 ? '<section class="block"><h2>' + esc(t('conc_title')) + '</h2><div class="chart" id="chartRunConcurrency"></div></section>' : ''));
  if (samples.length > 1) concurrencyChart($('chartRunConcurrency'), samples);
  renderRunOriginals();
  refreshOriginalsOffer();
}

// The files of a folder are only drawn when it opens: a run can hold thousands.
document.addEventListener('toggle', ev => {
  const el = ev.target;
  if (el.dataset.group !== undefined && el.open) {
    const list = el.querySelector('.group-files');
    if (!list.firstChild) list.innerHTML = runGroups[el.dataset.group].files.map(f => fileRow(f)).join('');
  }
  if (el.dataset.folder !== undefined) {
    if (el.open !== !!el.dataset.opened) setQueueView('', el.dataset.folder, el.open); // opened or closed by hand
  }
}, true);

// ── Statistics ─────────────────────────────────────────────────────────────

let cachedDashboard = null;
let statsDrive = '';
let statsRequest = 0;
let recentShown = 8;

async function loadDashboard() {
  const request = ++statsRequest;
  try {
    const d = await get('./api/dashboard?drive=' + encodeURIComponent(statsDrive));
    if (request !== statsRequest) return; // another drive was chosen meanwhile
    cachedDashboard = d;
    renderDashboard();
  } catch (e) {
    if (!cachedDashboard) failed($('dbHero'), e.message, 'retryPage'); else showToast(e.message);
  }
  $('tab-dashboard').classList.toggle('blank', !cachedDashboard || !(cachedDashboard.stats || {}).TotalFiles);
}

function renderDashboard() {
  const d = cachedDashboard, st = d.stats || {};
  const roots = d.driveRoots || [];
  put($('dbDrives'), roots.length < 2 && !statsDrive ? '' : [''].concat(roots).map(r => '<button class="chip" role="radio" data-act="statsDrive" data-drive="' + esc(r) + '">' + esc(r || t('all_drives')) + '</button>').join(''));
  check('[data-act="statsDrive"]', b => b.dataset.drive === statsDrive);

  const before = st.KeptOriginal || 0, after = st.KeptConverted || 0, freed = Math.max(0, before - after);
  const week = (d.spaceSavedWeek || {}).BytesSaved || 0, month = (d.spaceSavedMonth || {}).BytesSaved || 0;
  lastPut.delete($('dbHero'));
  put($('dbHero'), !st.TotalFiles ? '<div class="empty"><p>' + esc(t('runs_none')) + '</p><p class="hint">' + esc(t('runs_none_why')) + '</p></div>' :
    '<p class="figure">' + fmtBytes(freed) + '</p><p class="hint">' + esc(t('db_freed_on').replace('{n}', num(st.SuccessCount))) + ' <a href="#originals">' + esc(t('db_freed_how')) + '</a></p>' +
    '<div class="squeeze">' + squeeze(before, after) + '</div>' + shrinkBar(before, after) +
    '<dl class="figures">' + [
      [t('db_lighter'), pct(freed, before), ''],
      [t('db_week'), fmtBytes(week), ''],
      [t('db_month'), fmtBytes(month), ''],
      [t('fact_quality'), st.VMAFCount > 0 ? num(st.AvgVMAF, 1) : t('orig_unmeasured'), st.VMAFCount > 0 && st.VMAFCount < st.SuccessCount ? t('db_quality_sub').replace('{n}', num(st.VMAFCount)) : '']
    ].map(([a, b, c]) => '<div><dt>' + esc(a) + '</dt><dd>' + esc(b) + (c ? '<small>' + esc(c) + '</small>' : '') + '</dd></div>').join('') + '</dl>');

  const biggest = Math.max(st.KeptHEVCOriginal || 0, st.KeptAV1Original || 0, 1);
  put($('dbSizes'), [['hevc', st.KeptHEVC, st.KeptHEVCOriginal, st.KeptHEVCConverted], ['av1', st.KeptAV1, st.KeptAV1Original, st.KeptAV1Converted]].filter(r => r[1] > 0).map(([fam, n, b, a]) =>
    '<div class="meter"><div class="meter-top"><b>' + familyName(fam) + '</b><span>' + esc(tn('files', n)) + '</span></div>' +
    '<div class="meter-bar" aria-hidden="true"><i class="after" style="width:' + a / biggest * 100 + '%;background:var(--' + fam + ')"></i><i class="rest" style="width:' + (b - a) / biggest * 100 + '%;background:color-mix(in oklab, var(--' + fam + ') 24%, transparent)"></i></div>' +
    '<div class="meter-top"><span>' + fmtBytes(b) + ' \u2192 ' + fmtBytes(a) + '</span><b>\u2212' + pct(b - a, b) + '</b></div></div>').join('') || '<p class="hint">' + esc(t('runs_none')) + '</p>');

  const outcome = [
    ['var(--hevc)', t('donut_hevc'), st.KeptHEVC], ['var(--av1)', t('donut_av1'), st.KeptAV1],
    ['light-dark(#8a95a5, #6b7889)', t('donut_already'), (st.AlreadyHEVC || 0) + (st.AlreadyAV1 || 0) + (st.SkippedDolbyVision || 0)],
    ['light-dark(#c98500, #d9a13a)', t('fact_rejected'), (st.NotBeneficial || 0) + (st.LowQuality || 0)], ['light-dark(#c93636, #e8665f)', t('fact_errors'), st.ErrorCount]
  ].filter(p => p[2] > 0);
  const all = outcome.reduce((n, p) => n + p[2], 0);
  put($('dbOutcome'), '<div class="parts" aria-hidden="true">' + outcome.map(p => '<i style="flex:' + p[2] + ' 0 0;background:' + p[0] + '"></i>').join('') + '</div>' +
    '<ul class="legend">' + outcome.map(p => '<li><i style="background:' + p[0] + '"></i><span>' + esc(p[1]) + '</span><b>' + num(p[2]) + '</b><span style="flex:0 0 52px;text-align:right">' + pct(p[2], all) + '</span></li>').join('') + '</ul>');

  const formats = (d.formats || []).slice().sort((a, b) => b.Count - a.Count).slice(0, 6);
  const top = Math.max(1, ...formats.map(f => f.Count));
  put($('dbFormats'), formats.map(f => '<div class="meter"><div class="meter-top"><b>' + esc(fmtCodec(f.SourceCodec)) + ' <span>' + esc(f.SourceContainer || '') + '</span></b><span>' + num(f.Count) + '</span></div>' +
    '<div class="meter-bar" style="height:10px" aria-hidden="true"><i style="width:' + f.Count / top * 100 + '%;background:var(--t3)"></i></div></div>').join(''));

  const recent = d.recent || [];
  put($('dbRecent'), recent.slice(0, recentShown).map(f => fileRow(f, true)).join(''));
  $('btnMoreRecent').hidden = recent.length <= recentShown;
  renderTimeline();
}

function setRange(days) {
  const day = d => new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
  $('tlTo').value = '';
  $('tlFrom').value = days ? day(new Date(Date.now() - (days - 1) * 864e5)) : '';
  renderTimeline(days);
}

let rangeDays = 0;

// renderTimeline groups the days by week or by month when there are too many
// for bars that a finger can hit.
function renderTimeline(days) {
  if (!cachedDashboard) return;
  if (days !== undefined) rangeDays = days;
  check('[data-act="range"]', b => Number(b.dataset.days) === rangeDays);
  const points = (cachedDashboard.timeline || []).filter(p => p.Date && (!statsDrive || p.DriveRoot === statsDrive));
  const today = new Date().toISOString().slice(0, 10);
  const from = $('tlFrom').value || points.reduce((m, p) => p.Date < m ? p.Date : m, today);
  const to = $('tlTo').value || today;
  const span = Math.round((Date.parse(to) - Date.parse(from)) / 864e5) + 1;
  const unit = span > 400 ? 'month' : span > 45 ? 'week' : 'day';
  const bin = date => {
    if (unit === 'month') return date.slice(0, 7) + '-01';
    if (unit === 'day') return date;
    const d = new Date(date + 'T00:00:00Z');
    d.setUTCDate(d.getUTCDate() - (d.getUTCDay() + 6) % 7);
    return d.toISOString().slice(0, 10);
  };
  const bins = new Map();
  for (let d = new Date(from + 'T00:00:00Z'), i = 0; i < span && i < 4000; i++, d.setUTCDate(d.getUTCDate() + 1)) bins.set(bin(d.toISOString().slice(0, 10)), {files: 0, by: {}});
  // The colour belongs to the drive, whatever the filter shows.
  const roots = (cachedDashboard.driveRoots || []).slice().sort();
  points.forEach(p => {
    const b = p.Date >= from && p.Date <= to && bins.get(bin(p.Date));
    if (!b) return;
    b.files += p.Count || 0;
    b.by[p.DriveRoot] = (b.by[p.DriveRoot] || 0) + Math.max(0, p.BytesSaved || 0);
  });
  columnChart($('chartTimeline'), [...bins].map(([date, b]) => ({date, ...b})), roots, unit);
}

// ── Charts ─────────────────────────────────────────────────────────────────

const driveColor = i => 'var(--drive' + (i % 8 + 1) + ')';
const redraw = new Map(); // element -> function that draws it at its present width
const sizes = new ResizeObserver(list => list.forEach(e => {
  const draw = redraw.get(e.target);
  if (draw && !e.target.isConnected) { redraw.delete(e.target); sizes.unobserve(e.target); } else if (draw) draw();
}));

function keepDrawn(el, draw) {
  redraw.set(el, draw);
  sizes.observe(el);
  draw();
}

// niceTop rounds the top of an axis to 1, 2 or 5 of the unit that is shown.
function niceTop(v) {
  const unit = Math.pow(1024, Math.max(0, Math.floor(Math.log(Math.max(v, 1)) / Math.log(1024))));
  const x = v / unit, p = Math.pow(10, Math.floor(Math.log10(Math.max(x, 1))));
  return [1, 2, 4, 5, 10].map(k => k * p).find(k => k >= x) * unit;
}

function columnChart(el, data, roots, unit) {
  const label = date => {
    const d = new Date(date + 'T12:00:00Z');
    if (unit === 'month') return d.toLocaleDateString(currentLang, {month: 'long', year: 'numeric'});
    const text = d.toLocaleDateString(currentLang, {day: 'numeric', month: 'long'});
    return unit === 'week' ? t('week_of').replace('{d}', text) : text;
  };
  const total = d => roots.reduce((n, r) => n + (d.by[r] || 0), 0);
  const used = roots.filter(r => data.some(d => d.by[r] > 0));
  const sum = data.reduce((n, d) => n + total(d), 0), files = data.reduce((n, d) => n + d.files, 0);
  let on = -1;
  const read = () => {
    const d = data[on];
    const each = d && used.length > 1 ? roots.filter(r => d.by[r] > 0).map(r => r + ' ' + fmtBytes(d.by[r])).join(', ') : '';
    el.querySelector('.chart-read').innerHTML = d ? '<b>' + fmtBytes(total(d)) + '</b><span>' + esc([label(d.date), tn('files', d.files), each].filter(Boolean).join(', ')) + '</span>'
      : '<b>' + fmtBytes(sum) + '</b><span>' + esc(tn('files', files) + ', ' + t('chart_touch')) + '</span>';
    el.querySelectorAll('.band').forEach((b, i) => b.classList.toggle('on', i === on));
  };
  if (!sum) {
    redraw.delete(el);
    el.innerHTML = '<p class="empty">' + esc(t('tl_none')) + '</p>';
    return;
  }
  keepDrawn(el, () => {
    const w = el.clientWidth;
    if (!w) return;
    const h = w < 600 ? 210 : 270, left = 58, bottom = 26, step = (w - left) / data.length;
    const bar = Math.min(24, Math.max(2, step - Math.min(6, step * 0.3)));
    const top = niceTop(Math.max(1, ...data.map(total)));
    const y = v => 8 + (h - bottom - 8) * (1 - v / top);
    let svg = [0, 0.5, 1].map(k => '<line class="grid" x1="' + left + '" x2="' + w + '" y1="' + y(top * k) + '" y2="' + y(top * k) + '"/><text x="' + (left - 8) + '" y="' + (y(top * k) + 4) + '" text-anchor="end">' + fmtBytes(top * k, true) + '</text>').join('');
    const every = Math.ceil(data.length / Math.max(2, Math.floor((w - left) / 74)));
    data.forEach((d, i) => {
      const x = left + i * step;
      svg += '<rect class="band" x="' + x + '" y="0" width="' + step + '" height="' + (h - bottom) + '"/>';
      let at = 0;
      const stack = roots.filter(r => d.by[r] > 0);
      stack.forEach((r, k) => {
        const y1 = y(at), y0 = y(at += d.by[r]), last = k === stack.length - 1;
        const hgt = Math.max(1, y1 - y0 - (k ? 2 : 0)), rad = last ? Math.min(4, bar / 2, hgt) : 0, x0 = x + (step - bar) / 2, yt = y1 - (k ? 2 : 0) - hgt;
        svg += '<path fill="' + driveColor(roots.indexOf(r)) + '" d="M' + x0 + ' ' + (yt + hgt) + 'V' + (yt + rad) + 'q0 ' + -rad + ' ' + rad + ' ' + -rad + 'h' + (bar - 2 * rad) + 'q' + rad + ' 0 ' + rad + ' ' + rad + 'V' + (yt + hgt) + 'z"/>';
      });
      if (i % every === 0 && x + 50 < w) svg += '<text x="' + (x + (step - bar) / 2) + '" y="' + (h - 6) + '">' + esc(new Date(d.date + 'T12:00:00Z').toLocaleDateString(currentLang, unit === 'month' ? {month: 'short', year: '2-digit'} : {day: 'numeric', month: 'short'})) + '</text>';
    });
    el.innerHTML = '<div class="chart-read" aria-live="polite"></div><svg tabindex="0" role="img" aria-label="' + esc(t('db_tl_title') + ': ' + fmtBytes(sum)) + '" viewBox="0 0 ' + w + ' ' + h + '" height="' + h + '">' + svg + '</svg>' +
      (used.length > 1 ? '<div class="chart-legend">' + used.map(r => '<span><i style="background:' + driveColor(roots.indexOf(r)) + '"></i>' + esc(r) + '</span>').join('') + '</div>' : '');
    read();
    const s = el.querySelector('svg');
    const pick = ev => {
      const i = Math.floor((ev.clientX - s.getBoundingClientRect().left - left) / step);
      on = i >= 0 && i < data.length ? i : -1;
      read();
    };
    s.onpointerdown = s.onpointermove = pick;
    s.onmousedown = ev => ev.preventDefault(); // no focus frame for a finger or a mouse
    s.onpointerleave = ev => { if (ev.pointerType === 'mouse') { on = -1; read(); } };
    s.onkeydown = ev => {
      const by = {ArrowLeft: -1, ArrowRight: 1}[ev.key];
      if (!by) return;
      ev.preventDefault();
      on = on < 0 ? (by > 0 ? 0 : data.length - 1) : Math.max(0, Math.min(data.length - 1, on + by));
      read();
    };
  });
}

// concurrencyChart shows how many files were converted at once.
function concurrencyChart(el, samples) {
  const pts = samples.map(p => ({at: Date.parse(p.ts), n: p.activeWorkers || 0, max: p.maxWorkers || 1, state: p.activityState || 'full'}));
  let on = -1;
  const time = ms => new Date(ms).toLocaleTimeString(currentLang, clock);
  const read = () => {
    const p = pts[on < 0 ? pts.length - 1 : on];
    const why = {eco_throttled: 'act_eco_throttled', auto_paused: 'act_paused_auto', manual_paused: 'act_paused_manual'}[p.state];
    el.querySelector('.chart-read').innerHTML = '<b>' + esc(t('conc_of').replace('{n}', p.n).replace('{max}', p.max)) + '</b><span>' + esc([time(p.at), why && t(why)].filter(Boolean).join(', ')) + '</span>';
  };
  keepDrawn(el, () => {
    const w = el.clientWidth;
    if (!w) return;
    const h = 120, left = 18, t0 = pts[0].at, t1 = Math.max(pts[pts.length - 1].at, t0 + 1), top = Math.max(...pts.map(p => Math.max(p.n, p.max)));
    const x = ms => left + (w - left - 4) * (ms - t0) / (t1 - t0), y = v => 8 + (h - 32) * (1 - v / top);
    const line = key => 'M' + pts.map((p, i) => (i ? 'H' + x(p.at) + 'V' : x(p.at) + ' ') + y(p[key])).join('') + 'H' + x(t1);
    el.innerHTML = '<div class="chart-read"></div><svg role="img" aria-label="' + esc(t('conc_title')) + '" viewBox="0 0 ' + w + ' ' + h + '" height="' + h + '">' +
      [0, top].map(v => '<line class="grid" x1="' + left + '" x2="' + w + '" y1="' + y(v) + '" y2="' + y(v) + '"/><text x="0" y="' + (y(v) + 4) + '">' + v + '</text>').join('') +
      '<path d="' + line('n') + 'V' + y(0) + 'H' + x(t0) + 'z" fill="var(--t3)" opacity="0.14"/><path d="' + line('n') + '" fill="none" stroke="var(--t3)" stroke-width="2"/>' +
      '<text x="' + left + '" y="' + (h - 4) + '">' + time(t0) + '</text><text x="' + w + '" y="' + (h - 4) + '" text-anchor="end">' + time(t1) + '</text></svg>';
    read();
    const s = el.querySelector('svg');
    s.onpointerdown = s.onpointermove = ev => {
      const ms = t0 + (ev.clientX - s.getBoundingClientRect().left - left) / (w - left - 4) * (t1 - t0);
      on = pts.reduce((best, p, i) => p.at <= ms ? i : best, 0);
      read();
    };
    s.onpointerleave = () => { on = -1; read(); };
  });
}

// ── Originals ──────────────────────────────────────────────────────────────

let originals = null;
let originalsBusy = false;
let origLoadedFor = '';
const origTicked = new Set();
const origFailures = new Map(); // id -> result of the last attempt
const origBatchSize = 10;

// refreshOriginalsOffer checks the files again when a run starts or ends, and
// not at each update, because that wakes up the drives.
function refreshOriginalsOffer() {
  if (!latestSnap || (activeTab !== 'live' && activeTab !== 'runs')) return;
  const key = ((latestSnap.runMeta || {}).runId || 0) + ' ' + isBusy();
  if (key === origLoadedFor || originalsBusy) return;
  origLoadedFor = key;
  loadOriginals();
  loadDuplicates();
}

const sumSizes = list => list.reduce((n, x) => n + x.size, 0);
const countAndSize = list => tn('videos', list.length) + (sumSizes(list) ? ', ' + fmtBytes(sumSizes(list)) : '');

function origQualitySummary(list) {
  let html = '';
  [['vmaf', 1], ['ssim', 3]].forEach(([metric, digits]) => {
    const scores = list.filter(x => x.metric === metric).map(x => x.score);
    if (!scores.length) return;
    const low = num(scores.reduce((a, b) => Math.min(a, b)), digits), high = num(scores.reduce((a, b) => Math.max(a, b)), digits);
    html += tag(metric === 'vmaf' ? 'ok' : '', metric.toUpperCase() + ' ' + (low === high ? low : low + ' \u2013 ' + high)) + ' ';
  });
  const unmeasured = list.filter(x => !x.metric).length;
  return html + (unmeasured ? tag('wa', tn('orig_without_score', unmeasured)) : '');
}

function offerHTML(list, run, title) {
  return '<div>' + (title ? '<h2>' + esc(title) + '</h2>' : '') + '<p>' + esc(countAndSize(list) + '. ' + t('orig_offer_text')) + '</p><p style="margin-top:8px">' + origQualitySummary(list) + '</p></div>' +
    '<div class="btn-row"><button class="btn btn-go" data-act="offerAll" data-run="' + run + '">' + esc(t('orig_offer_replace')) + '</button><button class="btn" data-act="offerSee" data-run="' + run + '">' + esc(t('orig_offer_btn')) + '</button>' +
    (title ? '<button class="btn btn-quiet" data-act="offerLater" data-run="' + run + '">' + esc(t('orig_offer_later')) + '</button>' : '') + '</div>';
}

// renderOriginalsOffer proposes the latest finished run that still has originals,
// also days later, until the visitor chooses "Not now".
function renderOriginalsOffer() {
  const current = isBusy() ? (latestSnap.runMeta || {}).runId : 0;
  const finished = originals.items.filter(x => x.run && x.run !== current);
  const run = finished.reduce((n, x) => Math.max(n, x.run), 0);
  const box = $('origOffer');
  box.hidden = isBusy() || run <= Number(localStorage.getItem('origOfferDismissed') || 0);
  if (!box.hidden) put(box, offerHTML(finished.filter(x => x.run === run), run, t('orig_offer_title')));
}

function renderRunOriginals() {
  const box = $('runOriginals');
  if (!box || !originals) return;
  const run = Number($('runDetailPane').dataset.run);
  const list = originals.items.filter(x => x.run === run);
  box.hidden = !list.length;
  put(box, offerHTML(list, run, ''));
}

// openOriginalsOf shows the originals of one run. With all, it selects them and
// asks for the confirmation.
function openOriginalsOf(run, all) {
  ['origDrive', 'origQuality', 'origSearch'].forEach(id => { $(id).value = ''; });
  renderOriginals();
  $('origRun').value = run;
  if (all && !originalsBusy) { origTicked.clear(); originalsShown().forEach(x => origTicked.add(x.id)); }
  renderOriginals();
  location.hash = '#originals';
  if (all) askTrashOriginals();
}

async function loadOriginals() {
  if (originalsBusy) return;
  if (!originals) { $('tab-originals').classList.add('blank'); put($('origBody'), '<p class="empty">' + esc(t('orig_loading')) + '</p>'); }
  try {
    originals = await get('./api/originals');
  } catch (e) {
    if (!originals) { $('tab-originals').classList.add('blank'); failed($('origBody'), e.message, 'retryPage'); } else showToast(e.message);
    return;
  }
  const ids = new Set(originals.items.map(x => x.id));
  [...origTicked].forEach(id => { if (!ids.has(id)) origTicked.delete(id); });
  renderOriginals();
  renderOriginalsOffer();
  renderRunOriginals();
}

function originalsShown() {
  const drive = $('origDrive').value, quality = $('origQuality').value, run = Number($('origRun').value);
  const words = $('origSearch').value.trim().toLowerCase();
  return originals.items.filter(x => (!drive || x.drive === drive) && (!run || x.run === run) &&
    (!quality || (quality === 'measured') === (x.metric !== '')) && (!words || x.path.toLowerCase().includes(words)));
}

function origQuality(x) {
  if (!x.metric) return tag('wa', t('orig_unmeasured'));
  return tag(x.metric === 'vmaf' ? 'ok' : '', x.metric.toUpperCase() + ' ' + num(x.score, x.metric === 'vmaf' ? 1 : 3)) + (x.scoreMin > 0 ? '<span class="orig-dir">min ' + num(x.scoreMin, 1) + '</span>' : '');
}

function fillChoices(list, first, options) {
  const chosen = list.value;
  put(list, [['', first]].concat(options).map(o => '<option value="' + esc(o[0]) + '">' + esc(o[1]) + '</option>').join(''));
  list.value = options.some(o => String(o[0]) === chosen) ? chosen : '';
}

const binOf = drive => originals.bins.find(b => b.drive === drive);
// tooBig tells whether the Recycle Bin has no room for this original alone.
const tooBig = x => { const b = binOf(x.drive); return !x.gone && !!b && b.available && b.room >= 0 && x.size > b.room; };

// binProblems says which bins have no room for the chosen originals, and how to
// make room. Windows would delete for good what does not fit.
function binProblems(list, bins = originals.bins, words = 'orig') {
  return bins.map(b => {
    const need = sumSizes(list.filter(x => x.drive === b.drive && !x.gone));
    if (!need || (b.available && (b.room < 0 || need <= b.room))) return null;
    const fill = text => text.replaceAll('{d}', b.drive).replace('{need}', fmtBytes(need)).replace('{room}', fmtBytes(b.room)).replace('{limit}', fmtBytes(b.limit));
    if (!b.available) return {drive: b.drive, text: fill(t(words + '_bin_missing'))};
    const mb = Math.ceil((b.limit - b.room + need) / 1048576 / 1000) * 1000;
    return {drive: b.drive, text: fill(t(words + '_bin_tight')), how: fill(t(need <= b.limit ? words + '_bin_empty' : 'orig_bin_enlarge')).replace('{mb}', mb)};
  }).filter(Boolean);
}

const binHelp = (list, bins, words) => binProblems(list, bins, words).map(b => '<p>' + esc(b.text) + '</p>' + (b.how ? '<p>' + esc(b.how) + '</p>' : '')).join('');

function renderOriginals() {
  if (!originals) return;
  fillChoices($('origDrive'), t('all_drives'), originals.bins.map(b => [b.drive, b.drive]));
  fillChoices($('origRun'), t('orig_run_all'), [...new Set(originals.items.map(x => x.run))].filter(Boolean).sort((a, b) => b - a).map(id => [id, t('run_word') + ' ' + id]));
  setText($('origBins'), originals.bins.map(b => b.drive + ' ' + (!b.available ? t('orig_bin_none') : b.room < 0 ? t('orig_bin_ok') : t('orig_bin_room').replace('{s}', fmtBytes(b.room)))).join('. '));
  const reasons = Object.keys(originals.hidden).sort((a, b) => originals.hidden[b] - originals.hidden[a]);
  const hidden = reasons.reduce((n, k) => n + originals.hidden[k], 0);
  $('origHidden').hidden = !hidden;
  put($('origHidden'), !hidden ? '' : '<h2>' + esc(tn('orig_hidden', hidden)) + '</h2><ul>' + reasons.map(k => '<li><b>' + num(originals.hidden[k]) + '</b><span>' + esc(t('orig_hidden_' + k)) + '</span></li>').join('') + '</ul>');

  const shown = originalsShown();
  $('tab-originals').classList.toggle('blank', !originals.items.length);
  setText($('origCount'), originals.items.length ? countAndSize(shown) : '');
  lastPut.delete($('origBody'));
  put($('origBody'), shown.map(x => {
    const fail = origFailures.get(x.id);
    return '<label class="tick-row orig"><input type="checkbox" data-id="' + esc(x.id) + '"><div class="orig-text"><b>' + esc(leaf(x.path)) + '</b><span class="orig-dir">' + esc(parentOf(x.path)) + '</span>' +
      '<div class="orig-end"><span>' + (x.gone ? esc(t('orig_gone')) : fmtBytes(x.size)) + ' \u2192 ' + fmtBytes(x.copySize) + '</span>' + origQuality(x) + '</div>' +
      (fail && fail.reason !== 'bin_full' ? '<span class="warn-text">' + esc(fail.text) + '</span>' : tooBig(x) ? '<span class="warn-text">' + esc(t('orig_too_big').replace('{s}', fmtBytes(binOf(x.drive).room))) + '</span>' : '') + '</div></label>';
  }).join('') || '<p class="empty">' + esc(t(originals.items.length ? 'orig_no_match' : 'orig_none')) + '</p>');
  $('origBody').querySelectorAll('input').forEach(b => { b.checked = origTicked.has(b.dataset.id); });
  renderOrigSelection();
}

const tickedOriginals = () => originals ? originals.items.filter(x => origTicked.has(x.id)) : [];

function renderOrigSelection() {
  const list = tickedOriginals();
  $('btnOrigTrash').disabled = originalsBusy || !list.length;
  if (originalsBusy) return;
  const shown = new Set(originalsShown().map(x => x.id)), ticked = list.filter(x => shown.has(x.id)).length;
  const all = $('origAll');
  all.checked = ticked > 0 && ticked === shown.size;
  all.indeterminate = ticked > 0 && ticked < shown.size;
  all.disabled = !shown.size;
  setText($('origAllText'), t('orig_tick'));
  const outside = list.length - ticked, unmeasured = list.filter(x => !x.metric).length;
  const tight = binProblems(list).map(b => b.drive).join(', ');
  const notes = [tight && t('orig_bin_short').replace('{d}', tight), unmeasured && tn('orig_without_score', unmeasured), outside && tn('orig_outside', outside)].filter(Boolean).join(', ');
  put($('origSelection'), list.length ? esc(countAndSize(list)) + (notes ? '<small>' + esc(notes) + '</small>' : '') : esc(t('orig_pick')));
}

function askTrashOriginals() {
  const list = tickedOriginals();
  if (!list.length || originalsBusy) return;
  const gone = list.filter(x => x.gone).length, unmeasured = list.filter(x => !x.metric).length;
  setText($('origAskCount'), countAndSize(list) + (gone ? '. ' + tn('orig_ask_gone', gone) : ''));
  $('btnOrigBinOnly').hidden = gone === list.length;
  const measured = list.length - unmeasured;
  $('btnOrigMeasured').hidden = !unmeasured || !measured;
  setText($('btnOrigMeasured'), tn('orig_btn_measured', measured));
  setText($('btnOrigReplace'), t(unmeasured && measured ? 'orig_btn_every' : 'orig_btn').replace('{n}', num(list.length)));
  $('btnOrigReplace').classList.toggle('btn-go', !unmeasured || !measured);
  setText($('origAskUnmeasured'), unmeasured ? tn('orig_ask_unmeasured', unmeasured) : '');
  put($('origAskRoom'), binHelp(list));
  openSheet($('origModal'));
}

// followMove shows one bar for all the videos, by the size of their new files.
// It moves when a video is done and, between two drives, with the data copied.
function followMove(ids, batch) {
  const items = ids.map(id => originals.items.find(x => x.id === id));
  const sizeOf = list => list.reduce((n, x) => n + x.copySize, 0);
  const total = sizeOf(items) || 1, bar = $('origMove').querySelector('[role="progressbar"]');
  let at = 0, timer = 0;
  const draw = p => {
    const now = items[at], copying = p && p.id === now.id && p.size;
    const pct = Math.floor((sizeOf(items.slice(0, at)) + (copying ? p.copied : 0)) * 100 / total);
    $('origMoveBar').style.clipPath = 'inset(0 ' + (100 - pct) + '% 0 0)';
    bar.setAttribute('aria-valuenow', pct);
    setText($('origMoveText'), copying ? t('orig_copying').replace('{d}', now.drive).replace('{done}', fmtBytes(p.copied)).replace('{size}', fmtBytes(p.size)) : t(batch > 1 ? 'orig_binning' : 'orig_checking'));
  };
  const poll = async () => {
    const was = at;
    try {
      const r = await fetch('./api/originals/progress');
      const p = r.ok && await r.json();
      if (timer && was === at) draw(p);
    } catch (e) { /* the move itself reports a lost connection */ }
    if (timer) timer = setTimeout(poll, 500);
  };
  const show = on => {
    $('tab-originals').classList.toggle('moving', on);
    $('origMove').hidden = !on;
    $('btnOrigTrash').hidden = on;
  };
  return {
    start(i) {
      at = i;
      setText($('origSelection'), t('orig_moving').replace('{n}', num(i + 1)).replace('{total}', num(ids.length)).replace('{name}', leaf(items[i].path)));
      draw(null);
      show(true);
      if (!timer) timer = setTimeout(poll, 300);
    },
    end() { clearTimeout(timer); timer = 0; show(false); },
  };
}

// trashOriginals sends the ticked originals to the Recycle Bin. With replace,
// the new files also take their places.
async function trashOriginals(replace) {
  if (originalsBusy) return;
  const ids = tickedOriginals().filter(x => replace || !x.gone).map(x => x.id);
  const batch = replace ? 1 : origBatchSize; // a copy to another drive takes minutes
  originalsBusy = true;
  origFailures.clear();
  renderOrigSelection();
  const names = new Map(tickedOriginals().map(x => [x.id, leaf(x.path)]));
  let moved = 0, failed = 0, problem = '', needPIN = false;
  const progress = followMove(ids, batch);
  try {
    for (let i = 0; i < ids.length; i += batch) {
      progress.start(i);
      const r = await fetch('./api/originals/trash', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: ids.slice(i, i + batch), replace})});
      if (r.status === 401) { needPIN = true; break; }
      const d = await r.json();
      if (!r.ok) { problem = d.error; break; }
      d.results.forEach(res => {
        origTicked.delete(res.id);
        if (res.reason) { failed++; origFailures.set(res.id, res); } else moved++;
      });
    }
  } catch (e) {
    problem = t('orig_lost');
  }
  progress.end();
  originalsBusy = false;
  if (needPIN) {
    renderOrigSelection();
    askPIN(() => trashOriginals(replace), true);
    return;
  }
  await loadOriginals();
  if (!problem && !failed) { put($('origReport'), ''); showToast(tn('orig_moved', moved)); return; }
  // The reason is under each video. Those that left the list have it here.
  const listed = new Set(originalsShown().map(x => x.id));
  const full = [...origFailures.values()].filter(f => f.reason === 'bin_full').map(f => originals.items.find(x => x.id === f.id)).filter(Boolean);
  const others = [...origFailures.values()].filter(f => !listed.has(f.id));
  put($('origReport'), '<h2>' + esc((moved ? tn('orig_moved', moved) + ', ' : '') + tn('orig_not_moved', ids.length - moved)) + '</h2>' +
    (problem ? '<p>' + esc(problem) + '</p>' : '') + binHelp(full) + (failed > others.length + full.length ? '<p>' + esc(t('orig_why_below')) + '</p>' : '') +
    others.map(f => '<p><b>' + esc(names.get(f.id) || '') + '</b><br>' + esc(f.text) + '</p>').join(''));
  $('origReport').scrollIntoView({block: 'nearest'});
}

// The Recycle Bin may have been emptied or enlarged meanwhile.
window.addEventListener('focus', () => { if (activeTab === 'originals' && originals && originals.items.some(tooBig)) loadOriginals(); });

// ── Duplicates: videos with the same content as another one, which stays ────

let duplicates = null;
let dupStop = null; // ends the removal in progress
const dupTicked = new Set();
const dupFailures = new Map(); // id -> text of the last attempt

async function loadDuplicates() {
  if (dupStop) return;
  const page = $('tab-duplicates');
  if (!duplicates) { page.classList.add('blank'); put($('dupBody'), '<p class="empty">' + esc(t('orig_loading')) + '</p>'); }
  try {
    duplicates = await get('./api/duplicates');
  } catch (e) {
    if (!duplicates) failed($('dupBody'), e.message, 'retryPage'); else if (activeTab === 'duplicates') showToast(e.message);
    return;
  }
  const ids = new Set(duplicates.items.map(x => x.id));
  [...dupTicked].forEach(id => { if (!ids.has(id)) dupTicked.delete(id); });
  renderDuplicates();
}

const tickedDuplicates = () => duplicates ? duplicates.items.filter(x => dupTicked.has(x.id)) : [];

function dupOfferHTML(list, run) {
  return '<div><h2>' + esc(t('dup_offer_title')) + '</h2><p>' + esc(countAndSize(list) + '. ' + t('dup_offer_text')) + '</p></div>' +
    '<div class="btn-row"><button class="btn btn-go" data-act="dupSee">' + esc(t('orig_offer_btn')) + '</button>' +
    (run ? '<button class="btn btn-quiet" data-act="dupLater" data-run="' + run + '">' + esc(t('orig_offer_later')) + '</button>' : '') + '</div>';
}

function renderDuplicates() {
  const all = duplicates.items, run = all.reduce((n, x) => Math.max(n, x.run), 0);
  $('origDup').hidden = !all.length;
  if (all.length) put($('origDup'), dupOfferHTML(all, 0));
  $('dupOffer').hidden = !all.length || isBusy() || run <= Number(localStorage.getItem('dupOfferDismissed') || 0);
  if (!$('dupOffer').hidden) put($('dupOffer'), dupOfferHTML(all.filter(x => x.run === run), run));

  $('tab-duplicates').classList.toggle('blank', !all.length);
  setText($('dupCount'), all.length ? countAndSize(all) : '');
  setText($('dupHidden'), ['offline', 'replaced'].filter(k => duplicates.hidden[k]).map(k => tn('dup_hidden_' + k, duplicates.hidden[k])).join(' '));
  const groups = [];
  all.forEach(x => {
    const last = groups[groups.length - 1];
    if (last && last[0].kept === x.kept) last.push(x); else groups.push([x]);
  });
  const file = path => '<b>' + esc(leaf(path)) + '</b><span class="orig-dir">' + esc(parentOf(path)) + '</span>';
  lastPut.delete($('dupBody'));
  put($('dupBody'), groups.map(g => '<div class="dup"><div class="dup-kept"><span>' + esc(t('dup_stays')) + '</span>' + file(g[0].kept) + '</div>' +
    g.map(x => '<label class="tick-row orig"><input type="checkbox" data-id="' + esc(x.id) + '"><div class="orig-text">' + file(x.path) + '<div class="orig-end"><span>' + fmtBytes(x.size) + '</span></div>' +
      (dupFailures.has(x.id) ? '<span class="warn-text">' + esc(dupFailures.get(x.id)) + '</span>' : '') + '</div></label>').join('') + '</div>').join('') || '<p class="empty">' + esc(t('dup_none')) + '</p>');
  $('dupBody').querySelectorAll('input').forEach(b => { b.checked = dupTicked.has(b.dataset.id); });
  renderDupSelection();
}

function renderDupSelection() {
  const list = tickedDuplicates();
  $('btnDupTrash').disabled = !list.length;
  $('dupAll').checked = list.length > 0 && list.length === duplicates.items.length;
  $('dupAll').indeterminate = list.length > 0 && list.length < duplicates.items.length;
  if (dupStop) return;
  const tight = binProblems(list, duplicates.bins, 'dup').map(b => b.drive).join(', ');
  put($('dupSelection'), list.length ? esc(countAndSize(list)) + (tight ? '<small>' + esc(t('orig_bin_short').replace('{d}', tight)) + '</small>' : '') : esc(t('orig_pick')));
}

function askDuplicates() {
  const list = tickedDuplicates();
  if (!list.length || dupStop) return;
  setText($('dupAskCount'), countAndSize(list));
  put($('dupAskRoom'), binHelp(list, duplicates.bins, 'dup'));
  openSheet($('dupModal'));
}

// trashDuplicates sends one video per request, so that the bar follows the
// comparison of each and "Stop" ends it there.
async function trashDuplicates() {
  const list = tickedDuplicates();
  if (!list.length || dupStop) return;
  const stop = dupStop = new AbortController();
  const total = sumSizes(list) || 1, bar = $('dupMove').querySelector('[role="progressbar"]');
  let at = 0, moved = 0, timer = 0, problem = '', needPIN = false;
  const names = new Map(list.map(x => [x.id, leaf(x.path)]));
  const show = on => {
    $('tab-duplicates').classList.toggle('moving', on);
    $('dupMove').hidden = $('btnDupStop').hidden = !on;
    $('btnDupTrash').hidden = on;
  };
  const draw = read => {
    const pct = Math.floor((sumSizes(list.slice(0, at)) + read) * 100 / total);
    $('dupMoveBar').style.clipPath = 'inset(0 ' + (100 - pct) + '% 0 0)';
    bar.setAttribute('aria-valuenow', pct);
    setText($('dupMoveText'), t('dup_comparing').replace('{done}', fmtBytes(read)).replace('{size}', fmtBytes(list[at].size)));
  };
  const poll = async () => {
    const was = at;
    try {
      const r = await fetch('./api/originals/progress');
      const p = r.ok && await r.json();
      if (dupStop === stop && was === at && p && p.id === list[at].id) draw(p.copied);
    } catch (e) { /* the removal itself reports a lost connection */ }
    if (dupStop === stop) timer = setTimeout(poll, 500);
  };
  dupFailures.clear();
  show(true);
  timer = setTimeout(poll, 300);
  try {
    for (; at < list.length && !stop.signal.aborted; at++) {
      setText($('dupSelection'), t('orig_moving').replace('{n}', num(at + 1)).replace('{total}', num(list.length)).replace('{name}', () => leaf(list[at].path)));
      draw(0);
      const r = await fetch('./api/duplicates/trash', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({ids: [list[at].id]}), signal: stop.signal});
      if (r.status === 401) { needPIN = true; break; }
      const d = await r.json();
      if (!r.ok) { problem = d.error; break; }
      d.results.forEach(res => {
        dupTicked.delete(res.id);
        if (res.reason) dupFailures.set(res.id, res.text); else moved++;
      });
    }
  } catch (e) {
    problem = stop.signal.aborted ? t('dup_stopped') : t('dup_lost');
  }
  clearTimeout(timer);
  dupStop = null;
  show(false);
  if (needPIN) {
    renderDupSelection();
    askPIN(trashDuplicates, true);
    return;
  }
  await loadDuplicates();
  put($('dupReport'), '');
  if (!problem && !dupFailures.size) { showToast(tn('dup_moved', moved)); return; }
  const listed = new Set(duplicates.items.map(x => x.id));
  const gone = [...dupFailures].filter(([id]) => !listed.has(id));
  put($('dupReport'), '<h2>' + esc((moved ? tn('dup_moved', moved) + ', ' : '') + tn('orig_not_moved', list.length - moved)) + '</h2>' + (problem ? '<p>' + esc(problem) + '</p>' : '') +
    (dupFailures.size > gone.length ? '<p>' + esc(t('orig_why_below')) + '</p>' : '') + gone.map(([id, text]) => '<p><b>' + esc(names.get(id)) + '</b><br>' + esc(text) + '</p>').join(''));
  $('dupReport').scrollIntoView({block: 'nearest'});
}

// ── Settings ───────────────────────────────────────────────────────────────

let configDirty = false;

function setDirty(on) {
  configDirty = on;
  $('saveBar').hidden = !on;
  document.body.classList.toggle('dirty', on);
}

// Settings with a field of the same type: id of the field, name in the server.
const configFields = {
  defEncoder: 'videoEncoder', defPreset: 'qualityPreset', defFilmGrain: 'av1FilmGrain', defJobs: 'maxParallelJobs', defTargetVmaf: 'targetVmaf', defMinVmaf: 'minVmaf',
  defVerifyQuality: 'verifyQuality', defDisableHwDecode: 'disableHwDecode', defPartialHash: 'usePartialHash', defExpressSetup: 'expressSetup', defOutputDrive: 'defaultOutputDrive',
  defBypass: 'bypassByDefault', defForceHevc: 'forceHevcByDefault', defForceAv1: 'forceAv1ByDefault', defActivityMode: 'activityMode', defIdleMinutes: 'idleMinutes',
  defWebEnabled: 'webEnabled', defWebListenAddr: 'webListenAddr', defNoPinTailscale: 'noPinTailscale', defNoPinLocal: 'noPinLocal', defNotifyEnabled: 'notifyEnabled', defNotifyTopic: 'notifyTopic'
};
const configDefaults = {videoEncoder: 'auto', qualityPreset: 'balanced', av1FilmGrain: 0, maxParallelJobs: 1, targetVmaf: 95, minVmaf: 92, activityMode: 'eco', idleMinutes: 3, webListenAddr: '127.0.0.1:8300'};

async function loadConfig() {
  try {
    const [c, found] = await Promise.all([get('./api/config'), get('./api/fs/drives')]);
    drives = found;
    fillDrives($('defOutputDrive'), [['', t('opt_ask_tui')], ['same', t('opt_same_drive')]], c.defaultOutputDrive || '');
    Object.entries(configFields).forEach(([id, name]) => {
      const el = $(id);
      if (el.type === 'checkbox') el.checked = !!c[name]; else if (id !== 'defOutputDrive') el.value = c[name] || (configDefaults[name] ?? '');
    });
    $('defNewAuthToken').value = '';
    $('defClearAuthToken').checked = false;
    setText($('notifyServer'), c.notifyServer);
    hasPIN = c.hasAuthToken;
    renderClearPIN();
    renderReach();
    onNotifyChange();
    setDirty(false);
  } catch (e) { showToast(e.message); }
}

// The address says who can open the page: this PC only, or its network too.
function renderReach() {
  const host = $('defWebListenAddr').value.replace(/:\d*$/, '');
  check('[data-act="reach"]', b => b.dataset.host === (/^(127\.|localhost|\[::1\])/.test(host) ? '127.0.0.1' : host === '' || host === '0.0.0.0' || host === '[::]' ? '0.0.0.0' : host));
}

function renderClearPIN() {
  const on = $('defClearAuthToken').checked;
  $('btnClearPIN').hidden = !hasPIN;
  setText($('btnClearPIN'), t(on ? 'cfg_keep_pin' : 'cfg_clear_pin'));
  setText($('defAuthStatus'), t(on ? 'pin_goes' : hasPIN ? 'pin_set' : 'pin_none'));
}

async function saveConfig() {
  const body = {newAuthToken: $('defNewAuthToken').value, clearAuthToken: $('defClearAuthToken').checked};
  Object.entries(configFields).forEach(([id, name]) => {
    const el = $(id);
    body[name] = el.type === 'checkbox' ? el.checked : el.type === 'number' ? parseFloat(el.value) || configDefaults[name] : el.value.trim();
  });
  body.idleMinutes = Math.max(1, Math.min(120, Math.round(body.idleMinutes)));
  const d = await send('./api/config', body);
  if (!d) return false;
  $('cfgRestartBanner').hidden = !d.restartRequired;
  if (d.restartRequired) scrollTo({top: 0, behavior: 'smooth'});
  launchReady = false; // the new run starts from these settings
  await loadConfig();
  showToast(t('cfg_saved'));
  return true;
}

// newNotifyTopic returns a channel name that nobody can guess.
function newNotifyTopic() {
  const abc = 'abcdefghijkmnpqrstuvwxyz23456789'; // 32 characters
  return 'reforge-' + Array.from(crypto.getRandomValues(new Uint8Array(20)), b => abc[b % 32]).join('');
}

function onNotifyChange() {
  const on = $('defNotifyEnabled').checked, topic = $('defNotifyTopic');
  if (on && !topic.value && document.activeElement !== topic) topic.value = newNotifyTopic();
  $('notifyDetails').hidden = !on;
  const server = $('notifyServer').textContent, link = $('notifyOpen');
  link.hidden = !/Android/i.test(navigator.userAgent); // only the Android app opens ntfy:// links
  link.href = 'ntfy://' + server.replace(/^https?:\/\//, '') + '/' + encodeURIComponent(topic.value.trim()) + '?display=Reforge' + (server.startsWith('http://') ? '&secure=false' : '');
}

async function testNotification() {
  $('btnNotifyTest').disabled = true;
  if (await send('./api/notify/test', {topic: $('defNotifyTopic').value})) showToast(t(configDirty ? 'ntf_test_ok_save' : 'ntf_test_ok'));
  $('btnNotifyTest').disabled = false;
}

let lastAdvisorReport = null;

async function runAdvisor() {
  const btn = $('btnRunAdvisor'), box = $('advisorResultBox');
  btn.disabled = true;
  put(box, '<p class="hint" role="status">' + esc(t('adv_running')) + '</p>');
  try {
    const r = await apiFetch('./api/advisor/run', {method: 'POST'});
    const d = await r.json();
    if (!r.ok) throw new Error(d.error || '');
    lastAdvisorReport = d;
    renderAdvisorReport();
  } catch (e) {
    put(box, '<p class="bad">' + esc(t('adv_failed') + ' ' + e.message) + '</p>');
  }
  btn.disabled = false;
}

function renderAdvisorReport() {
  const d = lastAdvisorReport;
  put($('advisorResultBox'), (d.recommendations || []).map((rec, i) => '<div class="advice"><b>' + esc(rec.title) + '</b><p>' + esc(rec.subtitle) + '</p><p>' + esc(rec.summary) + '</p>' +
      '<button class="btn btn-go" data-act="advice" data-id="' + i + '">' + esc(t('adv_apply')) + '</button></div>').join('') +
    (d.results || []).map(res => '<div class="bench"><b>' + esc(res.encoder || res.label) + '</b> ' + tag('', res.kind || '') + '<br>' + (res.error ? '<span class="bad">' + esc(res.error) + '</span>' :
      '<span>' + esc([num(res.fps) + ' fps', fmtBytes(res.outputBytes) + (res.sizeVsHevcPct ? ' (' + (res.sizeVsHevcPct > 0 ? '+' : '\u2212') + num(Math.abs(res.sizeVsHevcPct)) + ' % / H.265)' : ''),
        res.vmaf > 0 ? 'VMAF ' + num(res.vmaf, 1) : '', tn('jobs_at_once', res.parallelJobs || 1) + (res.parallelJobs > 1 && res.parallelFps > 0 ? ' (' + num(res.parallelFps) + ' fps)' : '')].filter(Boolean).join(', ')) + '</span>') + '</div>').join(''));
}

function applyAdvice(i) {
  const rec = lastAdvisorReport.recommendations[i];
  $('defEncoder').value = rec.encoder;
  $('defPreset').value = rec.qualityPreset;
  $('defTargetVmaf').value = rec.targetVmaf;
  $('defMinVmaf').value = rec.minVmaf;
  $('defFilmGrain').value = rec.filmGrain;
  $('defJobs').value = rec.parallelJobs;
  $('defVerifyQuality').checked = true;
  saveConfig();
}

// ── Touch, mouse and keyboard ──────────────────────────────────────────────

const actions = {
  pause: () => control('toggle_pause'),
  stopSheet: () => {
    setText($('stopAfterText'), tn('btn_stop_after', (latestSnap.jobs || []).length));
    $('btnStopAfter').hidden = latestSnap.state === 'stopping_after_current' || !(latestSnap.jobs || []).length;
    openSheet($('stopSheet'));
  },
  stopAfter: () => { $('stopSheet').close(); control('stop_after_current'); },
  closeSheet: el => el.closest('dialog').close(),
  closeLogin,
  undo: () => { const a = undoAction; undoAction = null; if (a) a.undo(); hideToast(); },
  activity: el => applyActivity(el.dataset.mode),
  openFolders: () => setQueueView('open'),
  closeFolders: () => setQueueView('closed'),
  removeFile: el => removeFromQueue(hiddenFiles, Number(el.dataset.id), {fileNum: Number(el.dataset.id)}, t('queue_removed_file')),
  removeFolder: el => removeFromQueue(hiddenFolders, el.dataset.folder, {folder: el.dataset.folder}, t('queue_removed_folder')),
  removeBatch: el => removeFromQueue(hiddenBatches, Number(el.dataset.id), {id: Number(el.dataset.id)}, t('queue_removed_batch')),
  browse: el => browsePath(el.dataset.path),
  browseUp: () => browsePath(dirListing.parent),
  addOpen: () => { if (dirListing) togglePath(dirListing.path); },
  togglePath: el => togglePath(el.dataset.path),
  codec: el => {
    if (encoderFamily($('cfgEncoder').value) !== el.dataset.codec) $('cfgEncoder').value = el.dataset.codec === 'av1' ? 'auto_av1' : 'auto_hevc';
    renderLaunchChoices();
  },
  preset: el => { launchPreset = el.dataset.preset; renderLaunchChoices(); },
  startRun,
  foldMenu,
  statsDrive: el => { statsDrive = el.dataset.drive; check('[data-act="statsDrive"]', b => b === el); loadDashboard(); },
  range: el => setRange(Number(el.dataset.days)),
  moreRecent: () => { recentShown += 20; renderDashboard(); },
  offerAll: el => openOriginalsOf(el.dataset.run, true),
  offerSee: el => openOriginalsOf(el.dataset.run, false),
  offerLater: el => { localStorage.setItem('origOfferDismissed', el.dataset.run); $('origOffer').hidden = true; },
  askTrash: askTrashOriginals,
  dupSee: () => { location.hash = '#duplicates'; },
  dupLater: el => { localStorage.setItem('dupOfferDismissed', el.dataset.run); $('dupOffer').hidden = true; },
  askDuplicates,
  trashDuplicates: () => { $('dupModal').close(); trashDuplicates(); },
  stopDuplicates: () => { if (dupStop) dupStop.abort(); },
  replaceMeasured: () => {
    tickedOriginals().filter(x => !x.metric).forEach(x => origTicked.delete(x.id));
    renderOriginals();
    $('origModal').close();
    trashOriginals(true);
  },
  replaceOriginals: () => { $('origModal').close(); trashOriginals(true); },
  binOriginals: () => { $('origModal').close(); trashOriginals(false); },
  lang: el => setLang(el.dataset.lang),
  theme: el => setTheme(el.dataset.themeChoice),
  reach: el => {
    const port = ($('defWebListenAddr').value.match(/:(\d+)$/) || ['', '8300'])[1];
    $('defWebListenAddr').value = el.dataset.host + ':' + port;
    renderReach();
    setDirty(true);
  },
  clearPIN: () => { $('defClearAuthToken').checked = !$('defClearAuthToken').checked; renderClearPIN(); setDirty(true); },
  jump: el => $(el.dataset.to).scrollIntoView({behavior: 'smooth'}),
  fullSpeed: () => applyActivity('off'),
  again: el => { if (!isPicked(el.dataset.path)) togglePath(el.dataset.path); location.hash = '#launch'; },
  openBrowser: () => openSheet($('browser')),
  closeBrowser: () => $('browser').close(),
  retryLaunch: initLaunch,
  retryPage: () => loadPage(activeTab),
  advisor: runAdvisor,
  advice: el => applyAdvice(el.dataset.id),
  notifyTest: testNotification,
  saveConfig,
  discardConfig: loadConfig
};

document.addEventListener('click', ev => {
  const el = ev.target.closest('[data-act]');
  if (!el || el.disabled) return;
  if (el.closest('summary')) ev.preventDefault(); // the button, not the folder around it
  actions[el.dataset.act](el);
});

// Arrow keys move inside a group of choices, as in any radio group.
document.addEventListener('keydown', ev => {
  const group = ev.target.closest('[role="radiogroup"]');
  const by = {ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1}[ev.key];
  if (!group || !by) return;
  ev.preventDefault();
  const all = [...group.querySelectorAll('[role="radio"]')];
  const next = all[(all.indexOf(ev.target) + by + all.length) % all.length];
  next.focus();
  next.click();
});

// A number gets a - and a + that a thumb can hit, and that repeat when held.
document.querySelectorAll('input[type="number"]').forEach(input => {
  const box = document.createElement('div');
  box.className = 'stepper';
  input.replaceWith(box);
  const button = by => {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'icon-btn';
    b.dataset.step = by;
    b.innerHTML = icon(by < 0 ? 'minus' : 'plus');
    return b;
  };
  input.inputMode = 'decimal';
  box.append(button(-1), input, button(1));
});
let repeatTimer = 0;
function step(b) {
  const input = b.parentElement.querySelector('input'), was = input.value;
  const by = Number(b.dataset.step) * (Number(input.step) || 1);
  input.value = Math.max(Number(input.min), Math.min(Number(input.max), (Number(input.value) || 0) + by));
  if (input.value !== was) input.dispatchEvent(new Event('change', {bubbles: true}));
}
// The step happens when the finger leaves, so that scrolling the page with a
// finger that landed on a button changes nothing.
let stepPress = null;
document.addEventListener('pointerdown', ev => {
  const b = ev.target.closest('[data-step]');
  if (!b || ev.button) return;
  stepPress = {b, x: ev.clientX, y: ev.clientY, held: false};
  const again = wait => { repeatTimer = setTimeout(() => { stepPress.held = true; step(b); again(90); }, wait); };
  again(450);
});
function endStep() { clearTimeout(repeatTimer); stepPress = null; }
document.addEventListener('pointermove', ev => {
  if (stepPress && Math.hypot(ev.clientX - stepPress.x, ev.clientY - stepPress.y) > 8) endStep();
});
document.addEventListener('pointerup', () => {
  if (stepPress && !stepPress.held) step(stepPress.b);
  endStep();
});
['pointercancel', 'blur', 'scroll'].forEach(type => window.addEventListener(type, endStep, true));
document.addEventListener('click', ev => {
  const b = ev.target.closest('[data-step]');
  if (b && ev.detail === 0) step(b); // the keyboard has no pointerdown
});

// Stopping at once takes a long press, so that a pocket cannot do it. The
// keyboard and screen readers only need to activate the button.
const holds = {stopNow: () => { $('stopSheet').close(); control('stop_now'); }};
let holdTimer = 0, holdStart = 0;
document.addEventListener('pointerdown', ev => {
  const el = ev.target.closest('[data-hold]');
  if (!el || ev.button) return;
  holdStart = Date.now();
  el.classList.remove('shake');
  el.classList.add('holding');
  holdTimer = setTimeout(() => {
    if (navigator.vibrate) navigator.vibrate(30);
    el.classList.remove('holding');
    holds[el.dataset.hold]();
  }, 900);
});
['pointerup', 'pointercancel', 'pointerleave'].forEach(type => document.addEventListener(type, ev => {
  if (type === 'pointerleave' && !(ev.target.dataset && ev.target.dataset.hold)) return;
  clearTimeout(holdTimer);
  document.querySelectorAll('.holding').forEach(el => {
    el.classList.remove('holding');
    if (type !== 'pointerup' || Date.now() - holdStart > 900) return;
    el.classList.add('shake');
    setText(el.querySelector('b'), t('hold_longer'));
    setTimeout(() => setText(el.querySelector('b'), t('btn_stop_now')), 2500);
  });
}, true));
document.addEventListener('click', ev => {
  const el = ev.target.closest('[data-hold]');
  if (el && ev.detail === 0) holds[el.dataset.hold]();
});
document.addEventListener('contextmenu', ev => { if (ev.target.closest('[data-hold], [data-step]')) ev.preventDefault(); });

// A finger can push a waiting file out of the queue.
let swipe = null;
document.addEventListener('pointerdown', ev => {
  const row = ev.pointerType === 'mouse' ? null : ev.target.closest('[data-swipe]');
  swipe = row ? {row, x: ev.clientX, dx: 0} : null;
});
document.addEventListener('pointermove', ev => {
  if (!swipe) return;
  swipe.dx = Math.min(0, ev.clientX - swipe.x);
  if (swipe.dx > -8) return;
  swipe.row.classList.add('dragging');
  swipe.row.style.transform = 'translateX(' + swipe.dx + 'px)';
});
['pointerup', 'pointercancel'].forEach(type => document.addEventListener(type, () => {
  if (!swipe) return;
  const {row, dx} = swipe;
  swipe = null;
  row.classList.remove('dragging');
  row.style.transform = '';
  if (type === 'pointerup' && dx < -110) row.querySelector('[data-act]').click();
}));

// A sheet closes when it is pulled down, or when the page behind it is pressed.
document.querySelectorAll('.sheet').forEach(sheet => {
  const locked = () => isLocked(sheet);
  let from = null, dy = 0;
  sheet.addEventListener('touchstart', ev => { from = sheet.scrollTop <= 0 && innerWidth < 700 && !ev.target.closest('[data-hold]') ? ev.touches[0].clientY : null; dy = 0; }, {passive: true});
  sheet.addEventListener('touchmove', ev => {
    if (from === null) return;
    dy = Math.max(0, ev.touches[0].clientY - from);
    sheet.classList.toggle('dragging', dy > 0);
    sheet.style.setProperty('--drag', dy + 'px');
  }, {passive: true});
  sheet.addEventListener('touchend', () => {
    sheet.classList.remove('dragging');
    sheet.style.removeProperty('--drag');
    if (dy > 90 && !locked()) sheet.close();
    from = null;
    dy = 0;
  });
  sheet.addEventListener('click', ev => {
    const r = sheet.getBoundingClientRect();
    if (ev.target === sheet && ev.detail && (ev.clientY < r.top || ev.clientY > r.bottom || ev.clientX < r.left || ev.clientX > r.right) && !locked()) sheet.close();
  });
  sheet.addEventListener('cancel', ev => { if (locked()) ev.preventDefault(); });
});

// The bar at the bottom must never cover the field being typed in. The
// scroll-padding of the page leaves room for it.
['focusin', 'input'].forEach(type => document.querySelector('main').addEventListener(type, ev => {
  if (ev.target.matches('input:not([type="checkbox"]), textarea')) ev.target.scrollIntoView({block: 'nearest'});
}));

$('authForm').addEventListener('submit', submitLogin);
$('manualPathForm').addEventListener('submit', ev => {
  ev.preventDefault();
  const p = $('manualPathInput').value.trim();
  if (p && !isPicked(p)) togglePath(p);
  $('manualPathInput').value = '';
});
$('defWebListenAddr').addEventListener('input', renderReach);
$('configForm').addEventListener('submit', ev => { ev.preventDefault(); saveConfig(); });
['input', 'change'].forEach(type => $('configForm').addEventListener(type, () => setDirty(true)));
['input', 'change'].forEach(type => ['defNotifyEnabled', 'defNotifyTopic'].forEach(id => $(id).addEventListener(type, onNotifyChange)));
$('actIdle').addEventListener('change', () => { clearTimeout(idleTimer); idleTimer = setTimeout(() => applyActivity(''), 600); });
$('cfgEncoder').addEventListener('change', renderLaunchChoices);
$('cfgDryRun').addEventListener('change', renderLaunchChoices);
$('cfgRetryRejected').addEventListener('change', onRetryRejected);
['tlFrom', 'tlTo'].forEach(id => $(id).addEventListener('change', () => renderTimeline(-1)));
['origRun', 'origDrive', 'origQuality'].forEach(id => $(id).addEventListener('change', renderOriginals));
$('origSearch').addEventListener('input', renderOriginals);
$('origAll').addEventListener('change', () => {
  if (!originals || originalsBusy) return;
  const on = $('origAll').checked;
  if (on) originalsShown().forEach(x => origTicked.add(x.id)); else origTicked.clear();
  renderOriginals();
});
$('dupAll').addEventListener('change', () => {
  if (!duplicates || dupStop) return;
  dupTicked.clear();
  if ($('dupAll').checked) duplicates.items.forEach(x => dupTicked.add(x.id));
  renderDuplicates();
});
$('dupBody').addEventListener('change', ev => {
  if (ev.target.checked) dupTicked.add(ev.target.dataset.id); else dupTicked.delete(ev.target.dataset.id);
  renderDupSelection();
});
$('origBody').addEventListener('change', ev => {
  if (ev.target.checked) origTicked.add(ev.target.dataset.id); else origTicked.delete(ev.target.dataset.id);
  renderOrigSelection();
});
window.addEventListener('beforeunload', ev => { if (configDirty) ev.preventDefault(); });

async function start() {
  applyI18n();
  showTheme();
  showMenu();
  showPage();
  try {
    const d = await (await fetch('./api/auth/check')).json();
    if (d.authRequired && !d.authenticated) { askPIN(null, false); return; }
  } catch (e) { /* the connection below keeps trying */ }
  bootRealtime();
}
start();
