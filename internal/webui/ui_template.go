package webui

const webUIHTML = `<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Reforge — Remote Control & Telemetry</title>
<script src="https://cdn.jsdelivr.net/npm/echarts@5/dist/echarts.min.js" defer></script>
<style>
:root {
  --bg: #0b0e17;
  --surface: #131826;
  --surface2: #1b2236;
  --border: #28324e;
  --text: #e5e7eb;
  --muted: #8b95b0;
  --accent: #7c3aed;
  --accent-light: #a78bfa;
  --ok: #22c55e;
  --warn: #f59e0b;
  --err: #ef4444;
  --info: #38bdf8;
}
* { box-sizing: border-box; margin: 0; padding: 0; }
body {
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Inter, sans-serif;
  background: var(--bg);
  color: var(--text);
  min-height: 100vh;
  line-height: 1.45;
}
button, select, input {
  font-family: inherit;
  font-size: 0.9rem;
  color: var(--text);
}
.topbar {
  position: sticky;
  top: 0;
  z-index: 50;
  background: rgba(19, 24, 38, 0.95);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid var(--border);
  padding: 0.75rem 1.25rem;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
}
.brand {
  display: flex;
  align-items: center;
  gap: 0.65rem;
}
.brand h1 {
  font-size: 1.2rem;
  font-weight: 700;
  background: linear-gradient(135deg, #a78bfa, #38bdf8);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
}
.ver {
  font-size: 0.75rem;
  color: var(--muted);
  background: var(--surface2);
  padding: 0.15rem 0.5rem;
  border-radius: 999px;
  border: 1px solid var(--border);
}
.status-cluster {
  display: flex;
  align-items: center;
  gap: 0.65rem;
  flex-wrap: wrap;
}
.pill {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  font-size: 0.78rem;
  font-weight: 600;
  padding: 0.25rem 0.65rem;
  border-radius: 999px;
  text-transform: uppercase;
  letter-spacing: 0.04em;
}
.pill-idle { background: rgba(139,149,176,0.16); color: var(--muted); }
.pill-running { background: rgba(34,197,94,0.16); color: var(--ok); }
.pill-paused { background: rgba(245,158,11,0.18); color: var(--warn); }
.pill-stopping { background: rgba(239,68,68,0.18); color: var(--err); }
.pill-completed { background: rgba(56,189,248,0.16); color: var(--info); }
.dot { width: 8px; height: 8px; border-radius: 50%; background: currentColor; }
.dot-pulse { animation: pulse 1.4s infinite; }
@keyframes pulse { 0%,100% { opacity: 1; } 50% { opacity: 0.35; } }
.timer-badge {
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 0.85rem;
  color: var(--accent-light);
  background: var(--surface2);
  padding: 0.25rem 0.65rem;
  border-radius: 6px;
  border: 1px solid var(--border);
}
.tabs {
  display: flex;
  gap: 0.35rem;
  padding: 0.6rem 1.25rem;
  background: var(--surface);
  border-bottom: 1px solid var(--border);
  overflow-x: auto;
}
.tab-btn {
  background: transparent;
  border: 1px solid transparent;
  color: var(--muted);
  padding: 0.45rem 0.9rem;
  border-radius: 8px;
  cursor: pointer;
  font-weight: 600;
  white-space: nowrap;
  transition: all 0.15s;
}
.tab-btn:hover { color: var(--text); background: var(--surface2); }
.tab-btn.active {
  color: #fff;
  background: var(--accent);
  border-color: var(--accent-light);
}
.container {
  max-width: 1400px;
  margin: 0 auto;
  padding: 1.1rem 1.25rem 2.5rem;
}
.tab-panel { display: none; }
.tab-panel.active { display: block; }
.card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 12px;
  padding: 1rem 1.15rem;
  margin-bottom: 1rem;
}
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  margin-bottom: 0.85rem;
  flex-wrap: wrap;
}
.card-title {
  font-size: 0.95rem;
  font-weight: 700;
  color: var(--text);
  letter-spacing: 0.01em;
}
.controls-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem;
  align-items: center;
}
.btn {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.5rem 0.95rem;
  border-radius: 8px;
  border: 1px solid var(--border);
  background: var(--surface2);
  color: var(--text);
  font-weight: 600;
  cursor: pointer;
  transition: all 0.15s;
}
.btn:hover:not(:disabled) { filter: brightness(1.15); border-color: var(--accent-light); }
.btn:disabled { opacity: 0.4; cursor: not-allowed; }
.btn-primary { background: var(--accent); border-color: var(--accent-light); color: #fff; }
.btn-warn { background: rgba(245,158,11,0.18); border-color: rgba(245,158,11,0.5); color: #fcd34d; }
.btn-ok { background: rgba(34,197,94,0.18); border-color: rgba(34,197,94,0.5); color: #86efac; }
.btn-danger { background: rgba(239,68,68,0.18); border-color: rgba(239,68,68,0.5); color: #fca5a5; }
.btn-sm { padding: 0.3rem 0.65rem; font-size: 0.8rem; }

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(165px, 1fr));
  gap: 0.75rem;
  margin-bottom: 1rem;
}
.kpi {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 0.85rem 1rem;
}
.kpi-label { font-size: 0.75rem; color: var(--muted); text-transform: uppercase; letter-spacing: 0.04em; }
.kpi-val { font-size: 1.35rem; font-weight: 700; margin-top: 0.25rem; }
.kpi-sub { font-size: 0.78rem; color: var(--muted); margin-top: 0.15rem; }

.job-row {
  background: var(--surface2);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 0.75rem 0.95rem;
  margin-bottom: 0.6rem;
}
.job-top {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.88rem;
  margin-bottom: 0.45rem;
  flex-wrap: wrap;
}
.job-name { font-weight: 600; word-break: break-all; }
.job-meta { color: var(--accent-light); font-family: ui-monospace, monospace; font-size: 0.82rem; }
.bar-wrap {
  height: 10px;
  background: #0d111c;
  border-radius: 999px;
  overflow: hidden;
  border: 1px solid var(--border);
}
.bar-fill {
  height: 100%;
  background: linear-gradient(90deg, #7c3aed, #38bdf8);
  transition: width 0.35s ease;
}
.job-foot {
  display: flex;
  justify-content: space-between;
  margin-top: 0.35rem;
  font-size: 0.78rem;
  color: var(--muted);
  font-family: ui-monospace, monospace;
}

.log-box {
  background: #090c14;
  border: 1px solid var(--border);
  border-radius: 8px;
  height: 330px;
  overflow-y: auto;
  padding: 0.65rem 0.85rem;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  font-size: 0.8rem;
}
.log-line { padding: 0.12rem 0; white-space: pre-wrap; word-break: break-word; }
.log-time { color: #525d78; margin-right: 0.45rem; }
.log-kept { color: var(--ok); }
.log-discard { color: var(--warn); }
.log-error { color: var(--err); }
.log-summary { color: var(--accent-light); font-weight: 600; }
.log-info { color: #cbd5e1; }

.form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 0.85rem;
}
.field label {
  display: block;
  font-size: 0.8rem;
  color: var(--muted);
  margin-bottom: 0.3rem;
  font-weight: 600;
}
.field select, .field input[type="number"], .field input[type="text"], .field input[type="password"] {
  width: 100%;
  padding: 0.5rem 0.65rem;
  background: var(--surface2);
  border: 1px solid var(--border);
  border-radius: 8px;
}
.checks-row {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  margin-top: 0.85rem;
}
.check-item {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  font-size: 0.86rem;
  cursor: pointer;
}
.browser-grid {
  display: grid;
  grid-template-columns: 1.2fr 1fr;
  gap: 1rem;
}
@media (max-width: 860px) {
  .browser-grid, .runs-layout, .charts-grid { grid-template-columns: 1fr !important; }
  .runs-list-pane { position: static; height: auto; max-height: 360px; }
}
.dir-list {
  background: #090c14;
  border: 1px solid var(--border);
  border-radius: 8px;
  height: 260px;
  overflow-y: auto;
  padding: 0.4rem;
}
.dir-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.4rem 0.6rem;
  border-radius: 6px;
  cursor: pointer;
  font-size: 0.86rem;
}
.dir-item:hover { background: var(--surface2); }
.selected-paths {
  list-style: none;
  background: #090c14;
  border: 1px solid var(--border);
  border-radius: 8px;
  min-height: 120px;
  max-height: 260px;
  overflow-y: auto;
  padding: 0.45rem;
}
.selected-paths li {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 0.5rem;
  padding: 0.35rem 0.55rem;
  background: var(--surface2);
  border-radius: 6px;
  margin-bottom: 0.35rem;
  font-size: 0.83rem;
  word-break: break-all;
}

.runs-layout {
  display: grid;
  grid-template-columns: 340px minmax(0, 1fr);
  gap: 1rem;
  align-items: start;
}
.runs-layout > * { min-width: 0; }
.runs-list-pane {
  position: sticky;
  top: 4.5rem;
  height: calc(100vh - 12.5rem);
  min-height: 360px;
  overflow-y: auto;
  padding-right: 0.25rem;
}
tr.run-folder-hdr {
  background: rgba(124,58,237,0.10);
  cursor: pointer;
  user-select: none;
  transition: background 0.12s;
}
tr.run-folder-hdr:hover { background: rgba(124,58,237,0.20); }
.run-folder-hdr-inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  flex-wrap: wrap;
}
.run-folder-caret {
  display: inline-block;
  width: 1rem;
  font-size: 0.75rem;
  color: var(--muted);
  transition: transform 0.15s;
}
tr.run-folder-hdr.collapsed .run-folder-caret { transform: rotate(-90deg); }
tr.run-file-row.collapsed { display: none; }
.run-folder-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.45rem;
  flex-wrap: wrap;
}
.run-folder-stats {
  font-weight: 400;
  font-size: 0.78rem;
  color: var(--muted);
  white-space: nowrap;
}
.run-card {
  padding: 0.65rem 0.8rem;
  border: 1px solid var(--border);
  border-radius: 8px;
  margin-bottom: 0.5rem;
  cursor: pointer;
  background: var(--surface2);
}
.run-card.active { border-color: var(--accent-light); background: rgba(124,58,237,0.18); }
.table-wrap { overflow-x: auto; }
table { width: 100%; border-collapse: collapse; font-size: 0.83rem; }
th, td { padding: 0.5rem 0.65rem; text-align: left; border-bottom: 1px solid var(--border); }
th { color: var(--muted); font-weight: 600; font-size: 0.75rem; text-transform: uppercase; }
.badge {
  display: inline-block;
  padding: 0.12rem 0.45rem;
  border-radius: 5px;
  font-size: 0.73rem;
  font-weight: 600;
}
.b-av1 { background: rgba(124,58,237,0.25); color: #c4b5fd; }
.b-hevc { background: rgba(56,189,248,0.2); color: #7dd3fc; }
.b-ok { background: rgba(34,197,94,0.2); color: #86efac; }
.b-warn { background: rgba(245,158,11,0.2); color: #fcd34d; }
.b-err { background: rgba(239,68,68,0.2); color: #fca5a5; }
tr.row-active { background: rgba(124,58,237,0.16); }
tr.row-active td:first-child { border-left: 3px solid var(--accent-light); color: var(--accent-light); font-weight: 700; }

.charts-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 1rem;
  margin-bottom: 1rem;
}
.chart-box { height: 280px; width: 100%; }

.modal-backdrop {
  position: fixed;
  inset: 0;
  background: rgba(5, 8, 15, 0.82);
  display: none;
  align-items: center;
  justify-content: center;
  z-index: 200;
  padding: 1rem;
}
.modal-backdrop.open { display: flex; }
.modal {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 12px;
  max-width: 420px;
  width: 100%;
  padding: 1.25rem;
}
.toast {
  position: fixed;
  bottom: 1.2rem;
  right: 1.2rem;
  background: var(--surface2);
  border: 1px solid var(--accent-light);
  padding: 0.65rem 1rem;
  border-radius: 8px;
  font-size: 0.86rem;
  display: none;
  z-index: 250;
}
.muted { color: var(--muted); font-size: 0.84rem; }
</style>
</head>
<body>

<header class="topbar">
  <div class="brand">
    <h1>Reforge</h1>
    <span class="ver" id="hdrVersion">v—</span>
    <span class="ver" id="hdrConn">● Connexion…</span>
  </div>
  <div class="status-cluster">
    <select id="langSelect" onchange="setLang(this.value)" aria-label="Language" style="padding:0.22rem 0.45rem; background:var(--surface2); border:1px solid var(--border); border-radius:6px; font-size:0.78rem;">
      <option value="fr">🇫🇷 FR</option>
      <option value="en">🇬🇧 EN</option>
    </select>
    <span class="pill pill-idle" id="hdrState"><span class="dot"></span> <span id="hdrStateTxt">IDLE</span></span>
    <span class="timer-badge" id="hdrTimer">⏱ 0s</span>
  </div>
</header>

<nav class="tabs">
  <button class="tab-btn active" data-tab="live" onclick="switchTab('live')" data-i18n="tab_live">⚡ Direct (Live)</button>
  <button class="tab-btn" data-tab="launch" onclick="switchTab('launch')" data-i18n="tab_launch">🚀 Nouveau Run</button>
  <button class="tab-btn" data-tab="runs" onclick="switchTab('runs')" data-i18n="tab_runs">📜 Historique des Runs</button>
  <button class="tab-btn" data-tab="dashboard" onclick="switchTab('dashboard')" data-i18n="tab_dashboard">📊 Statistiques & Dashboard</button>
  <button class="tab-btn" data-tab="config" onclick="switchTab('config')" data-i18n="tab_config">⚙ Configuration</button>
</nav>

<main class="container">
  <!-- TAB 1: LIVE -->
  <section class="tab-panel active" id="tab-live">
    <div class="card">
      <div class="card-header">
        <div>
          <div class="card-title" data-i18n="live_ctrl_title">Contrôle à distance & Session active</div>
          <div class="muted" id="liveRunSummary">Aucun encodage actif</div>
        </div>
        <div class="controls-bar">
          <button class="btn btn-warn" id="btnPauseResume" disabled onclick="sendControl('toggle_pause')">⏸ Pause</button>
          <button class="btn" id="btnStopAfter" disabled onclick="sendControl('stop_after_current')">⏹ Finir fichiers en cours</button>
          <button class="btn btn-danger" id="btnStopNow" disabled onclick="openCancelModal()">⛔ Annuler maintenant</button>
        </div>
      </div>
      <div id="globalProgressWrap" style="display:none; margin-top:0.4rem;">
        <div class="job-top">
          <span class="muted" id="globalProgressLabel" data-i18n="global_progress">Progression globale</span>
          <span class="job-meta" id="globalProgressRight">0 / 0</span>
        </div>
        <div class="bar-wrap"><div class="bar-fill" id="globalProgressBar" style="width:0%"></div></div>
      </div>
    </div>

    <div class="card" id="activityCard">
      <div class="card-header" style="margin-bottom:0.4rem;">
        <div>
          <div class="card-title" data-i18n="act_card_title">🖥 Mode d'activité PC</div>
          <div class="muted" id="actDetail">…</div>
        </div>
        <span class="pill pill-idle" id="actBadge"><span class="dot"></span> <span id="actBadgeTxt">—</span></span>
      </div>
      <div class="controls-bar">
        <select id="actMode" style="padding:0.45rem 0.65rem; background:var(--surface2); border:1px solid var(--border); border-radius:8px;">
          <option value="eco" data-i18n="act_opt_eco">🌙 Eco discret si PC utilisé (priorité basse, 1 job)</option>
          <option value="pause" data-i18n="act_opt_pause">⏸ Pause auto si PC utilisé</option>
          <option value="off" data-i18n="act_opt_off">⚡ Pleine puissance 100% (jamais bridé)</option>
        </select>
        <span class="muted" data-i18n="act_resume_after">Reprise après</span>
        <input type="number" id="actIdle" min="1" max="120" value="3" style="width:70px; padding:0.45rem 0.5rem; background:var(--surface2); border:1px solid var(--border); border-radius:8px;">
        <span class="muted" data-i18n="act_min_idle">min d'inactivité</span>
        <button class="btn btn-sm btn-primary" onclick="applyActivityMode()" data-i18n="btn_apply">Appliquer</button>
      </div>
    </div>

    <div class="kpi-grid">
      <div class="kpi">
        <div class="kpi-label" data-i18n="kpi_analyzed">Fichiers analysés</div>
        <div class="kpi-val" id="kpiAnalyzed">0</div>
        <div class="kpi-sub" id="kpiSkipped">0</div>
      </div>
      <div class="kpi">
        <div class="kpi-label" data-i18n="kpi_kept">Convertis (Conservés)</div>
        <div class="kpi-val" style="color:var(--ok)" id="kpiImproved">0</div>
        <div class="kpi-sub" id="kpiDiscarded">0</div>
      </div>
      <div class="kpi">
        <div class="kpi-label" data-i18n="kpi_saved">Espace économisé (Run)</div>
        <div class="kpi-val" style="color:var(--accent-light)" id="kpiSaved">0 B</div>
        <div class="kpi-sub" id="kpiSavedSub">0 B → 0 B (0.0%)</div>
      </div>
      <div class="kpi">
        <div class="kpi-label" data-i18n="kpi_vmaf">Qualité VMAF (Run)</div>
        <div class="kpi-val" style="color:var(--info)" id="kpiVmaf">—</div>
        <div class="kpi-sub" id="kpiVmafMin">—</div>
      </div>
      <div class="kpi">
        <div class="kpi-label" data-i18n="kpi_errors">Erreurs</div>
        <div class="kpi-val" id="kpiErrors">0</div>
        <div class="kpi-sub" id="kpiEncoderLabel">—</div>
      </div>
    </div>

    <div class="card">
      <div class="card-header">
        <div class="card-title"><span data-i18n="active_jobs">Encodages en cours</span> (<span id="activeJobsCount">0</span>)</div>
      </div>
      <div id="activeJobsList"><div class="muted" data-i18n="no_active_jobs">Aucun fichier en cours de traitement.</div></div>
    </div>

    <div class="card" id="liveConcurrencyCard" style="display:none;">
      <div class="card-header" style="margin-bottom:0.4rem;">
        <div>
          <div class="card-title" data-i18n="live_conc_title">🧵 Parallélisme temps réel (30 min)</div>
          <div class="muted" data-i18n="live_conc_sub">Workers actifs vs plafond configuré (adapte automatiquement selon le mode Eco / Pause)</div>
        </div>
      </div>
      <div class="chart-box" id="chartLiveConcurrency" style="height:175px;"></div>
    </div>

    <div class="card">
      <div class="card-header">
        <div>
          <div class="card-title">⏳ <span data-i18n="queue_title">File d'attente</span> (<span id="queueFilesCount">0</span> <span data-i18n="files_remaining">fichier(s) restant(s)</span><span id="queueBytesLabel"></span>)</div>
          <div class="muted" id="queueBatchesSub" style="display:none;"></div>
        </div>
        <button class="btn btn-sm" id="btnShowAllQueue" style="display:none;" onclick="loadFullQueue()" data-i18n="show_all_queue">Voir toute la file</button>
      </div>
      <div id="queuedBatchesBox" style="margin-bottom:0.65rem; display:none;"></div>
      <div id="queueFilesBox" style="max-height:280px; overflow-y:auto;"><div class="muted" data-i18n="no_queue">Aucun fichier en file d'attente.</div></div>
    </div>

    <div class="card">
      <div class="card-header">
        <div class="card-title" data-i18n="live_log_title">Journal temps réel</div>
        <label class="check-item"><input type="checkbox" id="chkAutoScroll" checked> <span data-i18n="autoscroll">Défilement auto</span></label>
      </div>
      <div class="log-box" id="liveLogBox"></div>
    </div>
  </section>

  <!-- TAB 2: LAUNCH NEW RUN -->
  <section class="tab-panel" id="tab-launch">
    <div class="card" id="launchBannerCard" style="display:none; border-color:var(--warn);">
      <div class="muted" style="color:#fcd34d;" id="launchBannerText"></div>
    </div>

    <div class="card">
      <div class="card-header">
        <div class="card-title" data-i18n="launch_step1">1. Sélectionner les dossiers à convertir sur le PC</div>
        <div class="controls-bar">
          <select id="drivePicker" onchange="browsePath(this.value)" style="padding:0.4rem 0.6rem; background:var(--surface2); border:1px solid var(--border); border-radius:8px;"></select>
          <button class="btn btn-sm" onclick="browseUp()" data-i18n="btn_parent_dir">⬆ Dossier parent</button>
          <button class="btn btn-sm btn-primary" onclick="addCurrentPath()" data-i18n="btn_add_open_dir">➕ Ajouter le dossier ouvert</button>
        </div>
      </div>
      <div class="muted" style="margin-bottom:0.55rem;"><span data-i18n="open_dir">Dossier ouvert :</span> <code id="currentBrowsePath" style="color:var(--accent-light)">—</code> <span id="currentBrowseVideos"></span></div>
      <div class="browser-grid">
        <div>
          <div class="dir-list" id="dirList"></div>
        </div>
        <div>
          <div class="muted" style="margin-bottom:0.35rem; font-weight:600;"><span data-i18n="selected_dirs">Dossiers sélectionnés</span> (<span id="selPathsCount">0</span>) :</div>
          <ul class="selected-paths" id="selectedPathsList"></ul>
          <div style="display:flex; gap:0.45rem; margin-top:0.5rem;">
            <input type="text" id="manualPathInput" data-i18n-placeholder="manual_path_ph" placeholder="Ou saisir un chemin ex: D:\Videos" style="flex:1; padding:0.45rem 0.65rem; background:var(--surface2); border:1px solid var(--border); border-radius:8px;">
            <button class="btn btn-sm" onclick="addManualPath()" data-i18n="btn_add">Ajouter</button>
          </div>
        </div>
      </div>
    </div>

    <div class="card">
      <div class="card-header">
        <div class="card-title" data-i18n="launch_step2">2. Paramètres d'encodage & Qualité</div>
      </div>
      <div class="form-grid">
        <div class="field">
          <label data-i18n="lbl_encoder">Codec / Encodeur vidéo</label>
          <select id="cfgEncoder" onchange="onEncoderChange()">
            <option value="auto">Auto HEVC / H.265 (GPU)</option>
            <option value="auto_av1">Auto AV1 (GPU / SVT-AV1 CPU)</option>
            <option value="libsvtav1">AV1 — libsvtav1 (CPU 10-bit)</option>
            <option value="av1_nvenc">AV1 — av1_nvenc (NVIDIA RTX 40+)</option>
            <option value="av1_amf">AV1 — av1_amf (AMD RX 7000+)</option>
            <option value="av1_qsv">AV1 — av1_qsv (Intel Arc)</option>
            <option value="hevc_nvenc">HEVC — hevc_nvenc (NVIDIA 10-bit HQ)</option>
            <option value="hevc_amf">HEVC — hevc_amf (AMD 10-bit)</option>
            <option value="hevc_qsv">HEVC — hevc_qsv (Intel 10-bit)</option>
            <option value="libx265">HEVC — libx265 (CPU Main10)</option>
          </select>
        </div>
        <div class="field">
          <label data-i18n="lbl_preset">Preset qualité</label>
          <select id="cfgPreset">
            <option value="balanced">Balanced</option>
            <option value="auto_vmaf">Auto-VMAF (per-file calibration)</option>
            <option value="high_quality">High Quality</option>
            <option value="space_saver">Space Saver</option>
          </select>
        </div>
        <div class="field" id="fieldFilmGrain">
          <label>SVT-AV1 Film Grain Synthesis</label>
          <select id="cfgFilmGrain">
            <option value="0" data-i18n="grain_0">0 — Désactivé (digital propre / animé)</option>
            <option value="6" data-i18n="grain_6">6 — Grain cinéma léger (recommandé films)</option>
            <option value="10" data-i18n="grain_10">10 — Grain marqué (films anciens / bruités)</option>
          </select>
        </div>
        <div class="field">
          <label data-i18n="lbl_parallel_auto">Jobs parallèles (0 = auto)</label>
          <input type="number" id="cfgJobs" min="0" max="8" value="0">
        </div>
        <div class="field">
          <label data-i18n="lbl_output_drive">Disque de sortie</label>
          <select id="cfgOutputDrive">
            <option value="" data-i18n="opt_same_drive">Même disque que la source (&lt;Drive&gt;:\REFORGED)</option>
          </select>
        </div>
        <div class="field">
          <label data-i18n="lbl_vmaf_bounds">VMAF cible / VMAF plancher min</label>
          <div style="display:flex; gap:0.45rem;">
            <input type="number" id="cfgTargetVmaf" min="80" max="99" step="0.5" value="95">
            <input type="number" id="cfgMinVmaf" min="70" max="98" step="0.5" value="92">
          </div>
        </div>
      </div>

      <div class="checks-row">
        <label class="check-item"><input type="checkbox" id="cfgForceHevc"> <span data-i18n="chk_force_hevc">Convertir aussi les fichiers déjà HEVC</span></label>
        <label class="check-item"><input type="checkbox" id="cfgForceAv1"> <span data-i18n="chk_force_av1">Convertir aussi les fichiers déjà AV1</span></label>
        <label class="check-item"><input type="checkbox" id="cfgBypass"> <span data-i18n="chk_bypass">Ignorer le cache SQLite (Bypass)</span></label>
        <label class="check-item"><input type="checkbox" id="cfgNoVerify"> <span data-i18n="chk_no_verify">Désactiver la vérification VMAF post-encodage</span></label>
        <label class="check-item"><input type="checkbox" id="cfgDryRun"> <span data-i18n="chk_dry_run">Simulation (Dry-run)</span></label>
      </div>

      <div style="margin-top:1.1rem; display:flex; justify-content:flex-end;">
        <button class="btn btn-primary" id="btnStartRun" onclick="startRemoteRun()">🚀 Démarrer l'encodage</button>
      </div>
    </div>
  </section>

  <!-- TAB 3: RUNS HISTORY -->
  <section class="tab-panel" id="tab-runs">
    <div class="card">
      <div class="card-header">
        <div class="card-title" data-i18n="runs_title">Historique des campagnes d'encodage (Runs)</div>
        <button class="btn btn-sm" onclick="loadRuns()" data-i18n="btn_refresh">↻ Actualiser</button>
      </div>
      <div class="runs-layout">
        <div id="runsListPane" class="runs-list-pane"></div>
        <div id="runDetailPane">
          <div class="muted" data-i18n="runs_select_hint">Sélectionnez un run à gauche pour inspecter ses dossiers, fichiers, codecs, scores VMAF et gains d'espace.</div>
        </div>
      </div>
    </div>
  </section>

  <!-- TAB 4: DASHBOARD & STATS -->
  <section class="tab-panel" id="tab-dashboard">
    <div class="card-header" style="margin-bottom:0.75rem;">
      <div class="card-title" data-i18n="db_title">Statistiques globales (SQLite conversions.db)</div>
      <div class="controls-bar">
        <select id="dbDriveFilter" onchange="applyDashboardFilters()" style="padding:0.35rem 0.65rem; background:var(--surface2); border:1px solid var(--border); border-radius:8px;">
          <option value="" data-i18n="all_drives">Tous les disques</option>
        </select>
        <button class="btn btn-sm" onclick="loadDashboard()" data-i18n="btn_refresh">↻ Actualiser</button>
      </div>
    </div>
    <div class="kpi-grid" id="dbKpiGrid"></div>

    <div class="card">
      <div class="card-header" style="margin-bottom:0.5rem;">
        <div>
          <div class="card-title" data-i18n="db_tl_title">Historique quotidien & Espace économisé</div>
          <div class="muted" id="tlPeriodSummary">…</div>
        </div>
        <div class="controls-bar">
          <button class="btn btn-sm" onclick="setTlPreset(7)" data-i18n="preset_7d">7j</button>
          <button class="btn btn-sm" onclick="setTlPreset(30)" data-i18n="preset_30d">30j</button>
          <button class="btn btn-sm" onclick="setTlPreset(90)" data-i18n="preset_90d">90j</button>
          <button class="btn btn-sm" onclick="setTlPreset(365)" data-i18n="preset_1y">1 an</button>
          <button class="btn btn-sm btn-primary" id="btnTlAll" onclick="setTlPreset(0)" data-i18n="preset_all">Tout</button>
          <span class="muted" data-i18n="lbl_from">Du</span>
          <input type="date" id="tlFrom" onchange="onTlDateInput()" style="padding:0.28rem 0.5rem; background:var(--surface2); border:1px solid var(--border); border-radius:6px; color-scheme:dark;">
          <span class="muted" data-i18n="lbl_to">Au</span>
          <input type="date" id="tlTo" onchange="onTlDateInput()" style="padding:0.28rem 0.5rem; background:var(--surface2); border:1px solid var(--border); border-radius:6px; color-scheme:dark;">
        </div>
      </div>
      <div class="chart-box" id="chartTimeline" style="height:360px;"></div>
    </div>

    <div class="charts-grid">
      <div class="card">
        <div class="card-title" style="margin-bottom:0.5rem;" data-i18n="db_donut_title">Répartition des fichiers</div>
        <div class="chart-box" id="chartDonut"></div>
      </div>
      <div class="card">
        <div class="card-title" style="margin-bottom:0.5rem;" data-i18n="db_formats_title">Formats sources convertis</div>
        <div class="chart-box" id="chartFormats"></div>
      </div>
    </div>
    <div class="card">
      <div class="card-title" style="margin-bottom:0.65rem;" data-i18n="db_recent_title">Conversions récentes</div>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th data-i18n="col_date">Date</th>
              <th data-i18n="col_file">Fichier</th>
              <th data-i18n="col_codecs_dir">Source → Cible</th>
              <th data-i18n="col_status">Statut</th>
              <th>CRF</th>
              <th>VMAF</th>
              <th data-i18n="col_orig_final">Original → Final</th>
              <th data-i18n="col_saved">Gain</th>
            </tr>
          </thead>
          <tbody id="dbRecentBody"></tbody>
        </table>
      </div>
    </div>
  </section>

  <!-- TAB 5: DEFAULT CONFIGURATION (reforge.json) -->
  <section class="tab-panel" id="tab-config">
    <div class="card">
      <div class="card-header">
        <div>
          <div class="card-title" data-i18n="adv_title">🧪 Diagnostic matériel & Recommandations pour ce PC</div>
          <div class="muted" data-i18n="adv_sub">Compare rapidement vos encodeurs (vitesse, taille de fichier et score VMAF réel sur 4 s en 1080p).</div>
        </div>
        <button class="btn btn-primary" id="btnRunAdvisor" onclick="runPCAdvisor()" data-i18n="adv_btn">🧪 Tester ce PC & Recommander</button>
      </div>
      <div id="advisorResultBox" class="muted" data-i18n="adv_hint">Cliquez sur « Tester ce PC & Recommander » pour mesurer les performances réelles de cette machine (~10 secondes).</div>
    </div>

    <div class="card" id="cfgRestartBanner" style="display:none; border-color:var(--warn);">
      <div class="muted" style="color:#fcd34d;" data-i18n="cfg_restart_warn">⚠ Configuration enregistrée dans reforge.json. Les changements d'adresse/port ou de code PIN prendront effet au prochain redémarrage de Reforge.</div>
    </div>

    <div class="card">
      <div class="card-header">
        <div>
          <div class="card-title" data-i18n="cfg_sec1_title">1. Profil d'encodage & Qualité par défaut</div>
          <div class="muted" data-i18n="cfg_sec1_sub">Ces réglages pré-remplissent « Nouveau Run » et s'appliquent automatiquement au lancement local (Mode Express).</div>
        </div>
        <button class="btn btn-sm" onclick="loadDefaultConfig()" data-i18n="btn_reload">↻ Recharger</button>
      </div>
      <div class="form-grid">
        <div class="field">
          <label data-i18n="cfg_encoder">Encodeur vidéo par défaut</label>
          <select id="defEncoder">
            <option value="auto">Auto HEVC / H.265 (GPU)</option>
            <option value="auto_av1">Auto AV1 (GPU / SVT-AV1 CPU)</option>
            <option value="libsvtav1">AV1 — libsvtav1 (CPU 10-bit)</option>
            <option value="av1_nvenc">AV1 — av1_nvenc (NVIDIA RTX 40+)</option>
            <option value="av1_amf">AV1 — av1_amf (AMD RX 7000+)</option>
            <option value="av1_qsv">AV1 — av1_qsv (Intel Arc)</option>
            <option value="hevc_nvenc">HEVC — hevc_nvenc (NVIDIA 10-bit HQ)</option>
            <option value="hevc_amf">HEVC — hevc_amf (AMD 10-bit)</option>
            <option value="hevc_qsv">HEVC — hevc_qsv (Intel 10-bit)</option>
            <option value="libx265">HEVC — libx265 (CPU Main10)</option>
          </select>
        </div>
        <div class="field">
          <label data-i18n="cfg_preset">Preset qualité par défaut</label>
          <select id="defPreset">
            <option value="auto_vmaf">Auto-VMAF (per-file calibration)</option>
            <option value="balanced">Balanced</option>
            <option value="high_quality">High Quality</option>
            <option value="space_saver">Space Saver</option>
          </select>
        </div>
        <div class="field">
          <label>SVT-AV1 Film Grain Synthesis (0–50)</label>
          <input type="number" id="defFilmGrain" min="0" max="50" value="0">
        </div>
        <div class="field">
          <label data-i18n="cfg_jobs">Jobs parallèles max (1–8)</label>
          <input type="number" id="defJobs" min="1" max="8" value="1">
        </div>
        <div class="field">
          <label data-i18n="cfg_target_vmaf">VMAF cible (Auto-VMAF)</label>
          <input type="number" id="defTargetVmaf" min="70" max="99.5" step="0.5" value="95">
        </div>
        <div class="field">
          <label data-i18n="cfg_min_vmaf">VMAF plancher minimum</label>
          <input type="number" id="defMinVmaf" min="60" max="99" step="0.5" value="92">
        </div>
      </div>
      <div class="checks-row">
        <label class="check-item"><input type="checkbox" id="defVerifyQuality" checked> <span data-i18n="cfg_verify">Vérifier la qualité VMAF/SSIM après chaque encodage</span></label>
        <label class="check-item"><input type="checkbox" id="defDisableHwDecode"> <span data-i18n="cfg_no_hwdec">Désactiver le décodage matériel (-hwaccel auto)</span></label>
        <label class="check-item"><input type="checkbox" id="defPartialHash" checked> <span data-i18n="cfg_partial_hash">Hachage rapide partiel (16 Mo début/milieu/fin)</span></label>
      </div>
    </div>

    <div class="card">
      <div class="card-header">
        <div class="card-title" data-i18n="cfg_sec2_title">2. Assistant Terminal (TUI) & Sortie par défaut</div>
      </div>
      <div class="form-grid">
        <div class="field">
          <label data-i18n="cfg_out_drive">Disque de sortie par défaut</label>
          <select id="defOutputDrive">
            <option value="" data-i18n="opt_ask_tui">Demander dans le terminal (TUI)</option>
            <option value="same" data-i18n="opt_same_drive">Même disque que la source (&lt;Drive&gt;:\REFORGED)</option>
          </select>
        </div>
      </div>
      <div class="checks-row">
        <label class="check-item"><input type="checkbox" id="defExpressSetup" checked> <span data-i18n="cfg_express">Mode Express dans le TUI (ne demander que le dossier et la sortie)</span></label>
        <label class="check-item"><input type="checkbox" id="defBypass"> <span data-i18n="cfg_bypass">Ignorer le cache SQLite par défaut (Bypass)</span></label>
        <label class="check-item"><input type="checkbox" id="defForceHevc"> <span data-i18n="cfg_force_hevc">Re-compresser les vidéos déjà HEVC par défaut</span></label>
        <label class="check-item"><input type="checkbox" id="defForceAv1"> <span data-i18n="cfg_force_av1">Re-compresser les vidéos déjà AV1 par défaut</span></label>
      </div>
    </div>

    <div class="card">
      <div class="card-header">
        <div class="card-title" data-i18n="cfg_sec3_title">3. Activité PC & Serveur Web</div>
      </div>
      <div class="form-grid">
        <div class="field">
          <label data-i18n="cfg_act_mode">Mode d'activité PC par défaut</label>
          <select id="defActivityMode">
            <option value="eco" data-i18n="act_opt_eco_short">🌙 Eco discret si PC utilisé</option>
            <option value="pause" data-i18n="act_opt_pause">⏸ Pause auto si PC utilisé</option>
            <option value="off" data-i18n="act_opt_off_short">⚡ Pleine puissance 100%</option>
          </select>
        </div>
        <div class="field">
          <label data-i18n="cfg_idle_mins">Délai d'inactivité avant reprise 100% (min)</label>
          <input type="number" id="defIdleMinutes" min="1" max="120" value="3">
        </div>
        <div class="field">
          <label data-i18n="cfg_listen_addr">Adresse / port d'écoute Web (défaut 0.0.0.0:8300)</label>
          <input type="text" id="defWebListenAddr" placeholder="0.0.0.0:8300">
        </div>
        <div class="field">
          <label><span data-i18n="cfg_pin_lbl">Code PIN / Token d'accès</span> <span class="muted" id="defAuthStatus"></span></label>
          <input type="password" id="defNewAuthToken" data-i18n-placeholder="cfg_pin_ph" placeholder="Laisser vide pour conserver l'actuel">
        </div>
      </div>
      <div class="checks-row">
        <label class="check-item"><input type="checkbox" id="defWebEnabled" checked> <span data-i18n="cfg_web_en">Activer le serveur Web automatiquement</span></label>
        <label class="check-item"><input type="checkbox" id="defClearAuthToken"> <span data-i18n="cfg_clear_pin">Supprimer le code PIN / Token existant</span></label>
      </div>
      <div style="margin-top:1.1rem; display:flex; justify-content:flex-end;">
        <button class="btn btn-primary" onclick="saveDefaultConfig()" data-i18n="btn_save_cfg">💾 Enregistrer dans reforge.json</button>
      </div>
    </div>
  </section>
</main>

<!-- CANCEL CONFIRMATION MODAL -->
<div class="modal-backdrop" id="cancelModal">
  <div class="modal">
    <div class="card-title" style="margin-bottom:0.5rem; color:var(--err);" data-i18n="modal_cancel_title">⚠ Annuler immédiatement tous les encodages ?</div>
    <p class="muted" style="margin-bottom:1rem;" data-i18n="modal_cancel_body">Les processus FFmpeg en cours seront arrêtés proprement et les fichiers temporaires supprimés sans enregistrer d'erreur.</p>
    <div style="display:flex; justify-content:flex-end; gap:0.6rem;">
      <button class="btn" onclick="closeCancelModal()" data-i18n="modal_keep_going">Continuer l'encodage</button>
      <button class="btn btn-danger" onclick="confirmStopNow()" data-i18n="modal_confirm_stop">Oui, tout annuler</button>
    </div>
  </div>
</div>

<!-- AUTH LOGIN MODAL -->
<div class="modal-backdrop" id="authModal">
  <div class="modal">
    <div class="card-title" style="margin-bottom:0.5rem;" data-i18n="modal_auth_title">🔒 Authentification Reforge</div>
    <p class="muted" style="margin-bottom:0.85rem;" data-i18n="modal_auth_body">Saisissez le code PIN ou jeton d'accès configuré sur le serveur.</p>
    <div class="field" style="margin-bottom:1rem;">
      <input type="password" id="authTokenInput" placeholder="PIN / Token" onkeydown="if(event.key==='Enter')submitLogin()">
    </div>
    <div style="display:flex; justify-content:flex-end;">
      <button class="btn btn-primary" onclick="submitLogin()" data-i18n="btn_unlock">Déverrouiller</button>
    </div>
  </div>
</div>

<div class="toast" id="toast"></div>

<script>
let latestSnap = null;
let selectedPaths = [];
let currentDirParent = '';
let currentDirPath = '';
let lastLogSeq = 0;
let lastQueueSig = '';
let pendingSnap = null;
let snapRafId = 0;
let evtSource = null;
let donutChart = null;
let timelineChart = null;
let liveConcChart = null;
let runConcChart = null;
let activeTab = 'live';
let requestedRunId = 0;

const I18N = {
  fr: {
    tab_live: '⚡ Direct (Live)',
    tab_launch: '🚀 Nouveau Run',
    tab_runs: '📜 Historique des Runs',
    tab_dashboard: '📊 Statistiques & Dashboard',
    tab_config: '⚙ Configuration',
    active_jobs: 'Encodages en cours',
    no_active_jobs: 'Aucun fichier en cours de traitement.',
    live_conc_title: '🧵 Parallélisme temps réel (30 min)',
    live_conc_sub: 'Workers actifs vs plafond configuré (adapte automatiquement selon le mode Eco / Pause)',
    queue_title: 'File d\'attente',
    files_remaining: 'fichier(s) restant(s)',
    show_all_queue: 'Voir toute la file',
    no_queue: 'Aucun fichier en file d\'attente.',
    live_log_title: 'Journal temps réel',
    autoscroll: 'Défilement auto',
    conn_live: '● Live SSE',
    conn_reconn: '● Reconnexion…',
    state_idle: 'EN ATTENTE',
    state_setup: 'CONFIGURATION TUI',
    state_running: 'EN COURS',
    state_paused: 'EN PAUSE',
    state_stopping_after: 'ARRÊT APRÈS FICHIERS',
    state_stopping_now: 'ANNULATION…',
    state_completed: 'TERMINÉ',
    btn_pause: '⏸ Pause',
    btn_resume: '▶ Reprendre',
    btn_stop_after: '⏹ Finir fichiers en cours',
    btn_stop_now: '⛔ Annuler maintenant',
    no_active_run: 'Aucun encodage actif',
    status_active: '⚡ En cours',
    status_ready: 'À convertir',
    status_analyzing: 'Analyse FFprobe…',
    status_pending: 'En attente',
    conc_chart_active: 'Workers actifs',
    conc_chart_max: 'Plafond configuré',
    conc_no_samples: 'Aucun échantillon de parallélisme enregistré pour ce run.',
    act_unavail: 'Détection indisponible',
    act_auto_paused: 'PC utilisé · En pause auto',
    act_eco: 'PC utilisé · Bridé Eco',
    act_active_off: 'PC utilisé · 100% (mode off)',
    act_idle: 'PC inactif · 100% pleine vitesse',
    live_ctrl_title: 'Contrôle à distance & Session active',
    global_progress: 'Progression globale',
    act_card_title: '🖥 Mode d\'activité PC',
    act_opt_eco: '🌙 Eco discret si PC utilisé (priorité basse, 1 job)',
    act_opt_eco_short: '🌙 Eco discret si PC utilisé',
    act_opt_pause: '⏸ Pause auto si PC utilisé',
    act_opt_off: '⚡ Pleine puissance 100% (jamais bridé)',
    act_opt_off_short: '⚡ Pleine puissance 100%',
    act_resume_after: 'Reprise après',
    act_min_idle: 'min d\'inactivité',
    btn_apply: 'Appliquer',
    kpi_analyzed: 'Fichiers analysés',
    kpi_kept: 'Convertis (Conservés)',
    kpi_saved: 'Espace économisé (Run)',
    kpi_vmaf: 'Qualité VMAF (Run)',
    kpi_errors: 'Erreurs',
    launch_step1: '1. Sélectionner les dossiers à convertir sur le PC',
    btn_parent_dir: '⬆ Dossier parent',
    btn_add_open_dir: '➕ Ajouter le dossier ouvert',
    open_dir: 'Dossier ouvert :',
    selected_dirs: 'Dossiers sélectionnés',
    manual_path_ph: 'Ou saisir un chemin ex: D:\\Videos',
    btn_add: 'Ajouter',
    launch_step2: '2. Paramètres d\'encodage & Qualité',
    lbl_encoder: 'Codec / Encodeur vidéo',
    lbl_preset: 'Preset qualité',
    grain_0: '0 — Désactivé (digital propre / animé)',
    grain_6: '6 — Grain cinéma léger (recommandé films)',
    grain_10: '10 — Grain marqué (films anciens / bruités)',
    lbl_parallel_auto: 'Jobs parallèles (0 = auto)',
    lbl_output_drive: 'Disque de sortie',
    opt_same_drive: 'Même disque que la source (<Drive>:\\REFORGED)',
    opt_ask_tui: 'Demander dans le terminal (TUI)',
    lbl_vmaf_bounds: 'VMAF cible / VMAF plancher min',
    chk_force_hevc: 'Convertir aussi les fichiers déjà HEVC',
    chk_force_av1: 'Convertir aussi les fichiers déjà AV1',
    chk_bypass: 'Ignorer le cache SQLite (Bypass)',
    chk_no_verify: 'Désactiver la vérification VMAF post-encodage',
    chk_dry_run: 'Simulation (Dry-run)',
    runs_title: 'Historique des campagnes d\'encodage (Runs)',
    btn_refresh: '↻ Actualiser',
    runs_select_hint: 'Sélectionnez un run à gauche pour inspecter ses dossiers, fichiers, codecs, scores VMAF et gains d\'espace.',
    runs_none: 'Aucun run enregistré.',
    runs_files_word: 'fichiers',
    runs_gain_word: 'Gain',
    runs_folders_lbl: 'Dossier(s) source',
    runs_no_files: 'Aucun fichier enregistré pour ce run.',
    runs_expand_all: '▾ Tout ouvrir',
    runs_collapse_all: '▸ Tout fermer',
    runs_saved_lbl: 'Gain',
    runs_files_word: 'fichier(s)',
    db_title: 'Statistiques globales (SQLite conversions.db)',
    all_drives: 'Tous les disques',
    db_tl_title: 'Historique quotidien & Espace économisé',
    preset_7d: '7j',
    preset_30d: '30j',
    preset_90d: '90j',
    preset_1y: '1 an',
    preset_all: 'Tout',
    lbl_from: 'Du',
    lbl_to: 'Au',
    db_donut_title: 'Répartition des fichiers',
    db_formats_title: 'Formats sources convertis',
    db_recent_title: 'Conversions récentes',
    col_date: 'Date',
    col_file: 'Fichier',
    col_folder: 'Dossier',
    col_res: 'Résolution',
    col_size: 'Taille',
    col_codecs_dir: 'Source → Cible',
    col_status: 'Statut',
    col_orig_final: 'Original → Final',
    col_saved: 'Gain',
    adv_title: '🧪 Diagnostic matériel & Recommandations pour ce PC',
    adv_sub: 'Compare rapidement vos encodeurs (vitesse, taille de fichier et score VMAF réel sur 4 s en 1080p).',
    adv_btn: '🧪 Tester ce PC & Recommander',
    adv_hint: 'Cliquez sur « Tester ce PC & Recommander » pour mesurer les performances réelles de cette machine (~10 secondes).',
    cfg_restart_warn: '⚠ Configuration enregistrée dans reforge.json. Les changements d\'adresse/port ou de code PIN prendront effet au prochain redémarrage de Reforge.',
    cfg_sec1_title: '1. Profil d\'encodage & Qualité par défaut',
    cfg_sec1_sub: 'Ces réglages pré-remplissent « Nouveau Run » et s\'appliquent automatiquement au lancement local (Mode Express).',
    btn_reload: '↻ Recharger',
    cfg_encoder: 'Encodeur vidéo par défaut',
    cfg_preset: 'Preset qualité par défaut',
    cfg_jobs: 'Jobs parallèles max (1–8)',
    cfg_target_vmaf: 'VMAF cible (Auto-VMAF)',
    cfg_min_vmaf: 'VMAF plancher minimum',
    cfg_verify: 'Vérifier la qualité VMAF/SSIM après chaque encodage',
    cfg_no_hwdec: 'Désactiver le décodage matériel (-hwaccel auto)',
    cfg_partial_hash: 'Hachage rapide partiel (16 Mo début/milieu/fin)',
    cfg_sec2_title: '2. Assistant Terminal (TUI) & Sortie par défaut',
    cfg_out_drive: 'Disque de sortie par défaut',
    cfg_express: 'Mode Express dans le TUI (ne demander que le dossier et la sortie)',
    cfg_bypass: 'Ignorer le cache SQLite par défaut (Bypass)',
    cfg_force_hevc: 'Re-compresser les vidéos déjà HEVC par défaut',
    cfg_force_av1: 'Re-compresser les vidéos déjà AV1 par défaut',
    cfg_sec3_title: '3. Activité PC & Serveur Web',
    cfg_act_mode: 'Mode d\'activité PC par défaut',
    cfg_idle_mins: 'Délai d\'inactivité avant reprise 100% (min)',
    cfg_listen_addr: 'Adresse / port d\'écoute Web (défaut 0.0.0.0:8300)',
    cfg_pin_lbl: 'Code PIN / Token d\'accès',
    cfg_pin_ph: 'Laisser vide pour conserver l\'actuel',
    cfg_web_en: 'Activer le serveur Web automatiquement',
    cfg_clear_pin: 'Supprimer le code PIN / Token existant',
    btn_save_cfg: '💾 Enregistrer dans reforge.json',
    modal_cancel_title: '⚠ Annuler immédiatement tous les encodages ?',
    modal_cancel_body: 'Les processus FFmpeg en cours seront arrêtés proprement et les fichiers temporaires supprimés sans enregistrer d\'erreur.',
    modal_keep_going: 'Continuer l\'encodage',
    modal_confirm_stop: 'Oui, tout annuler',
    modal_auth_title: '🔒 Authentification Reforge',
    modal_auth_body: 'Saisissez le code PIN ou jeton d\'accès configuré sur le serveur.',
    btn_unlock: 'Déverrouiller',
    no_dirs_added: 'Aucun dossier ajouté.',
    no_subdirs: 'Aucun sous-dossier.',
    kept_badge: '✓ Conservé'
  },
  en: {
    tab_live: '⚡ Live',
    tab_launch: '🚀 New Run',
    tab_runs: '📜 Runs History',
    tab_dashboard: '📊 Stats & Dashboard',
    tab_config: '⚙ Settings',
    active_jobs: 'Active Encodes',
    no_active_jobs: 'No file currently encoding.',
    live_conc_title: '🧵 Live Concurrency (30 min)',
    live_conc_sub: 'Active workers vs configured cap (scales dynamically with Eco / Auto-Pause)',
    queue_title: 'Queue',
    files_remaining: 'file(s) remaining',
    show_all_queue: 'Show full queue',
    no_queue: 'No files in queue.',
    live_log_title: 'Live Log',
    autoscroll: 'Auto-scroll',
    conn_live: '● Live SSE',
    conn_reconn: '● Reconnecting…',
    state_idle: 'IDLE',
    state_setup: 'TUI SETUP',
    state_running: 'RUNNING',
    state_paused: 'PAUSED',
    state_stopping_after: 'FINISHING CURRENT',
    state_stopping_now: 'CANCELLING…',
    state_completed: 'COMPLETED',
    btn_pause: '⏸ Pause',
    btn_resume: '▶ Resume',
    btn_stop_after: '⏹ Finish current files',
    btn_stop_now: '⛔ Cancel now',
    no_active_run: 'No active encode',
    status_active: '⚡ Encoding',
    status_ready: 'Queued',
    status_analyzing: 'FFprobe scan…',
    status_pending: 'Pending',
    conc_chart_active: 'Active workers',
    conc_chart_max: 'Configured max',
    conc_no_samples: 'No concurrency samples recorded for this run.',
    act_unavail: 'Detection unavailable',
    act_auto_paused: 'PC in use · Auto-paused',
    act_eco: 'PC in use · Eco throttled',
    act_active_off: 'PC in use · 100% (off)',
    act_idle: 'PC idle · 100% full speed',
    live_ctrl_title: 'Remote Control & Active Session',
    global_progress: 'Global progress',
    act_card_title: '🖥 PC Activity Mode',
    act_opt_eco: '🌙 Quiet Eco when PC in use (low priority, 1 job)',
    act_opt_eco_short: '🌙 Quiet Eco when PC in use',
    act_opt_pause: '⏸ Auto-pause when PC in use',
    act_opt_off: '⚡ Full power 100% (never throttled)',
    act_opt_off_short: '⚡ Full power 100%',
    act_resume_after: 'Resume after',
    act_min_idle: 'min idle',
    btn_apply: 'Apply',
    kpi_analyzed: 'Files Analyzed',
    kpi_kept: 'Converted (Kept)',
    kpi_saved: 'Space Saved (Run)',
    kpi_vmaf: 'VMAF Quality (Run)',
    kpi_errors: 'Errors',
    launch_step1: '1. Select folders to convert on the PC',
    btn_parent_dir: '⬆ Parent folder',
    btn_add_open_dir: '➕ Add open folder',
    open_dir: 'Open folder:',
    selected_dirs: 'Selected folders',
    manual_path_ph: 'Or enter a path e.g. D:\\Videos',
    btn_add: 'Add',
    launch_step2: '2. Encoding & Quality Settings',
    lbl_encoder: 'Video Codec / Encoder',
    lbl_preset: 'Quality Preset',
    grain_0: '0 — Off (clean digital / animation)',
    grain_6: '6 — Light cinema grain (recommended for film)',
    grain_10: '10 — Strong grain (noisy / vintage film)',
    lbl_parallel_auto: 'Parallel jobs (0 = auto)',
    lbl_output_drive: 'Output drive',
    opt_same_drive: 'Same drive as source (<Drive>:\\REFORGED)',
    opt_ask_tui: 'Ask in terminal (TUI)',
    lbl_vmaf_bounds: 'Target VMAF / Min VMAF floor',
    chk_force_hevc: 'Also re-encode files already in HEVC',
    chk_force_av1: 'Also re-encode files already in AV1',
    chk_bypass: 'Ignore SQLite cache (Bypass)',
    chk_no_verify: 'Disable post-encode VMAF verification',
    chk_dry_run: 'Dry-run (simulation)',
    runs_title: 'Encoding Campaigns History (Runs)',
    btn_refresh: '↻ Refresh',
    runs_select_hint: 'Select a run on the left to inspect its folders, files, codecs, VMAF scores, and space savings.',
    runs_none: 'No runs recorded yet.',
    runs_files_word: 'files',
    runs_gain_word: 'Saved',
    runs_folders_lbl: 'Source folder(s)',
    runs_no_files: 'No files recorded for this run.',
    runs_expand_all: '▾ Expand all',
    runs_collapse_all: '▸ Collapse all',
    runs_saved_lbl: 'Saved',
    runs_files_word: 'file(s)',
    db_title: 'Global Statistics (SQLite conversions.db)',
    all_drives: 'All drives',
    db_tl_title: 'Daily History & Space Saved',
    preset_7d: '7d',
    preset_30d: '30d',
    preset_90d: '90d',
    preset_1y: '1y',
    preset_all: 'All',
    lbl_from: 'From',
    lbl_to: 'To',
    db_donut_title: 'File Breakdown',
    db_formats_title: 'Converted Source Formats',
    db_recent_title: 'Recent Conversions',
    col_date: 'Date',
    col_file: 'File',
    col_folder: 'Folder',
    col_res: 'Resolution',
    col_size: 'Size',
    col_codecs_dir: 'Source → Target',
    col_status: 'Status',
    col_orig_final: 'Original → Final',
    col_saved: 'Saved',
    adv_title: '🧪 Hardware Diagnostic & Recommendations for this PC',
    adv_sub: 'Quickly benchmarks your encoders (speed, file size, and real VMAF score on a 4s 1080p clip).',
    adv_btn: '🧪 Test this PC & Recommend',
    adv_hint: 'Click "Test this PC & Recommend" to measure real performance on this machine (~10 seconds).',
    cfg_restart_warn: '⚠ Saved to reforge.json. Listen address/port or PIN changes take effect on next Reforge restart.',
    cfg_sec1_title: '1. Default Encoding & Quality Profile',
    cfg_sec1_sub: 'Pre-fills "New Run" and applies automatically in local Express Mode.',
    btn_reload: '↻ Reload',
    cfg_encoder: 'Default video encoder',
    cfg_preset: 'Default quality preset',
    cfg_jobs: 'Max parallel jobs (1–8)',
    cfg_target_vmaf: 'Target VMAF (Auto-VMAF)',
    cfg_min_vmaf: 'Minimum VMAF floor',
    cfg_verify: 'Verify VMAF/SSIM quality after each encode',
    cfg_no_hwdec: 'Disable hardware input decoding (-hwaccel auto)',
    cfg_partial_hash: 'Fast partial hash (16 MB head/mid/tail)',
    cfg_sec2_title: '2. Terminal Wizard (TUI) & Default Output',
    cfg_out_drive: 'Default output drive',
    cfg_express: 'Express Mode in TUI (ask only for folder & output drive)',
    cfg_bypass: 'Ignore SQLite cache by default (Bypass)',
    cfg_force_hevc: 'Re-encode HEVC files by default',
    cfg_force_av1: 'Re-encode AV1 files by default',
    cfg_sec3_title: '3. PC Activity & Web Server',
    cfg_act_mode: 'Default PC activity mode',
    cfg_idle_mins: 'Idle delay before resuming 100% (min)',
    cfg_listen_addr: 'Web listen address / port (default 0.0.0.0:8300)',
    cfg_pin_lbl: 'Access PIN / Token',
    cfg_pin_ph: 'Leave empty to keep current',
    cfg_web_en: 'Enable Web server automatically',
    cfg_clear_pin: 'Clear existing PIN / Token',
    btn_save_cfg: '💾 Save to reforge.json',
    modal_cancel_title: '⚠ Cancel all running encodes now?',
    modal_cancel_body: 'Running FFmpeg processes will be stopped cleanly and temporary files removed without recording errors.',
    modal_keep_going: 'Keep encoding',
    modal_confirm_stop: 'Yes, cancel all',
    modal_auth_title: '🔒 Reforge Authentication',
    modal_auth_body: 'Enter the PIN or access token configured on the server.',
    btn_unlock: 'Unlock',
    no_dirs_added: 'No folders added.',
    no_subdirs: 'No subfolders.',
    kept_badge: '✓ Kept'
  }
};

let currentLang = localStorage.getItem('reforge_lang') || ((navigator.language || '').toLowerCase().startsWith('fr') ? 'fr' : 'en');
if (!I18N[currentLang]) currentLang = 'fr';
let cachedRuns = null;

function t(key) {
  return (I18N[currentLang] && I18N[currentLang][key]) || I18N.fr[key] || key;
}

function setLang(lang) {
  if (!I18N[lang]) return;
  currentLang = lang;
  localStorage.setItem('reforge_lang', lang);
  applyI18n();
  if (latestSnap) {
    lastQueueSig = '';
    renderSnapshot(latestSnap);
  }
  renderSelectedPaths();
  if (activeTab === 'runs') {
    if (cachedRuns) renderRunsList(cachedRuns);
    if (requestedRunId > 0) selectRun(requestedRunId);
  }
  if (activeTab === 'dashboard' && cachedDashboard) renderDashboardData(cachedDashboard);
}

function applyI18n() {
  const sel = document.getElementById('langSelect');
  if (sel) sel.value = currentLang;
  document.documentElement.lang = currentLang;
  document.querySelectorAll('[data-i18n]').forEach(el => {
    const k = el.getAttribute('data-i18n');
    if (k) el.textContent = t(k);
  });
  document.querySelectorAll('[data-i18n-placeholder]').forEach(el => {
    const k = el.getAttribute('data-i18n-placeholder');
    if (k) el.setAttribute('placeholder', t(k));
  });
  const btnSA = document.getElementById('btnStopAfter');
  const btnSN = document.getElementById('btnStopNow');
  if (btnSA) btnSA.textContent = t('btn_stop_after');
  if (btnSN) btnSN.textContent = t('btn_stop_now');
}

function fmtBytes(b) {
  if (!b || b <= 0) return '0 B';
  const u = ['B','KB','MB','GB','TB'];
  let i = 0, v = b;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return v.toFixed(i >= 2 ? 2 : 0) + ' ' + u[i];
}
function esc(s) {
  return String(s || '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}
function showToast(msg) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.style.display = 'block';
  clearTimeout(el._t);
  el._t = setTimeout(() => { el.style.display = 'none'; }, 3200);
}

// Hash-URL Tabs (#live, #launch, #runs, #runs/42, #dashboard, #config)
const validTabs = new Set(['live', 'launch', 'runs', 'dashboard', 'config']);

function switchTab(tab, opts) {
  if (!validTabs.has(tab)) tab = 'live';
  opts = opts || {};
  activeTab = tab;
  document.querySelectorAll('.tab-btn').forEach(b => b.classList.toggle('active', b.dataset.tab === tab));
  document.querySelectorAll('.tab-panel').forEach(p => p.classList.toggle('active', p.id === 'tab-' + tab));
  if (!opts.skipHash) {
    const targetHash = (tab === 'runs' && requestedRunId > 0) ? '#runs/' + requestedRunId : '#' + tab;
    if (window.location.hash !== targetHash) {
      history.replaceState(null, '', targetHash);
    }
  }
  if (tab === 'launch' && document.getElementById('drivePicker').options.length === 0) initLaunchTab();
  if (tab === 'runs') loadRuns();
  if (tab === 'dashboard') loadDashboard();
  if (tab === 'config') loadDefaultConfig();
  if (tab === 'live' && liveConcChart) liveConcChart.resize();
}

function syncFromHash() {
  const raw = (window.location.hash || '').replace(/^#/, '');
  if (!raw) {
    switchTab('live', { skipHash: true });
    return;
  }
  const parts = raw.split('/');
  const tab = validTabs.has(parts[0]) ? parts[0] : 'live';
  if (tab === 'runs' && parts[1]) {
    const rid = parseInt(parts[1], 10);
    if (rid > 0) requestedRunId = rid;
  }
  switchTab(tab, { skipHash: true });
}
window.addEventListener('hashchange', syncFromHash);

async function apiFetch(url, opts) {
  const t0 = performance.now();
  const res = await fetch(url, opts);
  const dt = Math.round(performance.now() - t0);
  if (dt >= 500) {
    console.warn('[Reforge Web] Slow request:', url, res.status, dt + 'ms');
  }
  if (res.status === 401) {
    document.getElementById('authModal').classList.add('open');
    throw new Error('Authentification requise');
  }
  return res;
}

async function checkAuthAndBoot() {
  applyI18n();
  syncFromHash();
  try {
    const r = await fetch('./api/auth/check');
    const d = await r.json();
    if (d.authRequired && !d.authenticated) {
      document.getElementById('authModal').classList.add('open');
      return;
    }
    bootRealtime();
  } catch (e) {
    bootRealtime();
  }
}

async function submitLogin() {
  const token = document.getElementById('authTokenInput').value;
  const r = await fetch('./api/auth/login', {
    method: 'POST',
    headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({token})
  });
  if (!r.ok) {
    showToast('Code PIN / Token invalide');
    return;
  }
  document.getElementById('authModal').classList.remove('open');
  bootRealtime();
}

let sseConnected = false;
let sseReconnectTimer = 0;
let sseWatchdogTimer = 0;
let fallbackPollTimer = 0;

function scheduleSSEReconnect() {
  if (sseReconnectTimer) return;
  sseReconnectTimer = setTimeout(() => {
    sseReconnectTimer = 0;
    bootRealtime();
  }, 3000);
}

function startFallbackPoll() {
  if (fallbackPollTimer) return;
  fallbackPollTimer = setInterval(async () => {
    if (sseConnected) return;
    try {
      const r = await apiFetch('./api/status');
      if (r.ok) {
        const d = await r.json();
        renderSnapshot(d);
      }
    } catch (_) {}
  }, 5000);
}

function stopFallbackPoll() {
  if (fallbackPollTimer) {
    clearInterval(fallbackPollTimer);
    fallbackPollTimer = 0;
  }
}

function resetSSEWatchdog() {
  if (sseWatchdogTimer) clearTimeout(sseWatchdogTimer);
  sseWatchdogTimer = setTimeout(() => {
    sseConnected = false;
    document.getElementById('hdrConn').textContent = t('conn_reconn');
    document.getElementById('hdrConn').style.color = '#fcd34d';
    startFallbackPoll();
    bootRealtime();
  }, 30000);
}

function bootRealtime() {
  if (evtSource) {
    evtSource.close();
    evtSource = null;
  }
  evtSource = new EventSource('./api/events');
  evtSource.addEventListener('status', e => {
    sseConnected = true;
    stopFallbackPoll();
    resetSSEWatchdog();
    document.getElementById('hdrConn').textContent = t('conn_live');
    document.getElementById('hdrConn').style.color = '#86efac';
    pendingSnap = JSON.parse(e.data);
    if (!snapRafId) {
      snapRafId = requestAnimationFrame(() => {
        snapRafId = 0;
        if (pendingSnap) renderSnapshot(pendingSnap);
      });
    }
  });
  evtSource.onerror = () => {
    sseConnected = false;
    document.getElementById('hdrConn').textContent = t('conn_reconn');
    document.getElementById('hdrConn').style.color = '#fcd34d';
    startFallbackPoll();
    if (evtSource && evtSource.readyState === EventSource.CLOSED) {
      scheduleSSEReconnect();
    }
  };
  resetSSEWatchdog();
}

function renderSnapshot(s) {
  latestSnap = s;
  document.getElementById('hdrVersion').textContent = 'v' + (s.version || '—');

  const stPill = document.getElementById('hdrState');
  const stTxt = document.getElementById('hdrStateTxt');
  const mapState = {
    idle: [t('state_idle'), 'pill-idle', false],
    setup: [t('state_setup'), 'pill-paused', true],
    running: [t('state_running'), 'pill-running', true],
    paused: [t('state_paused'), 'pill-paused', false],
    stopping_after_current: [t('state_stopping_after'), 'pill-stopping', true],
    stopping_now: [t('state_stopping_now'), 'pill-stopping', true],
    completed: [t('state_completed'), 'pill-completed', false]
  };
  const [label, cls, pulse] = mapState[s.state] || [s.state, 'pill-idle', false];
  stPill.className = 'pill ' + cls;
  stPill.querySelector('.dot').className = pulse ? 'dot dot-pulse' : 'dot';
  stTxt.textContent = label;

  let timerLabel = '⏱ ' + (s.elapsedText || '0s');
  if (s.globalEtaText) timerLabel += '  /  ETA ' + s.globalEtaText;
  document.getElementById('hdrTimer').textContent = timerLabel;

  // Run summary & controls
  const meta = s.runMeta || {};
  if (meta.encoder) {
    let info = meta.encoder + ' · ' + (meta.qualityPreset || 'balanced');
    if (meta.filmGrain > 0) info += ' · Grain: ' + meta.filmGrain;
    info += ' · Jobs: ' + (meta.parallelJobs || 1);
    if (meta.runId) info = 'Run #' + meta.runId + ' — ' + info;
    document.getElementById('liveRunSummary').textContent = info;
    document.getElementById('kpiEncoderLabel').textContent = meta.encoder;
  } else if (s.capabilities && s.capabilities.bestHevc) {
    document.getElementById('liveRunSummary').textContent = t('no_active_run');
    document.getElementById('kpiEncoderLabel').textContent = 'HEVC: ' + s.capabilities.bestHevc + ' · AV1: ' + s.capabilities.bestAv1;
  }

  const btnPR = document.getElementById('btnPauseResume');
  const btnSA = document.getElementById('btnStopAfter');
  const btnSN = document.getElementById('btnStopNow');
  btnPR.disabled = !s.canControl || s.state === 'stopping_after_current';
  btnSA.disabled = !s.canControl || s.state === 'stopping_after_current';
  btnSN.disabled = !s.canControl;
  if (s.state === 'paused') {
    btnPR.textContent = t('btn_resume');
    btnPR.className = 'btn btn-ok';
  } else {
    btnPR.textContent = t('btn_pause');
    btnPR.className = 'btn btn-warn';
  }

  // Global progress bar
  renderActivity(s.activity);
  const gWrap = document.getElementById('globalProgressWrap');
  if (s.totalFiles > 0) {
    gWrap.style.display = 'block';
    const gPct = Math.min(100, Math.round((s.doneFiles / s.totalFiles) * 100));
    document.getElementById('globalProgressRight').textContent =
      s.doneFiles + ' / ' + s.totalFiles + ' (' + fmtBytes(s.doneBytes) + ' / ' + fmtBytes(s.totalBytes) + ')';
    document.getElementById('globalProgressBar').style.width = gPct + '%';
  } else {
    gWrap.style.display = 'none';
  }

  // KPIs
  const st = s.stats || {};
  document.getElementById('kpiAnalyzed').textContent = st.filesAnalyzed || 0;
  document.getElementById('kpiSkipped').textContent = (st.filesSkipped || 0) + ' skipped';
  document.getElementById('kpiImproved').textContent = st.filesImproved || 0;
  document.getElementById('kpiDiscarded').textContent = (st.filesDiscarded || 0) + ' discarded · ' + (st.filesLowQuality || 0) + ' low VMAF';
  document.getElementById('kpiSaved').textContent = fmtBytes(st.savedBytes || 0);
  document.getElementById('kpiSavedSub').textContent =
    fmtBytes(st.originalBytes || 0) + ' → ' + fmtBytes(st.finalBytes || 0) + ' (' + (st.savedPct || 0).toFixed(1) + '%)';
  if (st.vmafCount > 0) {
    document.getElementById('kpiVmaf').textContent = st.avgVmaf.toFixed(1);
    document.getElementById('kpiVmafMin').textContent = 'Min: ' + st.minVmaf.toFixed(1) + ' (' + st.vmafCount + ')';
  } else {
    document.getElementById('kpiVmaf').textContent = '—';
    document.getElementById('kpiVmafMin').textContent = '—';
  }
  const errEl = document.getElementById('kpiErrors');
  errEl.textContent = st.filesErrored || 0;
  errEl.style.color = (st.filesErrored > 0) ? 'var(--err)' : 'var(--text)';

  // Active jobs — update in-place when job IDs match to keep DOM buttery smooth
  const jobs = s.jobs || [];
  document.getElementById('activeJobsCount').textContent = jobs.length;
  const jBox = document.getElementById('activeJobsList');
  if (jobs.length === 0) {
    if (jBox.dataset.sig !== 'empty') {
      jBox.dataset.sig = 'empty';
      jBox.innerHTML = '<div class="muted">' + esc(t('no_active_jobs')) + '</div>';
    }
  } else {
    const idSig = jobs.map(j => j.id).join(',');
    if (jBox.dataset.sig !== idSig) {
      jBox.dataset.sig = idSig;
      jBox.innerHTML = jobs.map(j =>
        '<div class="job-row" data-jid="' + j.id + '">' +
          '<div class="job-top">' +
            '<span class="job-name"><span class="muted">[' + j.fileNum + '/' + j.totalFiles + ']</span> ' + esc(j.label) + '</span>' +
            '<span class="job-meta"></span>' +
          '</div>' +
          '<div class="bar-wrap"><div class="bar-fill" style="width:0%"></div></div>' +
          '<div class="job-foot"><span class="j-pct">0%</span><span class="j-eta"></span></div>' +
        '</div>'
      ).join('');
    }
    jobs.forEach(j => {
      const row = jBox.querySelector('[data-jid="' + j.id + '"]');
      if (!row) return;
      const metaParts = [];
      if (j.heightP > 0) metaParts.push(j.heightP + 'p');
      if (j.stage) metaParts.push(j.stage);
      row.querySelector('.job-meta').textContent = metaParts.join(' · ');
      row.querySelector('.bar-fill').style.width = j.pct + '%';
      row.querySelector('.j-pct').textContent = j.pct + '%';
      row.querySelector('.j-eta').textContent = j.elapsedText + ' · ETA ' + j.etaText;
    });
  }

  // Live Concurrency rolling chart (30 min)
  const conc = s.concurrency || [];
  const concCard = document.getElementById('liveConcurrencyCard');
  if (conc.length > 0 && typeof echarts !== 'undefined') {
    concCard.style.display = 'block';
    liveConcChart = renderConcurrencyChart('chartLiveConcurrency', liveConcChart, conc);
  } else {
    concCard.style.display = 'none';
  }

  // Waiting Queue (files in current run + queued follow-up batches)
  const qCount = s.queueCount || 0;
  const qBytes = s.queueBytes || 0;
  document.getElementById('queueFilesCount').textContent = qCount;
  document.getElementById('queueBytesLabel').textContent = qBytes > 0 ? ' · ' + fmtBytes(qBytes) : '';

  const batches = s.queuedBatches || [];
  const qbBox = document.getElementById('queuedBatchesBox');
  const qbSub = document.getElementById('queueBatchesSub');
  if (batches.length > 0) {
    qbSub.style.display = 'block';
    qbSub.textContent = '+ ' + batches.length + ' batch(es)';
    qbBox.style.display = 'block';
    qbBox.innerHTML = batches.map(b => {
      const req = b.request || {};
      const pathsTxt = (req.paths || []).join(', ');
      return '<div class="job-row" style="padding:0.55rem 0.8rem; border-color:var(--accent);">' +
        '<div style="display:flex; justify-content:space-between; align-items:center; gap:0.5rem;">' +
          '<div><span class="badge b-av1">Batch #' + b.id + '</span> <strong>' + esc(pathsTxt) + '</strong> ' +
            '<span class="muted">(' + esc(req.encoder || 'auto') + ' · ' + esc(req.qualityPreset || 'balanced') + ')</span></div>' +
          '<button class="btn btn-sm btn-danger" onclick="removeQueuedBatch(' + b.id + ')">✕</button>' +
        '</div>' +
      '</div>';
    }).join('');
  } else {
    qbSub.style.display = 'none';
    qbBox.style.display = 'none';
    qbBox.innerHTML = '';
  }

  const qFiles = s.queueFiles || [];
  const btnMore = document.getElementById('btnShowAllQueue');
  btnMore.style.display = (qCount > qFiles.length) ? 'inline-flex' : 'none';
  if (qCount > qFiles.length) {
    btnMore.textContent = t('show_all_queue') + ' (' + qCount + ')';
  }
  if (!window._showingFullQueue) {
    renderQueueFilesTable(qFiles, qCount);
  }

  // Incremental Logs — append only new log lines so scrolling & text selection remain intact
  const logs = s.logs || [];
  const logBox = document.getElementById('liveLogBox');
  if (logs.length === 0) {
    if (lastLogSeq !== 0 || logBox.children.length === 0) {
      logBox.innerHTML = '<div class="muted">…</div>';
      lastLogSeq = 0;
    }
  } else {
    const latestSeq = logs[logs.length - 1].seq;
    if (latestSeq < lastLogSeq) {
      // New run reset seq counter
      logBox.innerHTML = '';
      lastLogSeq = 0;
    }
    if (latestSeq > lastLogSeq) {
      if (lastLogSeq === 0 && logBox.firstElementChild && logBox.firstElementChild.classList.contains('muted')) {
        logBox.innerHTML = '';
      }
      const frag = document.createDocumentFragment();
      for (let i = 0; i < logs.length; i++) {
        const l = logs[i];
        if (l.seq <= lastLogSeq) continue;
        const div = document.createElement('div');
        let cls = 'log-info';
        if (l.kind === 'kept' || l.text.includes('✓ KEPT')) cls = 'log-kept';
        else if (l.kind === 'discard' || l.text.includes('✗ DISCARD') || l.text.includes('LOW VMAF')) cls = 'log-discard';
        else if (l.kind === 'error' || l.text.includes('✗ FAILED') || l.text.includes('✗ ERROR')) cls = 'log-error';
        else if (l.kind === 'summary') cls = 'log-summary';
        div.className = 'log-line ' + cls;
        div.innerHTML = '<span class="log-time">' + esc(l.time) + '</span>' + esc(l.text);
        frag.appendChild(div);
      }
      logBox.appendChild(frag);
      while (logBox.children.length > 300) {
        logBox.removeChild(logBox.firstChild);
      }
      lastLogSeq = latestSeq;
      if (document.getElementById('chkAutoScroll').checked) {
        logBox.scrollTop = logBox.scrollHeight;
      }
    }
  }

  // Launch tab availability banner
  const banner = document.getElementById('launchBannerCard');
  const startBtn = document.getElementById('btnStartRun');
  const isBusy = ['setup','running','paused','stopping_after_current','stopping_now'].includes(s.state);
  if (!s.canStartRun) {
    banner.style.display = 'block';
    startBtn.disabled = true;
    document.getElementById('launchBannerText').textContent = 'Remote start unavailable.';
  } else if (isBusy) {
    banner.style.display = 'block';
    startBtn.disabled = false;
    startBtn.textContent = '➕ ' + t('queue_title');
    document.getElementById('launchBannerText').textContent =
      currentLang === 'en'
        ? 'An encode is running: submitting will queue these folders right after the current run.'
        : 'Un encodage est en cours : valider ce formulaire ajoutera automatiquement ces dossiers à la file d\'attente.';
  } else {
    banner.style.display = 'none';
    startBtn.disabled = false;
    startBtn.textContent = currentLang === 'en' ? '🚀 Start Encoding' : '🚀 Démarrer l\'encodage';
  }
}

function renderQueueFilesTable(qFiles, totalWaiting) {
  const qfBox = document.getElementById('queueFilesBox');
  if (!qFiles || qFiles.length === 0) {
    if (lastQueueSig !== 'empty') {
      lastQueueSig = 'empty';
      qfBox.innerHTML = '<div class="muted">' + esc(t('no_queue')) + '</div>';
    }
    window._showingFullQueue = false;
    return;
  }
  const sig = totalWaiting + '|' + qFiles.map(f => f.fileNum + ':' + f.status + ':' + (f.pct || 0) + ':' + (f.stage || '')).join(';');
  if (sig === lastQueueSig) return;
  lastQueueSig = sig;

  qfBox.innerHTML = '<div class="table-wrap"><table><thead><tr>' +
    '<th>#</th><th>' + esc(t('col_status')) + '</th><th>' + esc(t('col_folder')) + '</th><th>' + esc(t('col_file')) + '</th><th>' + esc(t('col_res')) + '</th><th>' + esc(t('col_size')) + '</th>' +
    '</tr></thead><tbody>' +
    qFiles.map(f => {
      let badge = '<span class="badge">' + esc(t('status_pending')) + '</span>';
      let rowCls = '';
      if (f.status === 'active') {
        rowCls = ' class="row-active"';
        badge = '<span class="badge b-av1">' + esc(t('status_active')) + (f.pct > 0 ? ' · ' + f.pct + '%' : '') + '</span>';
      } else if (f.status === 'ready') {
        badge = '<span class="badge b-ok">' + esc(t('status_ready')) + (f.detail ? ' (' + esc(f.detail) + ')' : '') + '</span>';
      } else if (f.status === 'analyzing') {
        badge = '<span class="badge b-hevc">' + esc(t('status_analyzing')) + '</span>';
      }
      return '<tr' + rowCls + '>' +
        '<td class="muted">' + f.fileNum + '</td>' +
        '<td>' + badge + '</td>' +
        '<td class="muted">' + esc(f.folder || '') + '</td>' +
        '<td>' + esc(f.name) + (f.status === 'active' && f.stage ? ' <span class="muted">(' + esc(f.stage) + ')</span>' : '') + '</td>' +
        '<td>' + (f.heightP > 0 ? f.heightP + 'p' : '—') + '</td>' +
        '<td>' + fmtBytes(f.sizeBytes) + '</td>' +
      '</tr>';
    }).join('') +
    (totalWaiting > qFiles.length ? '<tr><td colspan="6" class="muted">… +' + (totalWaiting - qFiles.length) + '</td></tr>' : '') +
    '</tbody></table></div>';
}

function renderConcurrencyChart(domId, existingChart, samples) {
  const el = document.getElementById(domId);
  if (!el || typeof echarts === 'undefined') return existingChart;
  const chart = existingChart || echarts.init(el);
  const times = samples.map(p => (p.ts || '').slice(11, 19) || p.ts);
  const activeVals = samples.map(p => p.activeWorkers || 0);
  const maxVals = samples.map(p => p.maxWorkers || 1);
  const states = samples.map(p => p.activityState || 'full');

  chart.setOption({
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#131826',
      borderColor: '#28324e',
      textStyle: { color: '#e5e7eb' },
      formatter: function(params) {
        if (!params || !params.length) return '';
        const idx = params[0].dataIndex;
        const st = states[idx] || 'full';
        return '<strong>' + esc(times[idx]) + '</strong> (' + esc(st) + ')<br/>' +
          esc(t('conc_chart_active')) + ': <strong>' + activeVals[idx] + '</strong><br/>' +
          esc(t('conc_chart_max')) + ': ' + maxVals[idx];
      }
    },
    grid: { left: 36, right: 16, top: 14, bottom: 26 },
    xAxis: { type: 'category', data: times, axisLabel: { color: '#8b95b0', fontSize: 10 }, axisLine: { lineStyle: { color: '#28324e' } } },
    yAxis: { type: 'value', minInterval: 1, min: 0, axisLabel: { color: '#8b95b0', fontSize: 10 }, splitLine: { lineStyle: { color: '#1f293d' } } },
    series: [
      {
        name: t('conc_chart_active'),
        type: 'line',
        step: 'end',
        data: activeVals,
        symbol: 'none',
        lineStyle: { color: '#a78bfa', width: 2 },
        areaStyle: { color: 'rgba(124, 58, 237, 0.22)' }
      },
      {
        name: t('conc_chart_max'),
        type: 'line',
        step: 'end',
        data: maxVals,
        symbol: 'none',
        lineStyle: { color: '#38bdf8', width: 1.5, type: 'dashed' }
      }
    ]
  }, true);
  return chart;
}

async function loadFullQueue() {
  try {
    const r = await apiFetch('./api/queue');
    const d = await r.json();
    window._showingFullQueue = true;
    lastQueueSig = '';
    renderQueueFilesTable(d.files || [], (d.files || []).length);
    document.getElementById('btnShowAllQueue').style.display = 'none';
  } catch (e) {
    showToast(e.message);
  }
}

async function removeQueuedBatch(id) {
  try {
    const r = await apiFetch('./api/queue/remove', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({id})
    });
    if (!r.ok) showToast('Failed to remove batch');
  } catch (e) {
    showToast(e.message);
  }
}

function renderActivity(a) {
  if (!a) return;
  const modeSel = document.getElementById('actMode');
  const idleInp = document.getElementById('actIdle');
  if (document.activeElement !== modeSel && !modeSel._dirty) modeSel.value = a.mode || 'eco';
  if (document.activeElement !== idleInp && !idleInp._dirty && a.idleMinutes > 0) idleInp.value = a.idleMinutes;

  const badge = document.getElementById('actBadge');
  const txt = document.getElementById('actBadgeTxt');
  const detail = document.getElementById('actDetail');
  let label, cls;
  if (!a.supported) {
    label = t('act_unavail'); cls = 'pill-idle';
  } else if (a.effective === 'auto_paused') {
    label = t('act_auto_paused'); cls = 'pill-paused';
  } else if (a.effective === 'eco_throttled') {
    label = t('act_eco'); cls = 'pill-paused';
  } else if (a.userActive) {
    label = t('act_active_off'); cls = 'pill-running';
  } else {
    label = t('act_idle'); cls = 'pill-running';
  }
  badge.className = 'pill ' + cls;
  txt.textContent = label;
  const idleS = a.idleSeconds || 0;
  const idleTxt = idleS >= 60 ? Math.floor(idleS / 60) + ' min ' + (idleS % 60) + ' s' : idleS + ' s';
  detail.textContent = (currentLang === 'en' ? 'Last input: ' : 'Dernière activité clavier/souris il y a ') + idleTxt +
    (currentLang === 'en' ? ' — idle threshold: ' : ' — seuil : ') + (a.idleMinutes || 3) + ' min';
}

['actMode', 'actIdle'].forEach(id => {
  const el = document.getElementById(id);
  el.addEventListener('input', () => { el._dirty = true; });
});

async function applyActivityMode() {
  const modeSel = document.getElementById('actMode');
  const idleInp = document.getElementById('actIdle');
  const idle = Math.max(1, Math.min(120, parseInt(idleInp.value, 10) || 3));
  try {
    const r = await apiFetch('./api/activity', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({mode: modeSel.value, idleMinutes: idle})
    });
    const d = await r.json();
    if (!r.ok) { showToast(d.error || 'Impossible de changer le mode'); return; }
    modeSel._dirty = false;
    idleInp._dirty = false;
    renderActivity(d);
    showToast('Mode d\'activité PC appliqué : ' + modeSel.options[modeSel.selectedIndex].text);
  } catch (e) {
    showToast(e.message);
  }
}

async function sendControl(action) {
  try {
    const r = await apiFetch('./api/control', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({action})
    });
    const d = await r.json();
    if (!r.ok) showToast(d.error || 'Action refusée');
  } catch (e) {
    showToast(e.message);
  }
}
function openCancelModal() { document.getElementById('cancelModal').classList.add('open'); }
function closeCancelModal() { document.getElementById('cancelModal').classList.remove('open'); }
function confirmStopNow() { closeCancelModal(); sendControl('stop_now'); }

// ── Remote Folder Picker & Start Run ─────────────────────────────────────────

async function initLaunchTab() {
  onEncoderChange();
  try {
    const r = await apiFetch('./api/fs/drives');
    const drives = await r.json();
    const dp = document.getElementById('drivePicker');
    const outSel = document.getElementById('cfgOutputDrive');
    dp.innerHTML = '';
    outSel.innerHTML = '<option value="">Même disque que la source (&lt;Drive&gt;:\\REFORGED)</option>';
    drives.forEach(d => {
      const o1 = document.createElement('option');
      o1.value = d.root; o1.textContent = d.label || d.root;
      dp.appendChild(o1);
      const o2 = document.createElement('option');
      o2.value = d.root; o2.textContent = d.label || d.root;
      outSel.appendChild(o2);
    });
    if (drives.length > 0) browsePath(drives[0].root);
    await loadDefaultConfig(true);
  } catch (e) {
    showToast(e.message);
  }
}

async function loadDefaultConfig(prefillLaunchOnly) {
  try {
    const [cfgRes, drvRes] = await Promise.all([apiFetch('./api/config'), apiFetch('./api/fs/drives')]);
    if (!cfgRes.ok) return;
    const c = await cfgRes.json();
    const drives = drvRes.ok ? await drvRes.json() : [];

    // Pre-fill New Run tab with saved defaults
    if (c.videoEncoder) document.getElementById('cfgEncoder').value = c.videoEncoder;
    if (c.qualityPreset) document.getElementById('cfgPreset').value = c.qualityPreset;
    document.getElementById('cfgFilmGrain').value = String(c.av1FilmGrain || 0);
    document.getElementById('cfgJobs').value = (c.maxParallelJobs && c.maxParallelJobs > 1) ? c.maxParallelJobs : 0;
    document.getElementById('cfgTargetVmaf').value = c.targetVmaf || 95;
    document.getElementById('cfgMinVmaf').value = c.minVmaf || 92;
    document.getElementById('cfgForceHevc').checked = !!c.forceHevcByDefault;
    document.getElementById('cfgForceAv1').checked = !!c.forceAv1ByDefault;
    document.getElementById('cfgBypass').checked = !!c.bypassByDefault;
    document.getElementById('cfgNoVerify').checked = !c.verifyQuality;
    const launchOut = document.getElementById('cfgOutputDrive');
    if (c.defaultOutputDrive && c.defaultOutputDrive !== 'same') {
      launchOut.value = c.defaultOutputDrive;
    } else {
      launchOut.value = '';
    }
    onEncoderChange();
    if (prefillLaunchOnly) return;

    // Populate Config tab
    const defOut = document.getElementById('defOutputDrive');
    defOut.innerHTML = '<option value="">Demander dans le terminal (TUI)</option>' +
      '<option value="same">Même disque que la source (&lt;Drive&gt;:\\REFORGED)</option>';
    drives.forEach(d => {
      const opt = document.createElement('option');
      opt.value = d.root;
      opt.textContent = d.label || d.root;
      defOut.appendChild(opt);
    });
    defOut.value = c.defaultOutputDrive || '';

    document.getElementById('defEncoder').value = c.videoEncoder || 'auto';
    document.getElementById('defPreset').value = c.qualityPreset || 'auto_vmaf';
    document.getElementById('defFilmGrain').value = c.av1FilmGrain || 0;
    document.getElementById('defJobs').value = c.maxParallelJobs || 1;
    document.getElementById('defTargetVmaf').value = c.targetVmaf || 95;
    document.getElementById('defMinVmaf').value = c.minVmaf || 92;
    document.getElementById('defVerifyQuality').checked = !!c.verifyQuality;
    document.getElementById('defDisableHwDecode').checked = !!c.disableHwDecode;
    document.getElementById('defPartialHash').checked = !!c.usePartialHash;
    document.getElementById('defExpressSetup').checked = !!c.expressSetup;
    document.getElementById('defBypass').checked = !!c.bypassByDefault;
    document.getElementById('defForceHevc').checked = !!c.forceHevcByDefault;
    document.getElementById('defForceAv1').checked = !!c.forceAv1ByDefault;
    document.getElementById('defActivityMode').value = c.activityMode || 'eco';
    document.getElementById('defIdleMinutes').value = c.idleMinutes || 3;
    document.getElementById('defWebEnabled').checked = !!c.webEnabled;
    document.getElementById('defWebListenAddr').value = c.webListenAddr || '0.0.0.0:8300';
    document.getElementById('defNewAuthToken').value = '';
    document.getElementById('defClearAuthToken').checked = false;
    document.getElementById('defAuthStatus').textContent = c.hasAuthToken ? '(PIN configuré)' : '(aucun PIN)';
  } catch (e) {
    showToast(e.message);
  }
}

async function saveDefaultConfig() {
  const payload = {
    videoEncoder: document.getElementById('defEncoder').value,
    qualityPreset: document.getElementById('defPreset').value,
    av1FilmGrain: parseInt(document.getElementById('defFilmGrain').value, 10) || 0,
    maxParallelJobs: parseInt(document.getElementById('defJobs').value, 10) || 1,
    targetVmaf: parseFloat(document.getElementById('defTargetVmaf').value) || 95,
    minVmaf: parseFloat(document.getElementById('defMinVmaf').value) || 92,
    verifyQuality: document.getElementById('defVerifyQuality').checked,
    disableHwDecode: document.getElementById('defDisableHwDecode').checked,
    usePartialHash: document.getElementById('defPartialHash').checked,
    expressSetup: document.getElementById('defExpressSetup').checked,
    defaultOutputDrive: document.getElementById('defOutputDrive').value,
    bypassByDefault: document.getElementById('defBypass').checked,
    forceHevcByDefault: document.getElementById('defForceHevc').checked,
    forceAv1ByDefault: document.getElementById('defForceAv1').checked,
    activityMode: document.getElementById('defActivityMode').value,
    idleMinutes: Math.max(1, Math.min(120, parseInt(document.getElementById('defIdleMinutes').value, 10) || 3)),
    webEnabled: document.getElementById('defWebEnabled').checked,
    webListenAddr: document.getElementById('defWebListenAddr').value.trim(),
    newAuthToken: document.getElementById('defNewAuthToken').value,
    clearAuthToken: document.getElementById('defClearAuthToken').checked
  };
  try {
    const r = await apiFetch('./api/config', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(payload)
    });
    const d = await r.json();
    if (!r.ok) { showToast(d.error || 'Erreur lors de la sauvegarde'); return; }
    document.getElementById('cfgRestartBanner').style.display = d.restartRequired ? 'block' : 'none';
    await loadDefaultConfig(false);
    showToast('Configuration par défaut enregistrée dans reforge.json');
  } catch (e) {
    showToast(e.message);
  }
}

let lastAdvisorReport = null;

async function runPCAdvisor() {
  const btn = document.getElementById('btnRunAdvisor');
  const box = document.getElementById('advisorResultBox');
  btn.disabled = true;
  btn.textContent = '⏳ Test en cours (~10s)…';
  box.innerHTML = '<div class="muted">Génération du clip 1080p, encodage GPU/CPU et mesure VMAF en cours…</div>';
  try {
    const r = await apiFetch('./api/advisor/run', { method: 'POST' });
    const d = await r.json();
    if (!r.ok) {
      box.innerHTML = '<div class="muted" style="color:var(--err);">Erreur : ' + esc(d.error || 'échec du test') + '</div>';
      return;
    }
    lastAdvisorReport = d;
    const rows = (d.results || []).map(res => {
      if (res.error) {
        return '<tr><td>' + esc(res.label) + '</td><td colspan="4" style="color:var(--err);">' + esc(res.error) + '</td></tr>';
      }
      const diff = res.sizeVsHevcPct ? (res.sizeVsHevcPct < 0 ? res.sizeVsHevcPct.toFixed(0) + '% vs HEVC' : '+' + res.sizeVsHevcPct.toFixed(0) + '% vs HEVC') : 'Référence';
      return '<tr>' +
        '<td><strong>' + esc(res.encoder) + '</strong> <span class="badge ' + (res.kind === 'GPU' ? 'b-hevc' : 'b-av1') + '">' + esc(res.kind) + '</span></td>' +
        '<td>' + res.fps.toFixed(1) + ' fps (' + res.speedX.toFixed(1) + '×)</td>' +
        '<td>' + fmtBytes(res.outputBytes) + ' <span class="muted">(' + diff + ')</span></td>' +
        '<td>' + (res.vmaf > 0 ? res.vmaf.toFixed(1) : '—') + '</td>' +
        '<td>' + res.parallelJobs + ' job(s)</td>' +
      '</tr>';
    }).join('');

    const cards = (d.recommendations || []).map((rec, idx) =>
      '<div class="job-row" style="margin-top:0.65rem; border-color:var(--accent);">' +
        '<div style="display:flex; justify-content:space-between; align-items:center; gap:0.75rem; flex-wrap:wrap;">' +
          '<div>' +
            '<div style="font-weight:700;">' + esc(rec.title) + '</div>' +
            '<div class="muted">' + esc(rec.subtitle) + '</div>' +
            '<div style="font-size:0.82rem; color:var(--ok); margin-top:0.2rem;">' + esc(rec.summary) + '</div>' +
          '</div>' +
          '<button class="btn btn-sm btn-primary" onclick="applyAdvisorRec(' + idx + ')">✓ Appliquer ce profil</button>' +
        '</div>' +
      '</div>'
    ).join('');

    box.innerHTML =
      '<div class="muted" style="margin-bottom:0.55rem;">CPU : ' + d.cpuCores + ' threads · Test effectué en ' + (d.durationMs / 1000).toFixed(1) + ' s</div>' +
      '<div class="table-wrap"><table><thead><tr><th>Encodeur</th><th>Vitesse</th><th>Taille (4s 1080p)</th><th>VMAF</th><th>Parallélisme</th></tr></thead><tbody>' + rows + '</tbody></table></div>' +
      cards;
  } catch (e) {
    box.innerHTML = '<div class="muted" style="color:var(--err);">Erreur : ' + esc(e.message) + '</div>';
  } finally {
    btn.disabled = false;
    btn.textContent = '🧪 Tester ce PC & Recommander';
  }
}

function applyAdvisorRec(idx) {
  if (!lastAdvisorReport || !lastAdvisorReport.recommendations || !lastAdvisorReport.recommendations[idx]) return;
  const rec = lastAdvisorReport.recommendations[idx];
  document.getElementById('defEncoder').value = rec.encoder;
  document.getElementById('defPreset').value = rec.qualityPreset;
  document.getElementById('defTargetVmaf').value = rec.targetVmaf;
  document.getElementById('defMinVmaf').value = rec.minVmaf;
  document.getElementById('defFilmGrain').value = rec.filmGrain;
  document.getElementById('defJobs').value = rec.parallelJobs;
  document.getElementById('defVerifyQuality').checked = true;
  saveDefaultConfig();
}

async function browsePath(path) {
  if (!path) return;
  try {
    const r = await apiFetch('./api/fs/list?path=' + encodeURIComponent(path));
    const d = await r.json();
    if (!r.ok) { showToast(d.error || 'Impossible de lire ce dossier'); return; }
    currentDirPath = d.path;
    currentDirParent = d.parent || '';
    document.getElementById('currentBrowsePath').textContent = d.path;
    document.getElementById('currentBrowseVideos').textContent =
      d.directVideoFiles > 0 ? ' — ' + d.directVideoFiles + ' vidéo(s) directe(s) (' + fmtBytes(d.directVideoBytes) + ')' : '';
    const box = document.getElementById('dirList');
    if (!d.subdirs || d.subdirs.length === 0) {
      box.innerHTML = '<div class="muted" style="padding:0.6rem;">' + esc(t('no_subdirs')) + '</div>';
    } else {
      box.innerHTML = d.subdirs.map(sub =>
        '<div class="dir-item" onclick="browsePath(' + JSON.stringify(sub.path).replace(/"/g, '&quot;') + ')">' +
          '<span>📁 ' + esc(sub.name) + '</span>' +
          '<button class="btn btn-sm" onclick="event.stopPropagation(); addPath(' + JSON.stringify(sub.path).replace(/"/g, '&quot;') + ')">+ ' + esc(t('btn_add')) + '</button>' +
        '</div>'
      ).join('');
    }
  } catch (e) {
    showToast(e.message);
  }
}
function browseUp() { if (currentDirParent) browsePath(currentDirParent); }
function addCurrentPath() { if (currentDirPath) addPath(currentDirPath); }
function addManualPath() {
  const inp = document.getElementById('manualPathInput');
  const v = inp.value.trim();
  if (v) { addPath(v); inp.value = ''; }
}
function addPath(p) {
  if (!selectedPaths.includes(p)) {
    selectedPaths.push(p);
    renderSelectedPaths();
  }
}
function removePath(idx) {
  selectedPaths.splice(idx, 1);
  renderSelectedPaths();
}
function renderSelectedPaths() {
  document.getElementById('selPathsCount').textContent = selectedPaths.length;
  const ul = document.getElementById('selectedPathsList');
  if (selectedPaths.length === 0) {
    ul.innerHTML = '<div class="muted" style="padding:0.5rem;">' + esc(t('no_dirs_added')) + '</div>';
    return;
  }
  ul.innerHTML = selectedPaths.map((p, i) =>
    '<li><span>' + esc(p) + '</span><button class="btn btn-sm btn-danger" onclick="removePath(' + i + ')">✕</button></li>'
  ).join('');
}
function onEncoderChange() {
  const enc = document.getElementById('cfgEncoder').value;
  const showGrain = (enc === 'libsvtav1' || enc === 'auto_av1');
  document.getElementById('fieldFilmGrain').style.opacity = showGrain ? '1' : '0.4';
}

async function startRemoteRun() {
  if (selectedPaths.length === 0) {
    showToast('Ajoutez au moins un dossier à convertir');
    return;
  }
  const payload = {
    paths: selectedPaths,
    encoder: document.getElementById('cfgEncoder').value,
    qualityPreset: document.getElementById('cfgPreset').value,
    filmGrain: parseInt(document.getElementById('cfgFilmGrain').value, 10) || 0,
    parallelJobs: parseInt(document.getElementById('cfgJobs').value, 10) || 0,
    outputDrive: document.getElementById('cfgOutputDrive').value,
    targetVmaf: parseFloat(document.getElementById('cfgTargetVmaf').value) || 95.0,
    minVmaf: parseFloat(document.getElementById('cfgMinVmaf').value) || 92.0,
    forceHevc: document.getElementById('cfgForceHevc').checked,
    forceAv1: document.getElementById('cfgForceAv1').checked,
    bypass: document.getElementById('cfgBypass').checked,
    noVerify: document.getElementById('cfgNoVerify').checked,
    dryRun: document.getElementById('cfgDryRun').checked
  };
  try {
    const r = await apiFetch('./api/runs/start', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(payload)
    });
    const d = await r.json();
    if (!r.ok) {
      showToast(d.error || 'Impossible de lancer le run');
      return;
    }
    selectedPaths = [];
    renderSelectedPaths();
    showToast(d.queued ? 'Ajouté à la file d\'attente !' : 'Encodage démarré !');
    document.querySelector('[data-tab="live"]').click();
  } catch (e) {
    showToast(e.message);
  }
}

// ── Runs History Tab ─────────────────────────────────────────────────────────

function folderLabel(paths) {
  if (!paths || !paths.length) return '';
  if (paths.length === 1) return paths[0];
  return paths[0] + ' (+' + (paths.length - 1) + ')';
}

function parentFolderOf(p) {
  if (!p) return '';
  const idx = Math.max(p.lastIndexOf('\\'), p.lastIndexOf('/'));
  return idx > 0 ? p.slice(0, idx) : '';
}

function renderRunsList(runs) {
  const pane = document.getElementById('runsListPane');
  if (!runs || runs.length === 0) {
    pane.innerHTML = '<div class="muted">' + esc(t('runs_none')) + '</div>';
    return;
  }
  pane.innerHTML = runs.map(run => {
    const saved = (run.OriginalBytes || 0) - (run.ConvertedBytes || 0);
    const pct = run.OriginalBytes > 0 ? ((saved / run.OriginalBytes) * 100).toFixed(1) + '%' : '0%';
    const isAv1 = (run.Encoder || '').includes('av1');
    const badge = '<span class="badge ' + (isAv1 ? 'b-av1' : 'b-hevc') + '">' + esc(run.Encoder || 'auto') + '</span>';
    const pj = run.ParallelJobs > 0 ? ' · ' + run.ParallelJobs + ' threads' : '';
    const fld = folderLabel(run.SourcePaths);
    const activeCls = (requestedRunId === run.ID) ? ' active' : '';
    return '<div class="run-card' + activeCls + '" id="rcard-' + run.ID + '" onclick="selectRun(' + run.ID + ')">' +
      '<div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:0.25rem;">' +
        '<strong>Run #' + run.ID + '</strong>' + badge +
      '</div>' +
      '<div class="muted">' + esc((run.StartedAt || '').replace('T',' ').replace('Z','')) + pj + '</div>' +
      (fld ? '<div class="muted" style="font-size:0.78rem; margin-top:0.2rem; word-break:break-all;">📁 ' + esc(fld) + '</div>' : '') +
      '<div style="font-size:0.8rem; margin-top:0.25rem;">' +
        (run.AttachedTotal || run.FileCount || 0) + ' ' + esc(t('runs_files_word')) + ' · ' + esc(t('runs_gain_word')) + ': <strong style="color:var(--ok)">' + fmtBytes(saved > 0 ? saved : 0) + ' (' + pct + ')</strong>' +
      '</div>' +
    '</div>';
  }).join('');
}

async function loadRuns() {
  try {
    const r = await apiFetch('./api/runs?limit=100');
    const runs = await r.json();
    cachedRuns = runs || [];
    renderRunsList(cachedRuns);
    if (cachedRuns.length > 0) {
      const targetId = (requestedRunId > 0 && cachedRuns.some(x => x.ID === requestedRunId)) ? requestedRunId : cachedRuns[0].ID;
      selectRun(targetId);
    }
  } catch (e) {
    showToast(e.message);
  }
}

async function selectRun(id) {
  requestedRunId = id;
  if (activeTab === 'runs') {
    const h = '#runs/' + id;
    if (window.location.hash !== h) history.replaceState(null, '', h);
  }
  document.querySelectorAll('.run-card').forEach(el => el.classList.remove('active'));
  const card = document.getElementById('rcard-' + id);
  if (card) card.classList.add('active');

  const runMeta = (cachedRuns || []).find(x => x.ID === id);
  const detail = document.getElementById('runDetailPane');
  detail.innerHTML = '<div class="muted">Run #' + id + '…</div>';
  try {
    const [filesRes, concRes] = await Promise.all([
      apiFetch('./api/runs/' + id + '/files'),
      apiFetch('./api/runs/' + id + '/concurrency')
    ]);
    const files = await filesRes.json();
    const samples = concRes.ok ? await concRes.json() : [];

    let metaHTML = '';
    if (runMeta && runMeta.SourcePaths && runMeta.SourcePaths.length > 0) {
      const sortedPaths = runMeta.SourcePaths.slice().sort((a, b) => {
        const al = a.toLowerCase(), bl = b.toLowerCase();
        return al < bl ? -1 : (al > bl ? 1 : 0);
      });
      metaHTML = '<div class="card" style="padding:0.65rem 0.9rem; margin-bottom:0.75rem;">' +
        '<div style="font-size:0.8rem; color:var(--muted); margin-bottom:0.35rem; font-weight:600;">📁 ' + esc(t('runs_folders_lbl')) + ' (' + sortedPaths.length + ')</div>' +
        '<div style="max-height:115px; overflow-y:auto; display:flex; flex-direction:column; gap:0.15rem;">' +
        sortedPaths.map(p => '<div style="font-size:0.82rem; word-break:break-all;"><code>' + esc(p) + '</code></div>').join('') +
        '</div></div>';
    }

    let concHTML = '<div class="card" style="padding:0.75rem 0.9rem; margin-bottom:0.85rem;">' +
      '<div class="card-title" style="font-size:0.86rem; margin-bottom:0.35rem;">🧵 ' + esc(t('conc_chart_active')) + ' / ' + esc(t('conc_chart_max')) + '</div>';
    if (samples && samples.length > 0) {
      concHTML += '<div class="chart-box" id="chartRunConcurrency" style="height:175px;"></div></div>';
    } else {
      concHTML += '<div class="muted">' + esc(t('conc_no_samples')) + '</div></div>';
    }

    if (!files || files.length === 0) {
      detail.innerHTML = metaHTML + concHTML + '<div class="muted">' + esc(t('runs_no_files')) + '</div>';
    } else {
      // Group files by parent folder (consistent with TUI runs browser)
      const groups = [];
      const groupMap = {};
      files.forEach(f => {
        const dir = parentFolderOf(f.SourcePath) || f.DriveRoot || '—';
        if (!groupMap[dir]) {
          groupMap[dir] = { dir, files: [], orig: 0, final: 0, kept: 0, errs: 0 };
          groups.push(groupMap[dir]);
        }
        const g = groupMap[dir];
        g.files.push(f);
        const origSz = f.OriginalSize || 0;
        g.orig += origSz;
        if (f.Error) {
          g.errs++;
          g.final += origSz;
        } else if (f.ConvertedSize > 0 && !f.Note) {
          g.kept++;
          g.final += f.ConvertedSize;
        } else {
          g.final += origSz;
        }
      });
      groups.sort((a, b) => {
        const al = a.dir.toLowerCase(), bl = b.dir.toLowerCase();
        return al < bl ? -1 : (al > bl ? 1 : 0);
      });

      const defaultCollapsed = groups.length > 1;
      const tbodyHTML = groups.map((g, gi) => {
        const saved = Math.max(0, g.orig - g.final);
        const pct = g.orig > 0 ? (saved / g.orig * 100) : 0;
        const savedHTML = saved > 0
          ? '<span style="color:var(--ok); font-weight:600;">' + esc(t('runs_saved_lbl')) + ' : ' + fmtBytes(saved) + ' (' + pct.toFixed(1) + '%)</span>'
          : '<span>' + esc(t('runs_saved_lbl')) + ' : 0 B (0.0%)</span>';
        const errHTML = g.errs > 0 ? ' · <span style="color:var(--err);">' + g.errs + ' err</span>' : '';
        const cls = defaultCollapsed ? ' collapsed' : '';
        const hdr = '<tr class="run-folder-hdr' + cls + '" data-grp="' + gi + '" onclick="toggleRunFolder(' + gi + ')">' +
          '<td colspan="6"><div class="run-folder-hdr-inner">' +
          '<div style="font-weight:600; color:var(--accent-light); word-break:break-all;">' +
          '<span class="run-folder-caret">▾</span>📁 ' + esc(g.dir) + ' <span class="muted">(' + g.files.length + ')</span></div>' +
          '<div class="run-folder-stats">' + fmtBytes(g.orig) + ' → ' + fmtBytes(g.final) + ' · ' + savedHTML + errHTML + '</div>' +
          '</div></td></tr>';
        const rows = g.files.map(f => {
          const name = (f.SourcePath || f.FileHash || '').split(/[\\/]/).pop();
          let stBadge = '<span class="badge b-ok">' + esc(t('kept_badge')) + '</span>';
          if (f.Error) stBadge = '<span class="badge b-err">✗ ' + esc(f.Error) + '</span>';
          else if (f.Note === 'not_beneficial' || f.Note === 'low_quality') stBadge = '<span class="badge b-warn">~ ' + esc(f.Note) + '</span>';
          else if (f.Note) stBadge = '<span class="badge">= ' + esc(f.Note) + '</span>';
          const codecs = esc((f.SourceCodec || '?') + (f.TargetCodec ? ' → ' + f.TargetCodec.toUpperCase() : ''));
          const crf = f.EffectiveCRF > 0 ? 'q=' + f.EffectiveCRF : '—';
          const vmaf = f.VMAFScore > 0 ? f.VMAFScore.toFixed(1) : '—';
          const sizes = f.ConvertedSize > 0 && !f.Note && !f.Error
            ? fmtBytes(f.OriginalSize) + ' → ' + fmtBytes(f.ConvertedSize)
            : fmtBytes(f.OriginalSize);
          return '<tr class="run-file-row' + cls + '" data-grp="' + gi + '"><td>' + stBadge + '</td><td>' + esc(name) + '</td><td>' + codecs + '</td><td>' + crf + '</td><td>' + vmaf + '</td><td>' + sizes + '</td></tr>';
        }).join('');
        return hdr + rows;
      }).join('');

      const barHTML = '<div class="run-folder-bar">' +
        '<div class="muted" style="font-size:0.8rem;">📁 ' + groups.length + ' ' + esc(t('runs_folders_lbl')) + ' · ' + files.length + ' ' + esc(t('runs_files_word')) + '</div>' +
        '<div class="controls-bar">' +
        '<button class="btn btn-sm" onclick="setAllRunFolders(false)">' + esc(t('runs_expand_all')) + '</button>' +
        '<button class="btn btn-sm" onclick="setAllRunFolders(true)">' + esc(t('runs_collapse_all')) + '</button>' +
        '</div></div>';

      detail.innerHTML = metaHTML + concHTML + barHTML + '<div class="table-wrap"><table><thead><tr>' +
        '<th>' + esc(t('col_status')) + '</th><th>' + esc(t('col_file')) + '</th><th>Codecs</th><th>CRF</th><th>VMAF</th><th>' + esc(t('col_size')) + '</th>' +
        '</tr></thead><tbody>' + tbodyHTML + '</tbody></table></div>';
    }
    if (samples && samples.length > 0) {
      runConcChart = null;
      runConcChart = renderConcurrencyChart('chartRunConcurrency', null, samples);
    }
  } catch (e) {
    detail.innerHTML = '<div class="muted">Error: ' + esc(e.message) + '</div>';
  }
}

function toggleRunFolder(gi) {
  const hdr = document.querySelector('#runDetailPane tr.run-folder-hdr[data-grp="' + gi + '"]');
  if (!hdr) return;
  const collapse = !hdr.classList.contains('collapsed');
  hdr.classList.toggle('collapsed', collapse);
  document.querySelectorAll('#runDetailPane tr.run-file-row[data-grp="' + gi + '"]').forEach(r => {
    r.classList.toggle('collapsed', collapse);
  });
}

function setAllRunFolders(collapse) {
  document.querySelectorAll('#runDetailPane tr.run-folder-hdr').forEach(hdr => {
    hdr.classList.toggle('collapsed', collapse);
  });
  document.querySelectorAll('#runDetailPane tr.run-file-row').forEach(r => {
    r.classList.toggle('collapsed', collapse);
  });
}

// ── Dashboard & Analytics Tab ────────────────────────────────────────────────

let cachedDashboard = null;
let formatsChart = null;

function setTlPreset(days) {
  const toEl = document.getElementById('tlTo');
  const fromEl = document.getElementById('tlFrom');
  if (!days || days <= 0) {
    fromEl.value = '';
    toEl.value = '';
  } else {
    const now = new Date();
    const start = new Date(now.getTime() - days * 86400000);
    toEl.value = now.toISOString().slice(0, 10);
    fromEl.value = start.toISOString().slice(0, 10);
  }
  renderDashboardTimeline();
}

function onTlDateInput() {
  renderDashboardTimeline();
}

function applyDashboardFilters() {
  if (cachedDashboard) renderDashboardData(cachedDashboard);
}

async function loadDashboard() {
  try {
    const r = await apiFetch('./api/dashboard');
    const d = await r.json();
    cachedDashboard = d;

    const drvSel = document.getElementById('dbDriveFilter');
    const prevDrv = drvSel.value;
    drvSel.innerHTML = '<option value="">Tous les disques</option>';
    (d.driveRoots || []).forEach(dr => {
      const opt = document.createElement('option');
      opt.value = dr;
      opt.textContent = dr;
      drvSel.appendChild(opt);
    });
    drvSel.value = prevDrv;

    renderDashboardData(d);
  } catch (e) {
    showToast(e.message);
  }
}

function renderDashboardData(d) {
  const st = d.stats || {};
  const saved = (st.KeptOriginal || 0) - (st.KeptConverted || 0);
  const pct = st.KeptOriginal > 0 ? ((saved / st.KeptOriginal) * 100).toFixed(1) : '0.0';

  const en = currentLang === 'en';
  document.getElementById('dbKpiGrid').innerHTML =
    '<div class="kpi"><div class="kpi-label">' + (en ? 'Total Files in DB' : 'Total Fichiers Base') + '</div><div class="kpi-val">' + (st.TotalFiles || 0) + '</div>' +
      '<div class="kpi-sub">' + (en ? 'Kept' : 'Conservés') + ': ' + (st.SuccessCount || 0) + ' (HEVC: ' + (st.KeptHEVC || 0) + ' · AV1: ' + (st.KeptAV1 || 0) + ')</div></div>' +
    '<div class="kpi"><div class="kpi-label">' + (en ? 'Total Space Saved' : 'Espace Total Économisé') + '</div><div class="kpi-val" style="color:var(--ok)">' + fmtBytes(saved > 0 ? saved : 0) + '</div>' +
      '<div class="kpi-sub">-' + pct + '% ' + (en ? 'on kept files' : 'sur les fichiers conservés') + '</div></div>' +
    '<div class="kpi"><div class="kpi-label">' + (en ? 'Last 7 Days / 30 Days' : '7 derniers jours / 30 jours') + '</div><div class="kpi-val" style="color:var(--accent-light)">' +
      fmtBytes((d.spaceSavedWeek && d.spaceSavedWeek.BytesSaved) || 0) + '</div>' +
      '<div class="kpi-sub">' + (en ? '30d' : '30j') + ': ' + fmtBytes((d.spaceSavedMonth && d.spaceSavedMonth.BytesSaved) || 0) + '</div></div>' +
    '<div class="kpi"><div class="kpi-label">' + (en ? 'Global VMAF Quality' : 'Qualité VMAF Globale') + '</div><div class="kpi-val" style="color:var(--info)">' +
      (st.VMAFCount > 0 ? st.AvgVMAF.toFixed(1) : '—') + '</div>' +
      '<div class="kpi-sub">' + (st.VMAFCount > 0 ? 'Min ' + st.MinVMAF.toFixed(1) + ' (' + st.VMAFCount + ' ' + (en ? 'files' : 'fichiers') + ')' : (en ? 'No VMAF scores' : 'Aucun score VMAF')) + '</div></div>';

  const selDrive = document.getElementById('dbDriveFilter').value;

  // Recent table
  const tbody = document.getElementById('dbRecentBody');
  let rec = d.recent || [];
  if (selDrive) rec = rec.filter(x => x.DriveRoot === selDrive);
  tbody.innerHTML = rec.slice(0, 40).map(x => {
    const name = (x.SourcePath || '').split(/[\\/]/).pop();
    const isKept = !x.Error && !x.Note && x.ConvertedSize > 0;
    const sv = isKept ? (x.OriginalSize || 0) - (x.ConvertedSize || 0) : 0;
    const sp = isKept && x.OriginalSize > 0 ? ((sv / x.OriginalSize) * 100).toFixed(1) + '%' : '';
    const tBadge = (x.TargetCodec || 'hevc') === 'av1'
      ? '<span class="badge b-av1">AV1</span>' : '<span class="badge b-hevc">HEVC</span>';
    let stBadge = '<span class="badge b-ok">' + esc(t('kept_badge')) + '</span>';
    if (x.Error) stBadge = '<span class="badge b-err">✗ ' + esc(x.Error) + '</span>';
    else if (x.Note === 'not_beneficial' || x.Note === 'low_quality') stBadge = '<span class="badge b-warn">~ ' + esc(x.Note) + '</span>';
    else if (x.Note) stBadge = '<span class="badge">= ' + esc(x.Note) + '</span>';

    return '<tr>' +
      '<td class="muted">' + esc((x.ConvertedAt || '').slice(0,16).replace('T',' ')) + '</td>' +
      '<td>' + esc(name) + '</td>' +
      '<td>' + esc(x.SourceCodec || '?') + (isKept ? ' → ' + tBadge : '') + '</td>' +
      '<td>' + stBadge + '</td>' +
      '<td>' + (x.EffectiveCRF > 0 ? 'q=' + x.EffectiveCRF : '—') + '</td>' +
      '<td>' + (x.VMAFScore > 0 ? x.VMAFScore.toFixed(1) : '—') + '</td>' +
      '<td>' + (isKept ? fmtBytes(x.OriginalSize) + ' → ' + fmtBytes(x.ConvertedSize) : fmtBytes(x.OriginalSize)) + '</td>' +
      '<td style="color:' + (isKept ? 'var(--ok)' : 'var(--muted)') + '">' + (isKept ? '-' + fmtBytes(sv) + ' (' + sp + ')' : '—') + '</td>' +
    '</tr>';
  }).join('');

  if (typeof echarts !== 'undefined') {
    if (!donutChart) donutChart = echarts.init(document.getElementById('chartDonut'));
    donutChart.setOption({
      tooltip: { trigger: 'item', backgroundColor: '#131826', borderColor: '#28324e', textStyle: { color: '#e5e7eb' } },
      legend: { bottom: 0, textStyle: { color: '#8b95b0' } },
      series: [{
        type: 'pie', radius: ['42%', '70%'],
        label: { show: false },
        data: [
          { value: st.KeptAV1 || 0, name: en ? 'Converted AV1' : 'Convertis AV1', itemStyle: { color: '#7c3aed' } },
          { value: st.KeptHEVC || 0, name: en ? 'Converted HEVC' : 'Convertis HEVC', itemStyle: { color: '#38bdf8' } },
          { value: (st.AlreadyHEVC || 0) + (st.AlreadyAV1 || 0), name: en ? 'Already HEVC/AV1' : 'Déjà HEVC/AV1', itemStyle: { color: '#22c55e' } },
          { value: (st.NotBeneficial || 0) + (st.LowQuality || 0), name: en ? 'Discarded / Low VMAF' : 'Rejetés / Low VMAF', itemStyle: { color: '#f59e0b' } },
          { value: st.SkippedDolbyVision || 0, name: 'Dolby Vision', itemStyle: { color: '#a855f7' } },
          { value: st.ErrorCount || 0, name: en ? 'Errors' : 'Erreurs', itemStyle: { color: '#ef4444' } }
        ].filter(item => item.value > 0)
      }]
    }, true);

    if (!formatsChart) formatsChart = echarts.init(document.getElementById('chartFormats'));
    const fmts = (d.formats || []).slice().sort((a, b) => (b.Count || 0) - (a.Count || 0)).slice(0, 10);
    formatsChart.setOption({
      tooltip: { trigger: 'axis', backgroundColor: '#131826', borderColor: '#28324e', textStyle: { color: '#e5e7eb' } },
      grid: { left: 110, right: 30, top: 15, bottom: 25 },
      xAxis: { type: 'value', axisLabel: { color: '#8b95b0' }, splitLine: { lineStyle: { color: '#1f293d' } } },
      yAxis: { type: 'category', inverse: true, data: fmts.map(f => (f.SourceCodec || '?') + (f.SourceContainer ? ' (' + f.SourceContainer + ')' : '')), axisLabel: { color: '#e5e7eb', fontSize: 11 } },
      series: [{
        type: 'bar',
        data: fmts.map(f => f.Count || 0),
        itemStyle: { color: '#38bdf8', borderRadius: [0, 4, 4, 0] },
        barMaxWidth: 22
      }]
    }, true);

    renderDashboardTimeline();
  }
}

function renderDashboardTimeline() {
  if (!cachedDashboard || typeof echarts === 'undefined') return;
  const raw = cachedDashboard.timeline || [];
  const selDrive = document.getElementById('dbDriveFilter').value;
  const fromDate = document.getElementById('tlFrom').value;
  const toDate = document.getElementById('tlTo').value;

  const filtered = raw.filter(p => {
    if (!p.Date) return false;
    if (selDrive && p.DriveRoot !== selDrive) return false;
    if (fromDate && p.Date < fromDate) return false;
    if (toDate && p.Date > toDate) return false;
    return true;
  });

  const dateSet = {};
  const dayCounts = {};
  let periodSaved = 0;
  let periodFiles = 0;
  filtered.forEach(p => {
    dateSet[p.Date] = true;
    const sv = Math.max(0, p.BytesSaved || 0);
    periodSaved += sv;
    periodFiles += (p.Count || 0);
    dayCounts[p.Date] = (dayCounts[p.Date] || 0) + (p.Count || 0);
  });
  const dates = Object.keys(dateSet).sort();

  const en = currentLang === 'en';
  document.getElementById('tlPeriodSummary').textContent = dates.length > 0
    ? (en
        ? periodFiles + ' file(s) converted · ' + fmtBytes(periodSaved) + ' saved across ' + dates.length + ' active day(s) — scroll wheel or bottom slider to zoom/pan'
        : periodFiles + ' fichier(s) converti(s) · ' + fmtBytes(periodSaved) + ' économisés sur ' + dates.length + ' jour(s) actif(s) — molette ou curseur bas pour zoomer / scroller')
    : (en ? 'No conversions in this date range.' : 'Aucune conversion sur cette plage de dates.');

  const drives = selDrive ? [selDrive] : (cachedDashboard.driveRoots || []);
  const palette = ['#7c3aed', '#38bdf8', '#22c55e', '#f59e0b', '#ec4899', '#6366f1'];
  const series = [];

  if (drives.length > 0) {
    drives.forEach((drv, idx) => {
      const mapByDate = {};
      filtered.filter(p => p.DriveRoot === drv).forEach(p => {
        mapByDate[p.Date] = (mapByDate[p.Date] || 0) + Math.max(0, p.BytesSaved || 0);
      });
      const vals = dates.map(dt => mapByDate[dt] || 0);
      if (vals.some(v => v > 0)) {
        series.push({
          name: drv,
          type: 'bar',
          stack: 'saved',
          barMaxWidth: 32,
          itemStyle: { color: palette[idx % palette.length], borderRadius: [3, 3, 0, 0] },
          data: vals
        });
      }
    });
  }
  if (series.length === 0) {
    const mapByDate = {};
    filtered.forEach(p => {
      mapByDate[p.Date] = (mapByDate[p.Date] || 0) + Math.max(0, p.BytesSaved || 0);
    });
    series.push({
      name: 'Espace économisé',
      type: 'bar',
      barMaxWidth: 32,
      itemStyle: { color: '#7c3aed', borderRadius: [3, 3, 0, 0] },
      data: dates.map(dt => mapByDate[dt] || 0)
    });
  }

  if (!timelineChart) timelineChart = echarts.init(document.getElementById('chartTimeline'));
  timelineChart.setOption({
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      backgroundColor: '#131826',
      borderColor: '#28324e',
      textStyle: { color: '#e5e7eb' },
      formatter: function(params) {
        if (!params || !params.length) return '';
        const dt = params[0].axisValue;
        let totalDay = 0;
        let lines = '';
        params.forEach(p => {
          if (p.value > 0) {
            totalDay += p.value;
            lines += p.marker + ' ' + esc(p.seriesName) + ': <strong>' + fmtBytes(p.value) + '</strong><br/>';
          }
        });
        const cnt = dayCounts[dt] || 0;
        return '<strong>' + esc(dt) + '</strong> (' + cnt + ' fichier' + (cnt > 1 ? 's' : '') + ')<br/>' +
          (params.length > 1 ? 'Total jour : <strong style="color:#86efac">' + fmtBytes(totalDay) + '</strong><br/>' : '') +
          (lines || '0 B');
      }
    },
    legend: { show: series.length > 1, top: 0, textStyle: { color: '#8b95b0' } },
    grid: { left: 72, right: 24, top: series.length > 1 ? 34 : 16, bottom: 64 },
    dataZoom: [
      { type: 'inside', xAxisIndex: 0, filterMode: 'none' },
      {
        type: 'slider',
        xAxisIndex: 0,
        filterMode: 'none',
        height: 22,
        bottom: 10,
        borderColor: '#28324e',
        backgroundColor: '#0b0e17',
        fillerColor: 'rgba(124, 58, 237, 0.28)',
        handleStyle: { color: '#a78bfa' },
        textStyle: { color: '#8b95b0' }
      }
    ],
    xAxis: {
      type: 'category',
      data: dates,
      axisLabel: { color: '#8b95b0', fontSize: 11 },
      axisLine: { lineStyle: { color: '#28324e' } }
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: '#8b95b0', fontSize: 11, formatter: function(v) { return fmtBytes(v); } },
      splitLine: { lineStyle: { color: '#1f293d' } }
    },
    series: series
  }, true);
}

window.addEventListener('resize', () => {
  if (donutChart) donutChart.resize();
  if (formatsChart) formatsChart.resize();
  if (timelineChart) timelineChart.resize();
  if (liveConcChart) liveConcChart.resize();
  if (runConcChart) runConcChart.resize();
});

renderSelectedPaths();
checkAuthAndBoot();
</script>
</body>
</html>
`
