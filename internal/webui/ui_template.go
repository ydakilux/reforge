package webui

const webUIHTML = `<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Reforge — Remote Control & Telemetry</title>
<link rel="icon" type="image/png" sizes="64x64" href="./favicon.png">
<link rel="shortcut icon" type="image/png" href="./favicon.png">
<link rel="apple-touch-icon" href="./favicon.png">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Commissioner:wght@400;600;700&family=Hubot+Sans:wght@600;700&family=Reddit+Mono:wght@400;500&display=swap" rel="stylesheet">
<script src="https://cdn.jsdelivr.net/npm/echarts@5/dist/echarts.min.js" defer></script>
<style>
:root {
  /* Reforge Media-Ops Design System Tokens */
  --bg: #100D16;
  --surface: #15121B;
  --surface-low: #1D1A24;
  --surface2: #221E28;
  --surface-high: #2C2833;
  --surface-highest: #37333E;
  --border: #4A4455;
  --border-subtle: rgba(74, 68, 85, 0.55);
  --text: #E8DFEE;
  --muted: #B8AEC6;
  --outline: #958DA1;
  --accent: #7C3AED;
  --accent-soft: #A78BFA;
  --accent-light: #D2BBFF;
  --accent-bg: rgba(124, 58, 237, 0.16);
  --ok: #22C55E;
  --ok-bg: #12281D;
  --warn: #F59E0B;
  --warn-bg: #2B2110;
  --err: #EF4444;
  --err-bg: #2E1518;
  --info: #22D3EE;
  --info-bg: #102830;
  --font-display: "Hubot Sans", "Segoe UI", system-ui, sans-serif;
  --font-sans: "Commissioner", "Segoe UI", Roboto, Inter, sans-serif;
  --font-mono: "Reddit Mono", ui-monospace, SFMono-Regular, Consolas, monospace;
  --radius-sm: 6px;
  --radius-md: 8px;
  --radius-lg: 12px;
  --radius-pill: 9999px;
  --ease-state: 120ms ease-out;
  --ease-enter: 200ms cubic-bezier(0.2, 0, 0, 1);
}
* { box-sizing: border-box; margin: 0; padding: 0; }
html { color-scheme: dark; }
body {
  font-family: var(--font-sans);
  background: var(--bg);
  color: var(--text);
  min-height: 100vh;
  line-height: 1.5;
  font-size: 13.5px;
  -webkit-font-smoothing: antialiased;
}
code, .mono {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}
button, select, input {
  font-family: var(--font-sans);
  font-size: 0.86rem;
  color: var(--text);
}
button:focus-visible, select:focus-visible, input:focus-visible {
  outline: none;
  box-shadow: 0 0 0 2px rgba(167, 139, 250, 0.5);
}

/* Subtle dark scrollbars */
::-webkit-scrollbar { width: 8px; height: 8px; }
::-webkit-scrollbar-track { background: var(--bg); }
::-webkit-scrollbar-thumb { background: var(--surface-highest); border-radius: var(--radius-pill); border: 2px solid var(--bg); }
::-webkit-scrollbar-thumb:hover { background: var(--border); }

.topbar {
  position: sticky;
  top: 0;
  z-index: 50;
  background: var(--surface);
  border-bottom: 1px solid var(--border);
}
.topbar-inner {
  max-width: 1440px;
  margin: 0 auto;
  padding: 0 1.5rem;
}
.topbar-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.7rem 0;
  border-bottom: 1px solid var(--border-subtle);
}
.brand {
  display: flex;
  align-items: center;
  gap: 0.65rem;
}
.brand-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: var(--radius-md);
  background: transparent;
  overflow: hidden;
  box-shadow: 0 2px 8px rgba(124, 58, 237, 0.28);
  flex-shrink: 0;
}
.brand-mark img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.brand h1 {
  font-family: var(--font-display);
  font-size: 1.25rem;
  font-weight: 600;
  letter-spacing: -0.02em;
  color: var(--text);
}
.lang-toggle {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  background: var(--surface-low);
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
}
.lang-toggle button {
  border: none;
  background: transparent;
  color: var(--muted);
  font-size: 0.74rem;
  font-weight: 600;
  padding: 0.22rem 0.55rem;
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: background-color var(--ease-state), color var(--ease-state);
}
.lang-toggle button:hover { color: var(--text); }
.lang-toggle button.active {
  background: var(--surface-high);
  color: var(--text);
}
.grid-2 {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1.25rem;
  margin-bottom: 1rem;
  align-items: stretch;
}
.grid-2 > .card {
  margin-bottom: 0;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
}
.page-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  margin-bottom: 1.25rem;
}
.page-title {
  font-family: var(--font-display);
  font-size: 1.28rem;
  font-weight: 600;
  letter-spacing: -0.015em;
  color: var(--text);
}
.page-sub {
  font-size: 0.82rem;
  color: var(--muted);
  margin-top: 0.15rem;
}
.ico {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  stroke: currentColor;
  fill: none;
  stroke-width: 1.9;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.run-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.3rem;
}
.run-card-title {
  font-family: var(--font-display);
  font-variant-numeric: tabular-nums;
  font-size: 0.95rem;
  font-weight: 600;
  color: var(--text);
}
.run-card-meta {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.74rem;
  color: var(--muted);
}
.run-card-folder {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  margin-top: 0.45rem;
  min-width: 0;
  font-family: var(--font-mono);
  font-size: 0.74rem;
  color: var(--text);
}
.run-card-folder-path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  flex: 1;
  min-width: 0;
}
.run-card-more { color: var(--accent-soft); flex-shrink: 0; }
.run-card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-top: 0.55rem;
  padding-top: 0.45rem;
  border-top: 1px solid var(--border-subtle);
  font-size: 0.76rem;
  color: var(--muted);
}
.run-card-saved {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  color: var(--ok);
  font-weight: 500;
}
.ver {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.74rem;
  color: var(--muted);
  background: var(--surface2);
  padding: 0.18rem 0.55rem;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border-subtle);
}
.status-cluster {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  flex-wrap: wrap;
}
.pill {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  font-size: 0.74rem;
  font-weight: 600;
  padding: 0.24rem 0.7rem;
  border-radius: var(--radius-pill);
  text-transform: uppercase;
  letter-spacing: 0.04em;
  border: 1px solid transparent;
}
.pill-idle { background: var(--surface2); border-color: var(--border-subtle); color: var(--muted); }
.pill-running { background: var(--ok-bg); border-color: rgba(34, 197, 94, 0.35); color: var(--ok); }
.pill-paused { background: var(--warn-bg); border-color: rgba(245, 158, 11, 0.35); color: var(--warn); }
.pill-stopping { background: var(--err-bg); border-color: rgba(239, 68, 68, 0.35); color: var(--err); }
.pill-completed { background: var(--info-bg); border-color: rgba(34, 211, 238, 0.35); color: var(--info); }
.dot { width: 7px; height: 7px; border-radius: 50%; background: currentColor; }
.dot-pulse { animation: pulse 1.4s infinite; }
@keyframes pulse { 0%,100% { opacity: 1; } 50% { opacity: 0.35; } }
.timer-badge {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.8rem;
  color: var(--accent-light);
  background: var(--surface2);
  padding: 0.24rem 0.65rem;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-subtle);
}
.tabs {
  display: flex;
  gap: 0.25rem;
  padding: 0.5rem 0;
  overflow-x: auto;
}
.tab-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  background: transparent;
  border: 1px solid transparent;
  color: var(--muted);
  padding: 0.45rem 0.85rem;
  border-radius: var(--radius-md);
  cursor: pointer;
  font-weight: 600;
  font-size: 0.84rem;
  white-space: nowrap;
  transition: color var(--ease-state), background-color var(--ease-state), border-color var(--ease-state);
}
.tab-btn:hover { color: var(--text); background: var(--surface2); }
.tab-btn.active {
  color: #EDE0FF;
  background: var(--accent);
  border-color: rgba(210, 187, 255, 0.35);
}
.container {
  max-width: 1440px;
  margin: 0 auto;
  padding: 1.25rem 1.5rem 2.5rem;
}
.tab-panel { display: none; }
.tab-panel.active { display: block; }
.card {
  background: var(--surface-low);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-lg);
  padding: 1.1rem 1.25rem;
  margin-bottom: 1rem;
}
.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  margin-bottom: 0.9rem;
  flex-wrap: wrap;
}
.card-title {
  font-family: var(--font-display);
  font-size: 0.96rem;
  font-weight: 600;
  color: var(--text);
  letter-spacing: -0.01em;
}
.controls-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 0.55rem;
  align-items: center;
}
.btn {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.46rem 0.95rem;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  background: var(--surface2);
  color: var(--text);
  font-weight: 600;
  font-size: 0.84rem;
  cursor: pointer;
  transition: background-color var(--ease-state), border-color var(--ease-state), color var(--ease-state);
}
.btn:hover:not(:disabled) { background: var(--surface-high); border-color: var(--accent-soft); }
.btn:disabled { opacity: 0.4; cursor: not-allowed; }
.btn-primary { background: var(--accent); border-color: rgba(210, 187, 255, 0.35); color: #fff; }
.btn-primary:hover:not(:disabled) { background: #6D28D9; border-color: var(--accent-light); }
.btn-warn { background: var(--warn-bg); border-color: rgba(245, 158, 11, 0.45); color: #FCD34D; }
.btn-warn:hover:not(:disabled) { background: #3A2C14; border-color: var(--warn); }
.btn-ok { background: var(--ok-bg); border-color: rgba(34, 197, 94, 0.45); color: #86EFAC; }
.btn-ok:hover:not(:disabled) { background: #183626; border-color: var(--ok); }
.btn-danger { background: var(--err-bg); border-color: rgba(239, 68, 68, 0.45); color: #FCA5A5; }
.btn-danger:hover:not(:disabled) { background: #3D1B1F; border-color: var(--err); }
.btn-sm { padding: 0.3rem 0.65rem; font-size: 0.78rem; border-radius: var(--radius-sm); }

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(175px, 1fr));
  gap: 0.85rem;
  margin-bottom: 1rem;
}
.kpi {
  background: var(--surface-low);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-lg);
  padding: 0.95rem 1.1rem;
}
.kpi-label {
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--outline);
  text-transform: uppercase;
  letter-spacing: 0.05em;
}
.kpi-val {
  font-family: var(--font-display);
  font-variant-numeric: tabular-nums;
  font-size: 1.5rem;
  font-weight: 700;
  letter-spacing: -0.02em;
  margin-top: 0.3rem;
}
.kpi-sub {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.75rem;
  color: var(--muted);
  margin-top: 0.2rem;
}

.job-row {
  background: var(--surface2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  padding: 0.8rem 1rem;
  margin-bottom: 0.6rem;
}
.job-top {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  font-size: 0.86rem;
  margin-bottom: 0.5rem;
  flex-wrap: wrap;
}
.job-name { font-weight: 600; word-break: break-all; }
.job-meta {
  color: var(--accent-light);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.78rem;
}
.bar-wrap {
  height: 8px;
  background: var(--bg);
  border-radius: var(--radius-pill);
  overflow: hidden;
  border: 1px solid var(--border-subtle);
}
.bar-fill {
  height: 100%;
  background: linear-gradient(90deg, var(--accent), var(--info));
  border-radius: var(--radius-pill);
  transition: width 0.35s ease;
}
.job-foot {
  display: flex;
  justify-content: space-between;
  margin-top: 0.38rem;
  font-size: 0.76rem;
  color: var(--muted);
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
}

.log-box {
  background: var(--bg);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  height: 330px;
  overflow-y: auto;
  padding: 0.75rem 0.9rem;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.77rem;
  line-height: 1.55;
}
.log-line { padding: 0.1rem 0; white-space: pre-wrap; word-break: break-word; }
.log-time { color: var(--outline); margin-right: 0.5rem; }
.log-kept { color: var(--ok); }
.log-discard { color: var(--warn); }
.log-error { color: var(--err); }
.log-summary { color: var(--accent-light); font-weight: 500; }
.log-info { color: var(--text); }

.form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 0.9rem;
}
.field label {
  display: block;
  font-size: 0.78rem;
  color: var(--muted);
  margin-bottom: 0.32rem;
  font-weight: 600;
}
.field select, .field input[type="number"], .field input[type="text"], .field input[type="password"] {
  width: 100%;
  padding: 0.5rem 0.7rem;
  background: var(--surface2);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  transition: border-color var(--ease-state), background-color var(--ease-state);
}
.field select:hover, .field input:hover { border-color: var(--accent-soft); }
.checks-row {
  display: flex;
  flex-wrap: wrap;
  gap: 1rem;
  margin-top: 0.9rem;
}
.check-item {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  font-size: 0.85rem;
  cursor: pointer;
}
.check-item input[type="checkbox"] { accent-color: var(--accent); width: 15px; height: 15px; }
.browser-grid {
  display: grid;
  grid-template-columns: 1.2fr 1fr;
  gap: 1rem;
}
.dir-list {
  background: var(--bg);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  height: 260px;
  overflow-y: auto;
  padding: 0.45rem;
}
.dir-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.42rem 0.65rem;
  border-radius: var(--radius-sm);
  cursor: pointer;
  font-size: 0.84rem;
  transition: background-color var(--ease-state);
}
.dir-item:hover { background: var(--surface2); }
.selected-paths {
  list-style: none;
  background: var(--bg);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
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
  padding: 0.38rem 0.6rem;
  background: var(--surface2);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  margin-bottom: 0.35rem;
  font-family: var(--font-mono);
  font-size: 0.78rem;
  word-break: break-all;
}

.runs-layout {
  display: grid;
  grid-template-columns: 340px minmax(0, 1fr);
  gap: 1.15rem;
  align-items: start;
}
.runs-layout > * { min-width: 0; }
.runs-list-pane {
  position: sticky;
  top: 7.75rem;
  height: calc(100vh - 9.25rem);
  min-height: 360px;
  overflow-y: auto;
  padding-right: 0.3rem;
}
.rf-folder-list {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}
.rf-folder-card {
  background: var(--surface-low);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  overflow: hidden;
}
.rf-folder-card.has-savings {
  border-color: rgba(34, 197, 94, 0.28);
}
.rf-folder-card.filtered-out { display: none; }
.rf-folder-hdr {
  padding: 0.65rem 0.85rem;
  background: var(--surface2);
  cursor: pointer;
  user-select: none;
  transition: background-color var(--ease-state);
}
.rf-folder-hdr:hover { background: var(--surface-high); }
.rf-folder-row1 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
}
.rf-folder-title {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  min-width: 0;
  flex: 1;
}
.rf-folder-name {
  font-family: var(--font-display);
  font-weight: 600;
  font-size: 0.88rem;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rf-folder-count {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.74rem;
  color: var(--outline);
  flex-shrink: 0;
}
.rf-folder-row2 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-top: 0.22rem;
  padding-left: 1.4rem;
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  font-size: 0.74rem;
  color: var(--muted);
}
.rf-folder-parent {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--outline);
  max-width: 55%;
}
.run-folder-caret {
  display: inline-block;
  width: 0.95rem;
  font-size: 0.75rem;
  color: var(--outline);
  flex-shrink: 0;
  transition: transform var(--ease-enter);
}
.rf-folder-card.collapsed .run-folder-caret { transform: rotate(-90deg); }
.rf-folder-card.collapsed .rf-folder-body { display: none; }
.rf-folder-body {
  border-top: 1px solid var(--border-subtle);
  background: var(--surface);
}
.rf-file-list { display: none; }
.run-folder-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-bottom: 0.55rem;
  flex-wrap: wrap;
}
.rf-root-hint {
  font-family: var(--font-mono);
  font-size: 0.73rem;
  color: var(--outline);
  margin-bottom: 0.45rem;
  word-break: break-all;
}
.run-card {
  padding: 0.72rem 0.9rem;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  margin-bottom: 0.5rem;
  cursor: pointer;
  background: var(--surface2);
  transition: background-color var(--ease-state), border-color var(--ease-state);
}
.run-card:hover { background: var(--surface-high); border-color: var(--border); }
.run-card.active {
  border-color: var(--accent-soft);
  background: var(--accent-bg);
}
.table-wrap {
  overflow-x: auto;
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-md);
  background: var(--surface);
}
table { width: 100%; border-collapse: collapse; font-size: 0.82rem; }
th, td {
  padding: 0.55rem 0.75rem;
  text-align: left;
  border-bottom: 1px solid var(--border-subtle);
}
tbody tr:last-child td { border-bottom: none; }
tbody tr:not(.run-folder-hdr):hover { background: rgba(255, 255, 255, 0.025); }
.sizes-table th:not(:first-child), .sizes-table td:not(:first-child) { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
.sizes-table tr:last-child td { font-weight: 700; }
th {
  color: var(--outline);
  background: var(--surface-low);
  font-weight: 600;
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.04em;
}
.badge {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  padding: 0.14rem 0.5rem;
  border-radius: var(--radius-sm);
  font-size: 0.72rem;
  font-weight: 600;
  border: 1px solid var(--border-subtle);
  background: var(--surface-high);
  color: var(--muted);
  white-space: nowrap;
}
.b-av1 { background: var(--accent-bg); border-color: rgba(167, 139, 250, 0.35); color: var(--accent-light); }
.b-hevc { background: var(--info-bg); border-color: rgba(34, 211, 238, 0.35); color: var(--info); }
.b-ok { background: var(--ok-bg); border-color: rgba(34, 197, 94, 0.35); color: var(--ok); }
.b-warn { background: var(--warn-bg); border-color: rgba(245, 158, 11, 0.35); color: var(--warn); }
.b-err { background: var(--err-bg); border-color: rgba(239, 68, 68, 0.35); color: var(--err); white-space: normal; text-align: left; max-width: 340px; word-break: break-word; }
tr.row-active { background: var(--accent-bg); }
tr.row-active td:first-child { border-left: 3px solid var(--accent-soft); color: var(--accent-light); font-weight: 700; }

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
  background: rgba(16, 13, 22, 0.85);
  display: none;
  align-items: center;
  justify-content: center;
  z-index: 200;
  padding: 1rem;
}
.modal-backdrop.open { display: flex; }
.modal {
  background: var(--surface-low);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  max-width: 440px;
  width: 100%;
  padding: 1.4rem;
}
.toast {
  position: fixed;
  bottom: 1.25rem;
  right: 1.25rem;
  background: var(--surface-high);
  border: 1px solid var(--accent-soft);
  padding: 0.7rem 1.1rem;
  border-radius: var(--radius-md);
  font-size: 0.84rem;
  display: none;
  z-index: 250;
}
.muted { color: var(--muted); font-size: 0.82rem; }

.mobile-run-nav { display: none; }

/* Responsive overrides MUST come after base component rules */
@media (max-width: 1024px) {
  .container { padding: 1rem 1rem 2rem; }
  .topbar-inner { padding: 0 1rem; }
  .grid-2 { grid-template-columns: 1fr; }
}
@media (max-width: 860px) {
  .browser-grid, .runs-layout, .charts-grid { grid-template-columns: 1fr !important; }
  .mobile-run-nav {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    margin-bottom: 0.65rem;
  }
  .mobile-run-nav select {
    flex: 1;
    min-width: 0;
    min-height: 40px;
    padding: 0.4rem 0.65rem;
    background: var(--surface2);
    border: 1px solid var(--border);
    border-radius: var(--radius-md);
    font-family: var(--font-mono);
    font-variant-numeric: tabular-nums;
    font-size: 0.78rem;
  }
  .mobile-run-nav .btn {
    min-height: 40px;
    padding: 0.4rem 0.7rem;
    flex-shrink: 0;
  }
  .runs-list-pane {
    position: static;
    top: auto;
    height: auto;
    min-height: 0;
    max-height: none;
    display: flex;
    flex-direction: row;
    gap: 0.65rem;
    overflow-x: auto;
    overflow-y: hidden;
    scroll-snap-type: x mandatory;
    -webkit-overflow-scrolling: touch;
    padding: 0 0.25rem 0.55rem 0;
  }
  .runs-list-pane .run-card {
    flex: 0 0 225px;
    width: 225px;
    max-width: 68vw;
    min-width: 0;
    overflow: hidden;
    margin-bottom: 0;
    scroll-snap-align: start;
  }
  .runs-list-pane .run-card-foot {
    flex-wrap: wrap;
    gap: 0.25rem;
  }
}
#tab-originals p:empty, #origModal p:empty { display: none; }
.orig-offer { display: flex; flex-wrap: wrap; gap: 0.75rem 1.5rem; align-items: center; justify-content: space-between; border-color: var(--accent); }
.orig-offer > div:first-child { flex: 1 1 320px; }
.orig-offer-quality { display: flex; flex-wrap: wrap; gap: 0.4rem; margin-top: 0.4rem; }
.orig-tools { display: flex; flex-wrap: wrap; gap: 0.6rem; align-items: center; margin-bottom: 0.75rem; }
.orig-tools select, .orig-tools input[type="search"] {
  padding: 0.4rem 0.65rem;
  background: var(--surface2);
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
}
.orig-tools input[type="search"] { flex: 1 1 180px; min-width: 0; }
.orig-all { gap: 0.5rem; }
.orig-all input, .orig-table input[type="checkbox"] { accent-color: var(--accent); width: 18px; height: 18px; cursor: pointer; }
.orig-table label { display: block; cursor: pointer; }
.orig-table td { vertical-align: top; }
.orig-table .orig-name { word-break: break-word; font-weight: 600; }
.orig-table .orig-dir { word-break: break-word; }
.orig-table .num { white-space: nowrap; font-variant-numeric: tabular-nums; }
.orig-fail { color: var(--warn); font-size: 0.8rem; margin-top: 0.2rem; }
.orig-bar {
  position: sticky;
  bottom: 0;
  display: flex;
  flex-wrap: wrap;
  gap: 0.6rem;
  align-items: center;
  justify-content: space-between;
  background: var(--surface-low);
  border-top: 1px solid var(--border);
  margin: 0.75rem -1.25rem -1.1rem;
  padding: 0.75rem 1.25rem;
  border-radius: 0 0 var(--radius-lg) var(--radius-lg);
}
@media (max-width: 640px) {
  .orig-table thead { display: none; }
  .orig-table tr { display: grid; grid-template-columns: auto 1fr auto; border-bottom: 1px solid var(--border-subtle); }
  .orig-table td { border-bottom: none; padding: 0.45rem 0.5rem; }
  .orig-table td:nth-child(2) { grid-column: 2 / 4; }
  .orig-table td:nth-child(3) { grid-column: 2; padding-top: 0; }
  .orig-table td:nth-child(4) { grid-column: 3; padding-top: 0; }
  .orig-table td:nth-child(5) { display: none; }
  .orig-bar .btn { width: 100%; min-height: 44px; justify-content: center; }
  .topbar-inner { padding: 0 0.85rem; }
  .topbar-row { padding: 0.55rem 0; gap: 0.45rem; flex-wrap: nowrap; }
  .brand { gap: 0.45rem; min-width: 0; }
  .brand-mark { width: 28px; height: 28px; }
  .brand h1 { font-size: 1.05rem; }
  .brand #hdrVersion { display: none; }
  #hdrConn { font-size: 0.68rem; padding: 0.14rem 0.45rem; }
  .status-cluster { gap: 0.35rem; flex-wrap: nowrap; }
  .status-cluster .pill { font-size: 0.68rem; padding: 0.2rem 0.5rem; }
  #hdrTimer { display: none; }
  .lang-toggle { padding: 2px; }
  .lang-toggle button { font-size: 0.68rem; padding: 0.18rem 0.42rem; }
  .tabs { padding: 0.4rem 0; gap: 0.25rem; justify-content: flex-start; overflow-x: auto; }
  .tab-btn { padding: 0.4rem 0.65rem; font-size: 0.78rem; gap: 0.32rem; flex: 0 0 auto; }
  .tab-btn .ico { width: 15px; height: 15px; }
  .container { padding: 0.85rem 0.85rem 2rem; }
  .card { padding: 0.95rem 1rem; }
  .live-ctrl-bar {
    display: grid !important;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.55rem !important;
    width: 100%;
  }
  .live-ctrl-bar .btn {
    width: 100%;
    min-height: 44px;
    justify-content: center;
    padding: 0.5rem 0.6rem;
    font-size: 0.82rem;
  }
  .live-ctrl-bar #btnStopNow { grid-column: 1 / -1; }
  #activityCard .card-header { flex-wrap: nowrap; align-items: flex-start; gap: 0.5rem; }
  #activityCard .act-controls {
    display: flex;
    flex-wrap: wrap;
    gap: 0.55rem;
    align-items: center;
    width: 100%;
  }
  #activityCard #actMode { flex: 1 1 100% !important; width: 100% !important; min-height: 42px; }
  #activityCard .act-idle-group { display: inline-flex; align-items: center; gap: 0.45rem; }
  #activityCard #btnActApply { margin-left: auto; min-height: 40px; padding: 0.45rem 1.1rem; }
  .kpi-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.65rem; }
  .kpi { padding: 0.8rem 0.9rem; }
  .kpi-val { font-size: 1.35rem; }
  .sizes-table { font-size: 0.76rem; }
  .sizes-table th, .sizes-table td { padding: 0.5rem 0.4rem; }
  .sizes-table th { font-size: 0.64rem; }
  .sizes-table th:nth-child(2), .sizes-table td:nth-child(2) { display: none; } /* the counts are in the first tile */
  .sizes-table td:last-child { white-space: normal !important; }
  .sizes-table td:last-child span { white-space: nowrap; }
  .rf-folder-body .table-wrap { display: none; }
  .rf-folder-body .rf-file-list { display: flex; flex-direction: column; }
  .rf-file-item {
    padding: 0.6rem 0.85rem;
    border-bottom: 1px solid var(--border-subtle);
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .rf-file-item:last-child { border-bottom: none; }
  .rf-file-top {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .rf-file-name {
    font-family: var(--font-mono);
    font-size: 0.76rem;
    color: var(--text);
    word-break: break-word;
    flex: 1;
    min-width: 0;
  }
  .rf-file-meta {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    flex-wrap: wrap;
    font-family: var(--font-mono);
    font-variant-numeric: tabular-nums;
    font-size: 0.72rem;
    color: var(--muted);
  }
}
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { animation-duration: 0.01ms !important; transition-duration: 0.01ms !important; }
}
</style>
</head>
<body>

<header class="topbar">
  <div class="topbar-inner">
    <div class="topbar-row">
      <div class="brand">
        <span class="brand-mark">
          <img src="./favicon.png" alt="Reforge" width="32" height="32">
        </span>
        <h1>Reforge</h1>
        <span class="ver" id="hdrVersion">v—</span>
        <span class="ver" id="hdrConn"></span>
      </div>
      <div class="status-cluster">
        <div class="lang-toggle" role="group" data-i18n-aria-label="lang_label">
          <button type="button" id="langBtnEn" onclick="setLang('en')">EN</button>
          <button type="button" id="langBtnFr" onclick="setLang('fr')">FR</button>
        </div>
        <span class="pill pill-idle" id="hdrState"><span class="dot"></span> <span id="hdrStateTxt">IDLE</span></span>
        <span class="timer-badge" id="hdrTimer">⏱ 0s</span>
      </div>
    </div>

    <nav class="tabs" data-i18n-aria-label="nav_label">
      <button class="tab-btn active" data-tab="live" onclick="switchTab('live')">
        <svg class="ico" viewBox="0 0 24 24"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"/></svg>
        <span data-i18n="tab_live">Direct (Live)</span>
      </button>
      <button class="tab-btn" data-tab="launch" onclick="switchTab('launch')">
        <svg class="ico" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/><polygon points="10 8 16 12 10 16 10 8"/></svg>
        <span data-i18n="tab_launch">Nouveau Run</span>
      </button>
      <button class="tab-btn" data-tab="runs" onclick="switchTab('runs')">
        <svg class="ico" viewBox="0 0 24 24"><path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l3 2"/></svg>
        <span data-i18n="tab_runs">Historique des Runs</span>
      </button>
      <button class="tab-btn" data-tab="dashboard" onclick="switchTab('dashboard')">
        <svg class="ico" viewBox="0 0 24 24"><path d="M3 3v18h18"/><path d="M7 16v-5M12 16V8M17 16v-3"/></svg>
        <span data-i18n="tab_dashboard">Statistiques & Dashboard</span>
      </button>
      <button class="tab-btn" data-tab="originals" onclick="switchTab('originals')">
        <svg class="ico" viewBox="0 0 24 24"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14H6L5 6"/><path d="M10 11v5M14 11v5"/></svg>
        <span data-i18n="tab_originals">Originaux</span>
      </button>
      <button class="tab-btn" data-tab="config" onclick="switchTab('config')">
        <svg class="ico" viewBox="0 0 24 24"><line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/></svg>
        <span data-i18n="tab_config">Configuration</span>
      </button>
    </nav>
  </div>
</header>

<main class="container">
  <!-- TAB 1: LIVE -->
  <section class="tab-panel active" id="tab-live">
    <div class="grid-2">
      <div class="card">
        <div class="card-header" style="margin-bottom:0.65rem;">
          <div>
            <div class="card-title" data-i18n="live_ctrl_title">Contrôle à distance & Session active</div>
            <div class="muted mono" style="margin-top:0.15rem;" id="liveRunSummary" data-i18n="no_active_run">Aucun encodage actif</div>
          </div>
        </div>
        <div class="controls-bar live-ctrl-bar">
          <button class="btn btn-warn" id="btnPauseResume" disabled onclick="sendControl('toggle_pause')">⏸ Pause</button>
          <button class="btn" id="btnStopAfter" disabled onclick="sendControl('stop_after_current')">⏹ Finir fichiers en cours</button>
          <button class="btn btn-danger" id="btnStopNow" disabled onclick="openCancelModal()">⛔ Annuler maintenant</button>
        </div>
        <div id="globalProgressWrap" style="display:none; margin-top:0.75rem;">
          <div class="job-top">
            <span class="muted" id="globalProgressLabel" data-i18n="global_progress">Progression globale</span>
            <span class="job-meta" id="globalProgressRight">0 / 0</span>
          </div>
          <div class="bar-wrap"><div class="bar-fill" id="globalProgressBar" style="width:0%"></div></div>
        </div>
      </div>

      <div class="card" id="activityCard">
        <div class="card-header" style="margin-bottom:0.65rem;">
          <div>
            <div class="card-title" data-i18n="act_card_title">Mode d'activité PC</div>
            <div class="muted" style="margin-top:0.15rem;" id="actDetail">…</div>
          </div>
          <span class="pill pill-idle" id="actBadge"><span class="dot"></span> <span id="actBadgeTxt">—</span></span>
        </div>
        <div class="controls-bar act-controls">
          <select id="actMode" style="flex:1; min-width:180px; padding:0.45rem 0.65rem; background:var(--surface2); border:1px solid var(--border); border-radius:6px;">
            <option value="eco" data-i18n="act_opt_eco">Eco discret si PC utilisé (priorité basse, 1 job)</option>
            <option value="pause" data-i18n="act_opt_pause">Pause auto si PC utilisé</option>
            <option value="off" data-i18n="act_opt_off">Pleine puissance 100% (jamais bridé)</option>
          </select>
          <span class="act-idle-group">
            <input type="number" id="actIdle" min="1" max="120" value="3" title="min" style="width:64px; padding:0.45rem 0.5rem; background:var(--surface2); border:1px solid var(--border); border-radius:6px; text-align:center;">
            <span class="muted" data-i18n="act_min_idle">min</span>
          </span>
          <button class="btn btn-sm btn-primary" id="btnActApply" onclick="applyActivityMode()" data-i18n="btn_apply">Appliquer</button>
        </div>
      </div>
    </div>

    <div class="card orig-offer" id="origOffer" style="display:none;">
      <div>
        <div class="card-title" id="origOfferTitle"></div>
        <div class="muted" id="origOfferText"></div>
        <div class="orig-offer-quality" id="origOfferQuality"></div>
      </div>
      <div class="controls-bar">
        <button class="btn btn-primary" id="btnOfferReplace" onclick="openOriginalsOf(document.getElementById('btnOfferRun').dataset.run, true)" data-i18n="orig_offer_replace"></button>
        <button class="btn" id="btnOfferRun" onclick="openOriginalsOf(this.dataset.run)" data-i18n="orig_offer_btn"></button>
        <button class="btn" id="btnOfferAll" onclick="openOriginalsOf('')"></button>
        <button class="btn" onclick="dismissOriginalsOffer()" data-i18n="orig_offer_later"></button>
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
            <option value="balanced" data-i18n="preset_balanced">Balanced</option>
            <option value="auto_vmaf" data-i18n="preset_auto_vmaf">Auto-VMAF (per-file calibration)</option>
            <option value="high_quality" data-i18n="preset_high_quality">High Quality</option>
            <option value="space_saver" data-i18n="preset_space_saver">Space Saver</option>
          </select>
        </div>
        <div class="field" id="fieldFilmGrain">
          <label data-i18n="grain_label">SVT-AV1 Film Grain Synthesis</label>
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
        <label class="check-item"><input type="checkbox" id="cfgRetryRejected" onchange="onRetryRejectedChange()"> <span data-i18n="chk_retry_rejected">Réessayer seulement les fichiers rejetés (pas de gain ou VMAF bas)</span></label>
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
    <div class="page-head">
      <div>
        <div class="page-title" data-i18n="runs_title">Historique des campagnes d'encodage (Runs)</div>
      </div>
      <button class="btn btn-sm" onclick="loadRuns()" data-i18n="btn_refresh">↻ Actualiser</button>
    </div>
    <div class="mobile-run-nav" id="mobileRunNav" style="display:none;">
      <button type="button" class="btn btn-sm" id="btnRunPrev" onclick="stepRun(-1)" data-i18n-title="run_newer" data-i18n-aria-label="run_newer">◀</button>
      <select id="mobileRunSelect" onchange="selectRun(Number(this.value))" data-i18n-aria-label="run_select"></select>
      <button type="button" class="btn btn-sm" id="btnRunNext" onclick="stepRun(1)" data-i18n-title="run_older" data-i18n-aria-label="run_older">▶</button>
    </div>
    <div class="runs-layout">
      <div id="runsListPane" class="runs-list-pane"></div>
      <div id="runDetailPane">
        <div class="card"><div class="muted" data-i18n="runs_select_hint">Sélectionnez un run à gauche pour inspecter ses dossiers, fichiers, codecs, scores VMAF et gains d'espace.</div></div>
      </div>
    </div>
  </section>

  <!-- TAB 4: DASHBOARD & STATS -->
  <section class="tab-panel" id="tab-dashboard">
    <div class="card-header" style="margin-bottom:0.75rem;">
      <div class="card-title" data-i18n="db_title">Statistiques globales (SQLite conversions.db)</div>
      <div class="controls-bar">
        <select id="dbDriveFilter" onchange="loadDashboard()" style="padding:0.35rem 0.65rem; background:var(--surface2); border:1px solid var(--border); border-radius:8px;">
          <option value="" data-i18n="all_drives">Tous les disques</option>
        </select>
        <button class="btn btn-sm" onclick="loadDashboard()" data-i18n="btn_refresh">↻ Actualiser</button>
      </div>
    </div>
    <div class="kpi-grid" id="dbKpiGrid"></div>

    <div class="card">
      <div class="card-title" style="margin-bottom:0.65rem;" data-i18n="db_sizes_title">Taille par codec (fichiers conservés)</div>
      <div class="table-wrap">
        <table class="sizes-table">
          <thead>
            <tr>
              <th data-i18n="col_converted_to">Converti en</th>
              <th data-i18n="col_files">Fichiers</th>
              <th data-i18n="col_before">Avant</th>
              <th data-i18n="col_after">Après</th>
              <th data-i18n="col_saved">Gain</th>
            </tr>
          </thead>
          <tbody id="dbSizesBody"></tbody>
        </table>
      </div>
    </div>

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

  <!-- ORIGINALS THAT CAN GO TO THE RECYCLE BIN -->
  <section class="tab-panel" id="tab-originals">
    <div class="page-head">
      <div>
        <div class="page-title" data-i18n="orig_title">Originaux déjà convertis</div>
      </div>
      <button class="btn btn-sm" onclick="loadOriginals()" data-i18n="btn_refresh">↻ Actualiser</button>
    </div>
    <div class="card">
      <p style="margin-bottom:0.5rem;" data-i18n="orig_intro"></p>
      <p class="muted" data-i18n="orig_intro_space"></p>
      <p class="muted" id="origBins" style="margin-top:0.5rem;"></p>
      <p class="muted" id="origHidden" style="margin-top:0.5rem;"></p>
    </div>
    <div class="card">
      <div class="orig-tools">
        <label class="btn orig-all"><input type="checkbox" id="origAll" onchange="tickOriginals(this.checked)"> <span id="origAllText"></span></label>
        <select id="origRun" onchange="renderOriginals()" data-i18n-aria-label="orig_run"></select>
        <select id="origDrive" onchange="renderOriginals()" data-i18n-aria-label="orig_drive"></select>
        <select id="origQuality" onchange="renderOriginals()" data-i18n-aria-label="col_quality">
          <option value="" data-i18n="orig_q_all"></option>
          <option value="measured" data-i18n="orig_q_measured"></option>
          <option value="unmeasured" data-i18n="orig_q_unmeasured"></option>
        </select>
        <input type="search" id="origSearch" oninput="renderOriginals()" data-i18n-placeholder="orig_search" data-i18n-aria-label="orig_search">
      </div>
      <div class="muted" id="origCount" style="margin-bottom:0.5rem;"></div>
      <div class="table-wrap">
        <table class="orig-table">
          <thead>
            <tr>
              <th></th>
              <th data-i18n="col_file">Fichier</th>
              <th data-i18n="col_orig_final">Original → Final</th>
              <th data-i18n="col_quality">Qualité</th>
              <th data-i18n="col_date">Date</th>
            </tr>
          </thead>
          <tbody id="origBody"></tbody>
        </table>
      </div>
      <div class="orig-bar">
        <div id="origSelection"></div>
        <button class="btn btn-primary" id="btnOrigTrash" onclick="askTrashOriginals()" data-i18n="orig_btn"></button>
      </div>
    </div>
  </section>

  <!-- TAB 5: DEFAULT CONFIGURATION (reforge.json) -->
  <section class="tab-panel" id="tab-config">
    <div class="card">
      <div class="card-header">
        <div>
          <div class="card-title" data-i18n="adv_title">🧪 Diagnostic matériel & Recommandations pour ce PC</div>
          <div class="muted" data-i18n="adv_sub">Compare rapidement vos encodeurs (vitesse, parallélisme GPU 1–4, taille de fichier et score VMAF réel en 1080p).</div>
        </div>
        <button class="btn btn-primary" id="btnRunAdvisor" onclick="runPCAdvisor()" data-i18n="adv_btn">🧪 Tester ce PC & Recommander</button>
      </div>
      <div id="advisorResultBox" class="muted" data-i18n="adv_hint">Cliquez sur « Tester ce PC & Recommander » pour mesurer les performances réelles et le parallélisme GPU de cette machine (~20–30 secondes).</div>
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
            <option value="auto_vmaf" data-i18n="preset_auto_vmaf">Auto-VMAF (per-file calibration)</option>
            <option value="balanced" data-i18n="preset_balanced">Balanced</option>
            <option value="high_quality" data-i18n="preset_high_quality">High Quality</option>
            <option value="space_saver" data-i18n="preset_space_saver">Space Saver</option>
          </select>
        </div>
        <div class="field">
          <label data-i18n="grain_label_range">SVT-AV1 Film Grain Synthesis (0–50)</label>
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
          <label data-i18n="cfg_listen_addr">Adresse / port d'écoute Web (défaut 127.0.0.1:8300, 0.0.0.0:8300 = réseau local avec PIN)</label>
          <input type="text" id="defWebListenAddr" placeholder="127.0.0.1:8300">
        </div>
        <div class="field">
          <label><span data-i18n="cfg_pin_lbl">Code PIN / Token d'accès</span> <span class="muted" id="defAuthStatus"></span></label>
          <input type="password" id="defNewAuthToken" data-i18n-placeholder="cfg_pin_ph" placeholder="Laisser vide pour conserver l'actuel">
        </div>
      </div>
      <div class="checks-row">
        <label class="check-item"><input type="checkbox" id="defWebEnabled" checked> <span data-i18n="cfg_web_en">Activer le serveur Web automatiquement</span></label>
        <label class="check-item"><input type="checkbox" id="defClearAuthToken"> <span data-i18n="cfg_clear_pin">Supprimer le code PIN / Token existant</span></label>
        <label class="check-item"><input type="checkbox" id="defNoPinTailscale"> <span data-i18n="cfg_nopin_tailscale">Sans PIN via Tailscale</span></label>
        <label class="check-item"><input type="checkbox" id="defNoPinLocal"> <span data-i18n="cfg_nopin_local">Sans PIN depuis ce PC et son réseau local</span></label>
      </div>
      <div class="muted" style="margin-top:0.6rem;" data-i18n="cfg_nopin_help">Sans PIN, tout appareil de ces réseaux peut contrôler Reforge et parcourir les dossiers du PC. Ne cochez pas le réseau local sur un portable utilisé en Wi-Fi public. Effet immédiat.</div>
    </div>

    <div class="card">
      <div class="card-header">
        <div class="card-title" data-i18n="cfg_sec4_title">4. Notifications sur le téléphone</div>
      </div>
      <div class="checks-row">
        <label class="check-item"><input type="checkbox" id="defNotifyEnabled" onchange="onNotifyChange()"> <span data-i18n="cfg_ntf_en">Me prévenir quand une conversion se termine, s'arrête ou perd la carte graphique</span></label>
      </div>
      <div id="notifyDetails" style="display:none; margin-top:0.8rem;">
        <div class="form-grid">
          <div class="field">
            <label data-i18n="cfg_ntf_topic">Canal secret</label>
            <input type="text" id="defNotifyTopic" maxlength="64" autocomplete="off" spellcheck="false" oninput="onNotifyChange()">
          </div>
        </div>
        <div style="margin-top:0.8rem; display:flex; flex-wrap:wrap; gap:0.6rem; align-items:center;">
          <button class="btn" id="btnNotifyTest" onclick="testNotification()" data-i18n="btn_ntf_test">Envoyer un test</button>
          <a class="btn" id="notifyOpen" data-i18n="cfg_ntf_open" style="text-decoration:none;">Ouvrir le canal dans l'app ntfy</a>
          <span class="muted"><span data-i18n="cfg_ntf_server">Serveur :</span> <span id="notifyServer"></span></span>
        </div>
      </div>
      <div class="muted" style="margin-top:0.6rem;" data-i18n="cfg_ntf_help">Installez l'app gratuite ntfy (Android, iPhone), sans compte, puis abonnez-vous à ce canal. Son nom sert de mot de passe : quiconque le connaît peut lire les messages. Ils passent par le serveur indiqué et ne contiennent que des nombres, des tailles et des durées, jamais de noms de vidéos ni de dossiers.</div>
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

<!-- RECYCLE BIN CONFIRMATION MODAL -->
<div class="modal-backdrop" id="origModal">
  <div class="modal">
    <div class="card-title" style="margin-bottom:0.5rem;" data-i18n="orig_ask_title"></div>
    <p id="origAskCount" style="margin-bottom:0.5rem;"></p>
    <p id="origAskUnmeasured" style="margin-bottom:0.5rem; color:var(--warn);"></p>
    <p id="origAskRoom" style="margin-bottom:0.5rem; color:var(--warn);"></p>
    <p class="muted" style="margin-bottom:1rem;" data-i18n="orig_ask_body"></p>
    <div style="display:flex; flex-wrap:wrap; justify-content:flex-end; gap:0.6rem;">
      <button class="btn" onclick="closeOrigModal()" data-i18n="btn_cancel"></button>
      <button class="btn" id="btnOrigBinOnly" onclick="closeOrigModal(); trashOriginals(false)" data-i18n="orig_btn_bin"></button>
      <button class="btn btn-primary" id="btnOrigReplace" onclick="closeOrigModal(); trashOriginals(true)" data-i18n="orig_btn"></button>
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
    <div style="display:flex; justify-content:flex-end; gap:0.6rem;">
      <button class="btn" id="authCancel" style="display:none;" onclick="closeLogin()" data-i18n="btn_cancel"></button>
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
    tab_originals: 'Originaux',
    orig_title: 'Remplacer les originaux',
    orig_intro: 'Ces vidéos ont une nouvelle version dans le dossier REFORGED. Cochez-les : Reforge envoie l\'original à la Corbeille et met le nouveau fichier à sa place, sous le même nom. Rien d\'autre ne bouge.',
    orig_intro_space: 'L\'espace n\'est libéré que lorsque vous videz la Corbeille. D\'ici là, vous pouvez y restaurer les fichiers.',
    orig_drive: 'Disque',
    orig_run: 'Conversion',
    orig_run_all: 'Toutes les conversions',
    orig_offer_title: 'Conversion terminée : remplacer les originaux ?',
    orig_offer_text: 'de cette conversion : l\'original va à la Corbeille et le nouveau fichier prend sa place. Rien ne bouge sans votre choix.',
    orig_offer_btn: 'Voir et choisir',
    orig_offer_all: 'Toutes les conversions',
    orig_offer_later: 'Pas maintenant',
    col_quality: 'Qualité',
    orig_q_all: 'Toutes les qualités',
    orig_q_measured: 'Qualité mesurée',
    orig_q_unmeasured: 'Qualité non mesurée',
    orig_search: 'Filtrer par dossier ou nom',
    orig_tick: 'Tout sélectionner',
    orig_untick: 'Tout désélectionner',
    orig_btn: 'Remplacer par les nouveaux fichiers',
    btn_cancel: 'Annuler',
    orig_loading: 'Vérification des fichiers…',
    orig_gone: 'Original déjà parti',
    orig_ask_gone: 'original(aux) déjà parti(s) : seul le nouveau fichier est déplacé.',
    orig_btn_bin: 'Seulement la Corbeille',
    orig_offer_replace: 'Tout remplacer…',
    orig_err_in_use: 'Resté en place : la vidéo est ouverte dans un autre programme. Fermez-la et réessayez',
    orig_err_taken: 'Resté en place : un autre fichier porte déjà ce nom',
    orig_err_no_room: 'Resté en place : pas assez de place sur le disque de l\'original',
    orig_none: 'Il n\'y a rien à remplacer.',
    orig_word: 'vidéo(s)',
    orig_unmeasured: 'Non mesurée',
    orig_without_score: 'sans mesure de qualité',
    orig_copy: 'Nouveau fichier :',
    orig_ticked: 'Sélection :',
    orig_outside: 'hors de la liste affichée',
    orig_bin_none: 'pas de Corbeille : les originaux y restent',
    orig_bin_ok: 'Corbeille disponible',
    orig_bin_room: 'place dans la Corbeille :',
    orig_hidden: 'Non proposés :',
    orig_hidden_changed: 'modifié(s) depuis la conversion',
    orig_hidden_copy_missing: 'dont la copie a été déplacée ou supprimée',
    orig_hidden_copy_changed: 'dont la copie a été modifiée',
    orig_hidden_low_quality: 'sous le VMAF minimum',
    orig_hidden_offline: 'sur un disque non accessible',
    orig_ask_title: 'Remplacer ces originaux par les nouveaux fichiers ?',
    orig_ask_unmeasured: 'sans mesure de qualité : regardez ces copies avant.',
    orig_ask_room: ': la Corbeille est absente ou trop petite pour tout. Ce qui n\'y tient pas reste en place.',
    orig_ask_body: 'Reforge vérifie d\'abord chaque nouveau fichier. L\'original va à la Corbeille et le nouveau fichier prend sa place. Si une étape échoue, tout est remis comme avant. Rien n\'est supprimé définitivement.',
    orig_moving: 'Vidéo',
    orig_moved: 'vidéo(s) traitée(s)',
    orig_not_moved: 'resté(s) en place',
    orig_err_gone: 'L\'original n\'est plus là',
    orig_err_changed: 'L\'original a changé depuis la conversion',
    orig_err_copy_missing: 'La copie convertie n\'est plus là',
    orig_err_copy_changed: 'La copie convertie a changé',
    orig_err_low_quality: 'Qualité sous le minimum',
    orig_err_offline: 'Disque non accessible',
    orig_err_copy_bad: 'Resté en place : la copie ne passe pas la vérification',
    orig_err_no_bin: 'Resté en place : pas de Corbeille sur ce disque',
    orig_err_bin_full: 'Resté en place : pas assez de place dans la Corbeille. Videz-la ou agrandissez-la',
    orig_err_failed: 'Resté en place : le système a refusé',
    orig_err_unknown: 'Conversion introuvable',
    kpi_skipped_word: 'ignorés',
    kpi_discarded_word: 'rejetés',
    kpi_low_vmaf: 'VMAF bas',
    batches_word: 'lot(s)',
    batch_word: 'Lot',
    conn_connecting: '● Connexion…',
    grain_label: 'Synthèse de grain SVT-AV1',
    grain_label_range: 'Synthèse de grain SVT-AV1 (0–50)',
    preset_balanced: 'Équilibré',
    preset_auto_vmaf: 'Auto-VMAF (réglage par fichier)',
    preset_high_quality: 'Haute qualité',
    preset_space_saver: 'Gain de place',
    btn_start: '🚀 Démarrer l\'encodage',
    run_newer: 'Run plus récent',
    run_older: 'Run plus ancien',
    run_select: 'Choisir un run',
    nav_label: 'Navigation principale',
    lang_label: 'Langue',
    launch_unavailable: 'Démarrage à distance indisponible.',
    launch_busy: 'Un encodage est en cours : valider ce formulaire ajoutera automatiquement ces dossiers à la file d\'attente.',
    root_folder: '(Racine)',
    auth_required: 'Authentification requise',
    err_remove_batch: 'Impossible de retirer le lot',
    err_remove_file: 'Impossible de retirer le fichier',
    err_remove_folder: 'Impossible de retirer le dossier',
    act_last_input: 'Dernière activité clavier/souris il y a',
    act_threshold: 'seuil :',
    err_mode: 'Impossible de changer le mode',
    mode_applied: 'Mode d\'activité PC appliqué :',
    err_action: 'Action refusée',
    pin_set: '(PIN configuré)',
    pin_none: '(aucun PIN)',
    err_save: 'Erreur lors de la sauvegarde',
    cfg_saved: 'Configuration par défaut enregistrée dans reforge.json',
    adv_running: '⏳ Test en cours (~20–30s)…',
    adv_running_body: 'Génération du clip 1080p, encodage GPU/CPU, mesure VMAF et test de parallélisme GPU (1–4 jobs) en cours…',
    error_prefix: 'Erreur :',
    adv_failed: 'échec du test',
    adv_reference: 'Référence',
    adv_apply: '✓ Appliquer ce profil',
    adv_done_in: 'Test effectué en',
    adv_col_encoder: 'Encodeur',
    adv_col_speed: 'Vitesse',
    adv_col_size: 'Taille (4s 1080p)',
    adv_col_parallel: 'Parallélisme',
    err_read_dir: 'Impossible de lire ce dossier',
    direct_videos: 'vidéo(s) directe(s)',
    need_folder: 'Ajoutez au moins un dossier à convertir',
    err_start: 'Impossible de lancer le run',
    run_queued: 'Ajouté à la file d\'attente !',
    run_started: 'Encodage démarré !',
    err_word: 'err.',
    db_total_files: 'Total Fichiers Base',
    db_kept: 'Conservés',
    db_total_saved: 'Espace Total Économisé',
    db_on_kept: 'sur les fichiers conservés',
    db_last_days: '7 derniers jours / 30 jours',
    db_vmaf: 'Qualité VMAF Globale',
    db_no_vmaf: 'Aucun score VMAF',
    donut_av1: 'Convertis AV1',
    donut_hevc: 'Convertis HEVC',
    donut_already: 'Déjà HEVC/AV1',
    donut_discarded: 'Rejetés / VMAF bas',
    tl_converted: 'fichier(s) converti(s)',
    tl_saved_across: 'économisés sur',
    tl_active_days: 'jour(s) actif(s) — molette ou curseur bas pour zoomer / défiler',
    tl_none: 'Aucune conversion sur cette plage de dates.',
    tl_day_total: 'Total du jour :',
    space_saved: 'Espace économisé',
    act_full: 'pleine vitesse',
    act_eco_throttled: 'Eco',
    act_paused_auto: 'pause auto',
    act_paused_manual: 'en pause',
    note_not_beneficial: 'Pas de gain',
    note_low_quality: 'VMAF bas',
    note_already_hevc: 'Déjà HEVC',
    note_already_av1: 'Déjà AV1',
    note_dolby_vision: 'Dolby Vision',
    note_incomplete: 'Source incomplète ou endommagée',
    note_move_failed: 'Déplacement impossible',
    note_empty_output: 'Fichier de sortie vide',
    note_no_video_track: 'Aucune piste vidéo',
    note_stat_temp_failed: 'Fichier temporaire illisible',
    note_probe_failed: 'Vidéo illisible',
    note_cpu_encoder_missing: 'Encodeur CPU indisponible',
    note_mkdir_temp_failed: 'Dossier temporaire impossible à créer',
    note_mkdir_final_failed: 'Dossier de sortie impossible à créer',
    note_corrupt_stream: 'Vidéo endommagée',
    note_gpu_error: 'Erreur GPU',
    tab_live: 'Direct (Live)',
    tab_launch: 'Nouveau Run',
    tab_runs: 'Historique des Runs',
    tab_dashboard: 'Statistiques & Dashboard',
    tab_config: 'Configuration',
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
    btn_remove_folder: '✕ Retirer le dossier',
    btn_remove_file: 'Retirer de la file',
    queue_removed_file: 'Fichier retiré de la file',
    queue_removed_folder: 'Dossier retiré de la file',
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
    act_card_title: 'Mode d\'activité PC',
    act_opt_eco: 'Eco discret si PC utilisé (priorité basse, 1 job)',
    act_opt_eco_short: 'Eco discret si PC utilisé',
    act_opt_pause: 'Pause auto si PC utilisé',
    act_opt_off: 'Pleine puissance 100% (jamais bridé)',
    act_opt_off_short: 'Pleine puissance 100%',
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
    chk_retry_rejected: 'Réessayer seulement les fichiers rejetés (pas de gain ou VMAF bas)',
    chk_no_verify: 'Désactiver la vérification VMAF post-encodage',
    chk_dry_run: 'Simulation (Dry-run)',
    runs_title: 'Historique des campagnes d\'encodage (Runs)',
    btn_refresh: '↻ Actualiser',
    runs_select_hint: 'Sélectionnez un run à gauche pour inspecter ses dossiers, fichiers, codecs, scores VMAF et gains d\'espace.',
    runs_none: 'Aucun run enregistré.',
    runs_gain_word: 'Gain',
    runs_folders_lbl: 'Dossier(s) source',
    runs_no_files: 'Aucun fichier enregistré pour ce run.',
    runs_expand_all: '▾ Tout ouvrir',
    runs_collapse_all: '▸ Tout fermer',
    runs_saved_lbl: 'Gain',
    runs_files_word: 'fichier(s)',
    runs_filter_saved: 'Avec gain',
    runs_root_lbl: 'Racine commune :',
    db_title: 'Statistiques globales (SQLite conversions.db)',
    all_drives: 'Tous les disques',
    db_sizes_title: 'Taille par codec (fichiers conservés)',
    col_converted_to: 'Converti en',
    col_files: 'Fichiers',
    col_before: 'Avant',
    col_after: 'Après',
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
    adv_sub: 'Compare rapidement vos encodeurs (vitesse, parallélisme GPU 1–4, taille de fichier et score VMAF réel en 1080p).',
    adv_btn: '🧪 Tester ce PC & Recommander',
    adv_hint: 'Cliquez sur « Tester ce PC & Recommander » pour mesurer les performances réelles et le parallélisme GPU de cette machine (~20–30 secondes).',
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
    login_wrong: 'Code PIN / Token invalide',
    login_locked: 'Trop d\'essais incorrects, réessayez plus tard',
    cfg_listen_addr: 'Adresse / port d\'écoute Web (défaut 127.0.0.1:8300, 0.0.0.0:8300 = réseau local avec PIN)',
    cfg_pin_lbl: 'Code PIN / Token d\'accès',
    cfg_pin_ph: 'Laisser vide pour conserver l\'actuel',
    cfg_web_en: 'Activer le serveur Web automatiquement',
    cfg_clear_pin: 'Supprimer le code PIN / Token existant',
    cfg_nopin_tailscale: 'Sans PIN via Tailscale',
    cfg_nopin_local: 'Sans PIN depuis ce PC et son réseau local',
    cfg_nopin_help: 'Sans PIN, tout appareil de ces réseaux peut contrôler Reforge et parcourir les dossiers du PC. Ne cochez pas le réseau local sur un portable utilisé en Wi-Fi public. Effet immédiat.',
    cfg_sec4_title: '4. Notifications sur le téléphone',
    cfg_ntf_en: 'Me prévenir quand une conversion se termine, s\'arrête ou perd la carte graphique',
    cfg_ntf_topic: 'Canal secret',
    btn_ntf_test: 'Envoyer un test',
    cfg_ntf_open: 'Ouvrir le canal dans l\'app ntfy',
    cfg_ntf_help: 'Installez l\'app gratuite ntfy (Android, iPhone), sans compte, puis abonnez-vous à ce canal. Son nom sert de mot de passe : quiconque le connaît peut lire les messages. Ils passent par le serveur indiqué et ne contiennent que des nombres, des tailles et des durées, jamais de noms de vidéos ni de dossiers.',
    cfg_ntf_server: 'Serveur :',
    ntf_test_ok: 'Message de test envoyé. Pensez à enregistrer.',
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
    tab_originals: 'Originals',
    orig_title: 'Replace the originals',
    orig_intro: 'These videos have a new version in the REFORGED folder. Tick them: Reforge sends the original to the Recycle Bin and puts the new file in its place, under the same name. Nothing else moves.',
    orig_intro_space: 'The space is freed only when you empty the Recycle Bin. Until then you can restore the files from it.',
    orig_drive: 'Drive',
    orig_run: 'Run',
    orig_run_all: 'All runs',
    orig_offer_title: 'Conversion finished: replace the originals?',
    orig_offer_text: 'of this run: the original goes to the Recycle Bin and the new file takes its place. Nothing moves unless you choose it.',
    orig_offer_btn: 'See and choose',
    orig_offer_all: 'All runs',
    orig_offer_later: 'Not now',
    col_quality: 'Quality',
    orig_q_all: 'Any quality',
    orig_q_measured: 'Quality measured',
    orig_q_unmeasured: 'Quality not measured',
    orig_search: 'Filter by folder or name',
    orig_tick: 'Select all',
    orig_untick: 'Select none',
    orig_btn: 'Replace with the new files',
    btn_cancel: 'Cancel',
    orig_loading: 'Checking the files…',
    orig_gone: 'Original already gone',
    orig_ask_gone: 'original(s) already gone: only the new file moves.',
    orig_btn_bin: 'Only the Recycle Bin',
    orig_offer_replace: 'Replace all…',
    orig_err_in_use: 'Left in place: the video is open in another program. Close it and try again',
    orig_err_taken: 'Left in place: another file already has that name',
    orig_err_no_room: 'Left in place: not enough room on the drive of the original',
    orig_none: 'There is nothing to replace.',
    orig_word: 'video(s)',
    orig_unmeasured: 'Not measured',
    orig_without_score: 'without a quality score',
    orig_copy: 'New file:',
    orig_ticked: 'Selected:',
    orig_outside: 'not in the list shown',
    orig_bin_none: 'no Recycle Bin: its originals stay',
    orig_bin_ok: 'Recycle Bin available',
    orig_bin_room: 'room in the Recycle Bin:',
    orig_hidden: 'Not offered:',
    orig_hidden_changed: 'changed since the conversion',
    orig_hidden_copy_missing: 'whose copy was moved or deleted',
    orig_hidden_copy_changed: 'whose copy was changed',
    orig_hidden_low_quality: 'below the minimum VMAF',
    orig_hidden_offline: 'on a drive that cannot be reached',
    orig_ask_title: 'Replace these originals with the new files?',
    orig_ask_unmeasured: 'without a quality score: watch these copies first.',
    orig_ask_room: ': the Recycle Bin is missing or too small for all of them. What does not fit stays in place.',
    orig_ask_body: 'Reforge first checks each new file. The original goes to the Recycle Bin and the new file takes its place. If a step fails, everything is put back. Nothing is deleted for good.',
    orig_moving: 'Video',
    orig_moved: 'video(s) done',
    orig_not_moved: 'left in place',
    orig_err_gone: 'The original is no longer there',
    orig_err_changed: 'The original changed since the conversion',
    orig_err_copy_missing: 'The converted copy is no longer there',
    orig_err_copy_changed: 'The converted copy changed',
    orig_err_low_quality: 'Quality below the minimum',
    orig_err_offline: 'The drive cannot be reached',
    orig_err_copy_bad: 'Left in place: the copy failed the check',
    orig_err_no_bin: 'Left in place: this drive has no Recycle Bin',
    orig_err_bin_full: 'Left in place: not enough room in the Recycle Bin. Empty it or make it larger',
    orig_err_failed: 'Left in place: the system refused',
    orig_err_unknown: 'Conversion not found',
    kpi_skipped_word: 'skipped',
    kpi_discarded_word: 'discarded',
    kpi_low_vmaf: 'low VMAF',
    batches_word: 'batch(es)',
    batch_word: 'Batch',
    conn_connecting: '● Connecting…',
    grain_label: 'SVT-AV1 Film Grain Synthesis',
    grain_label_range: 'SVT-AV1 Film Grain Synthesis (0–50)',
    preset_balanced: 'Balanced',
    preset_auto_vmaf: 'Auto-VMAF (per-file calibration)',
    preset_high_quality: 'High Quality',
    preset_space_saver: 'Space Saver',
    btn_start: '🚀 Start Encoding',
    run_newer: 'Newer run',
    run_older: 'Older run',
    run_select: 'Select run',
    nav_label: 'Primary navigation',
    lang_label: 'Language',
    launch_unavailable: 'Remote start unavailable.',
    launch_busy: 'An encode is running: submitting will queue these folders right after the current run.',
    root_folder: '(Root)',
    auth_required: 'Authentication required',
    err_remove_batch: 'Failed to remove batch',
    err_remove_file: 'Failed to remove file',
    err_remove_folder: 'Failed to remove folder',
    act_last_input: 'Last input:',
    act_threshold: 'idle threshold:',
    err_mode: 'Could not change the mode',
    mode_applied: 'PC activity mode applied:',
    err_action: 'Action refused',
    pin_set: '(PIN set)',
    pin_none: '(no PIN)',
    err_save: 'Could not save',
    cfg_saved: 'Default settings saved in reforge.json',
    adv_running: '⏳ Test running (~20–30s)…',
    adv_running_body: 'Generating the 1080p clip, encoding on GPU/CPU, measuring VMAF and testing GPU parallelism (1–4 jobs)…',
    error_prefix: 'Error:',
    adv_failed: 'test failed',
    adv_reference: 'Reference',
    adv_apply: '✓ Apply this profile',
    adv_done_in: 'Test took',
    adv_col_encoder: 'Encoder',
    adv_col_speed: 'Speed',
    adv_col_size: 'Size (4s 1080p)',
    adv_col_parallel: 'Parallelism',
    err_read_dir: 'Could not read this folder',
    direct_videos: 'video(s) directly inside',
    need_folder: 'Add at least one folder to convert',
    err_start: 'Could not start the run',
    run_queued: 'Added to the queue!',
    run_started: 'Encoding started!',
    err_word: 'err',
    db_total_files: 'Total Files in DB',
    db_kept: 'Kept',
    db_total_saved: 'Total Space Saved',
    db_on_kept: 'on kept files',
    db_last_days: 'Last 7 Days / 30 Days',
    db_vmaf: 'Global VMAF Quality',
    db_no_vmaf: 'No VMAF scores',
    donut_av1: 'Converted AV1',
    donut_hevc: 'Converted HEVC',
    donut_already: 'Already HEVC/AV1',
    donut_discarded: 'Discarded / Low VMAF',
    tl_converted: 'file(s) converted',
    tl_saved_across: 'saved across',
    tl_active_days: 'active day(s) — scroll wheel or bottom slider to zoom/pan',
    tl_none: 'No conversions in this date range.',
    tl_day_total: 'Day total:',
    space_saved: 'Space saved',
    act_full: 'full speed',
    act_eco_throttled: 'Eco',
    act_paused_auto: 'auto-paused',
    act_paused_manual: 'paused',
    note_not_beneficial: 'Not beneficial',
    note_low_quality: 'Low VMAF',
    note_already_hevc: 'Already HEVC',
    note_already_av1: 'Already AV1',
    note_dolby_vision: 'Dolby Vision',
    note_incomplete: 'Incomplete or damaged source',
    note_move_failed: 'Could not move the file',
    note_empty_output: 'Empty output file',
    note_no_video_track: 'No video track',
    note_stat_temp_failed: 'Temporary file cannot be read',
    note_probe_failed: 'Video cannot be read',
    note_cpu_encoder_missing: 'CPU encoder unavailable',
    note_mkdir_temp_failed: 'Could not create the temporary folder',
    note_mkdir_final_failed: 'Could not create the output folder',
    note_corrupt_stream: 'Damaged video',
    note_gpu_error: 'GPU error',
    tab_live: 'Live',
    tab_launch: 'New Run',
    tab_runs: 'Runs History',
    tab_dashboard: 'Stats & Dashboard',
    tab_config: 'Settings',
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
    btn_remove_folder: '✕ Remove folder',
    btn_remove_file: 'Remove from queue',
    queue_removed_file: 'File removed from queue',
    queue_removed_folder: 'Folder removed from queue',
    live_ctrl_title: 'Remote Control & Active Session',
    global_progress: 'Global progress',
    act_card_title: 'PC Activity Mode',
    act_opt_eco: 'Quiet Eco when PC in use (low priority, 1 job)',
    act_opt_eco_short: 'Quiet Eco when PC in use',
    act_opt_pause: 'Auto-pause when PC in use',
    act_opt_off: 'Full power 100% (never throttled)',
    act_opt_off_short: 'Full power 100%',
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
    chk_retry_rejected: 'Retry only the rejected files (no gain or low VMAF)',
    chk_no_verify: 'Disable post-encode VMAF verification',
    chk_dry_run: 'Dry-run (simulation)',
    runs_title: 'Encoding Campaigns History (Runs)',
    btn_refresh: '↻ Refresh',
    runs_select_hint: 'Select a run on the left to inspect its folders, files, codecs, VMAF scores, and space savings.',
    runs_none: 'No runs recorded yet.',
    runs_gain_word: 'Saved',
    runs_folders_lbl: 'Source folder(s)',
    runs_no_files: 'No files recorded for this run.',
    runs_expand_all: '▾ Expand all',
    runs_collapse_all: '▸ Collapse all',
    runs_saved_lbl: 'Saved',
    runs_files_word: 'file(s)',
    runs_filter_saved: 'Saved only',
    runs_root_lbl: 'Common root:',
    db_title: 'Global Statistics (SQLite conversions.db)',
    all_drives: 'All drives',
    db_sizes_title: 'Size by Codec (kept files)',
    col_converted_to: 'Converted to',
    col_files: 'Files',
    col_before: 'Before',
    col_after: 'After',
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
    adv_sub: 'Quickly benchmarks your encoders (speed, 1–4 GPU parallelism sweep, file size, and real VMAF score on 1080p).',
    adv_btn: '🧪 Test this PC & Recommend',
    adv_hint: 'Click "Test this PC & Recommend" to measure real performance and GPU parallelism on this machine (~20–30 seconds).',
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
    login_wrong: 'Wrong PIN / token',
    login_locked: 'Too many wrong attempts, try again later',
    cfg_listen_addr: 'Web listen address / port (default 127.0.0.1:8300, 0.0.0.0:8300 = local network with PIN)',
    cfg_pin_lbl: 'Access PIN / Token',
    cfg_pin_ph: 'Leave empty to keep current',
    cfg_web_en: 'Enable Web server automatically',
    cfg_clear_pin: 'Clear existing PIN / Token',
    cfg_nopin_tailscale: 'No PIN through Tailscale',
    cfg_nopin_local: 'No PIN from this PC and its local network',
    cfg_nopin_help: 'Without a PIN, every device on these networks can control Reforge and browse the folders of the PC. Leave the local network off on a laptop used on public Wi-Fi. Takes effect at once.',
    cfg_sec4_title: '4. Phone notifications',
    cfg_ntf_en: 'Tell me when a run finishes, stops or loses the graphics card',
    cfg_ntf_topic: 'Secret channel',
    btn_ntf_test: 'Send a test',
    cfg_ntf_open: 'Open the channel in the ntfy app',
    cfg_ntf_help: 'Install the free ntfy app (Android, iPhone), no account needed, then subscribe to this channel. Its name works like a password: anyone who knows it can read the messages. They pass through the server shown and hold only counts, sizes and durations, never names of videos or folders.',
    cfg_ntf_server: 'Server:',
    ntf_test_ok: 'Test message sent. Remember to save.',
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

// The program has one display language: the server writes it in <html lang>.
let currentLang = I18N[document.documentElement.lang] ? document.documentElement.lang : 'en';
let cachedRuns = null;
let connKey = 'conn_connecting';
let hasPIN = false;

function t(key) {
  return I18N[currentLang][key] || key;
}

// noteLabel names a result code of the database, such as low_quality. A code
// may be followed by ": " and a detail, which stays as it is.
function noteLabel(text) {
  const code = String(text).split(':')[0];
  const label = I18N[currentLang]['note_' + code];
  if (!label) return text;
  return code === 'incomplete' ? label : label + String(text).slice(code.length);
}

async function setLang(lang) {
  if (lang === currentLang) return;
  try {
    const r = await apiFetch('./api/language', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({language: lang})
    });
    const d = await r.json();
    if (!r.ok) { showToast(d.error); return; }
    if (latestSnap) latestSnap.language = lang;
    showLang(lang);
  } catch (e) {
    showToast(e.message);
  }
}

function showLang(lang) {
  if (!I18N[lang] || lang === currentLang) return;
  currentLang = lang;
  applyI18n();
  refreshDriveLabels();
  document.getElementById('activeJobsList').dataset.sig = '';
  if (latestSnap) {
    lastQueueSig = '';
    renderSnapshot(latestSnap);
  }
  renderSelectedPaths();
  if (activeTab === 'runs') {
    if (cachedRuns) renderRunsList(cachedRuns);
    if (requestedRunId > 0) selectRun(requestedRunId);
  }
  if (cachedDashboard) renderDashboardData(cachedDashboard);
  if (originals) { renderOriginals(); renderOriginalsOffer(); }
  if (lastAdvisorReport) renderAdvisorReport(lastAdvisorReport);
  if (currentDirPath) browsePath(currentDirPath);
}

// refreshDriveLabels translates the free space in the drive lists and keeps the
// choices of the user.
async function refreshDriveLabels() {
  const lists = ['drivePicker', 'cfgOutputDrive', 'defOutputDrive'].map(id => document.getElementById(id));
  if (lists[0].options.length === 0) return; // not loaded yet
  try {
    const drives = await (await apiFetch('./api/fs/drives')).json();
    drives.forEach(d => lists.forEach(l => {
      const opt = Array.from(l.options).find(o => o.value === d.root);
      if (opt) opt.textContent = d.label || d.root;
    }));
  } catch (e) {
    showToast(e.message);
  }
}

function applyI18n() {
  const bEn = document.getElementById('langBtnEn');
  const bFr = document.getElementById('langBtnFr');
  if (bEn) bEn.classList.toggle('active', currentLang === 'en');
  if (bFr) bFr.classList.toggle('active', currentLang === 'fr');
  document.documentElement.lang = currentLang;
  document.querySelectorAll('[data-i18n]').forEach(el => {
    const k = el.getAttribute('data-i18n');
    if (k) el.textContent = t(k);
  });
  ['placeholder', 'title', 'aria-label'].forEach(attr => {
    document.querySelectorAll('[data-i18n-' + attr + ']').forEach(el => {
      el.setAttribute(attr, t(el.getAttribute('data-i18n-' + attr)));
    });
  });
  const btnSA = document.getElementById('btnStopAfter');
  const btnSN = document.getElementById('btnStopNow');
  if (btnSA) btnSA.textContent = t('btn_stop_after');
  if (btnSN) btnSN.textContent = t('btn_stop_now');
  document.getElementById('hdrConn').textContent = t(connKey);
  document.getElementById('defAuthStatus').textContent = t(hasPIN ? 'pin_set' : 'pin_none');
}

function fmtCodec(raw) {
  const s = String(raw || '').trim();
  if (!s || s === '[0][0][0][0]' || s.toLowerCase() === '0x0000' || s.toLowerCase() === 'unknown') return '?';
  if (s === '[27][0][0][0]') return 'H264';
  if (s === '[36][0][0][0]') return 'HEVC';
  if (s === '[2][0][0][0]' || s === '[1][0][0][0]') return 'MPEG2';
  return s.toUpperCase();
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

// Hash-URL Tabs (#live, #launch, #runs, #runs/42, #dashboard, #originals, #config)
const validTabs = new Set(['live', 'launch', 'runs', 'dashboard', 'originals', 'config']);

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
  if (tab === 'originals') loadOriginals();
  if (tab === 'config') loadDefaultConfig();
  if (tab === 'live' && liveConcChart) liveConcChart.resize();
  if (tab === 'live') refreshOriginalsOffer();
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
    if (sseConnected) askPIN(null); // let in without PIN, but not for this action
    else document.getElementById('authModal').classList.add('open');
    throw new Error(t('auth_required'));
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
    showToast(t(r.status === 429 ? 'login_locked' : 'login_wrong'));
    return;
  }
  const next = afterLogin;
  closeLogin();
  bootRealtime();
  if (next) next();
}

// Set while an action asks for the PIN of a visitor who could enter without it.
let afterLogin = null;

function askPIN(next) {
  afterLogin = next;
  document.getElementById('authTokenInput').value = '';
  document.getElementById('authCancel').style.display = '';
  document.getElementById('authModal').classList.add('open');
}

function closeLogin() {
  afterLogin = null;
  document.getElementById('authCancel').style.display = 'none';
  document.getElementById('authModal').classList.remove('open');
}

let sseConnected = false;
let sseReconnectTimer = 0;
let sseWatchdogTimer = 0;
let fallbackPollTimer = 0;

function showConn(key, color) {
  connKey = key;
  const el = document.getElementById('hdrConn');
  el.textContent = t(key);
  el.style.color = color;
}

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
    showConn('conn_reconn', '#fcd34d');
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
    showConn('conn_live', '#86efac');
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
    showConn('conn_reconn', '#fcd34d');
    startFallbackPoll();
    if (evtSource && evtSource.readyState === EventSource.CLOSED) {
      scheduleSSEReconnect();
    }
  };
  resetSSEWatchdog();
}

function renderSnapshot(s) {
  latestSnap = s;
  if (s.language !== currentLang) { showLang(s.language); return; }
  document.getElementById('hdrVersion').textContent = 'v' + String(s.version || '—').replace(/^v/, '');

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
  document.getElementById('kpiSkipped').textContent = (st.filesSkipped || 0) + ' ' + t('kpi_skipped_word');
  document.getElementById('kpiImproved').textContent = st.filesImproved || 0;
  document.getElementById('kpiDiscarded').textContent = (st.filesDiscarded || 0) + ' ' + t('kpi_discarded_word') + ' · ' + (st.filesLowQuality || 0) + ' ' + t('kpi_low_vmaf');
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
    qbSub.textContent = '+ ' + batches.length + ' ' + t('batches_word');
    qbBox.style.display = 'block';
    qbBox.innerHTML = batches.map(b => {
      const req = b.request || {};
      const pathsTxt = (req.paths || []).join(', ');
      return '<div class="job-row" style="padding:0.55rem 0.8rem; border-color:var(--accent);">' +
        '<div style="display:flex; justify-content:space-between; align-items:center; gap:0.5rem;">' +
          '<div><span class="badge b-av1">' + esc(t('batch_word')) + ' #' + b.id + '</span> <strong>' + esc(pathsTxt) + '</strong> ' +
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

  refreshOriginalsOffer();

  // Launch tab availability banner
  const banner = document.getElementById('launchBannerCard');
  const startBtn = document.getElementById('btnStartRun');
  const isBusy = busyStates.includes(s.state);
  if (!s.canStartRun) {
    banner.style.display = 'block';
    startBtn.disabled = true;
    document.getElementById('launchBannerText').textContent = t('launch_unavailable');
  } else if (isBusy) {
    banner.style.display = 'block';
    startBtn.disabled = false;
    startBtn.textContent = '➕ ' + t('queue_title');
    document.getElementById('launchBannerText').textContent =
      t('launch_busy');
  } else {
    banner.style.display = 'none';
    startBtn.disabled = false;
    startBtn.textContent = t('btn_start');
  }
}

const collapsedQueueFolders = new Set();

function toggleQueueFolder(folderKey) {
  if (collapsedQueueFolders.has(folderKey)) collapsedQueueFolders.delete(folderKey);
  else collapsedQueueFolders.add(folderKey);
  document.querySelectorAll('#queueFilesBox .rf-folder-card').forEach(card => {
    if (card.getAttribute('data-qfolder') === folderKey) {
      card.classList.toggle('collapsed', collapsedQueueFolders.has(folderKey));
    }
  });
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
  const sig = currentLang + '|' + totalWaiting + '|' + qFiles.map(f => f.fileNum + ':' + f.status + ':' + (f.pct || 0) + ':' + (f.stage || '')).join(';');
  if (sig === lastQueueSig) return;
  lastQueueSig = sig;

  // Group queue files by folder while preserving exact processing order
  const groups = [];
  const groupMap = new Map();
  qFiles.forEach(f => {
    const key = f.folder || '';
    let g = groupMap.get(key);
    if (!g) {
      g = { folder: key, label: key || t('root_folder'), files: [], totalBytes: 0, waitingCount: 0, activeCount: 0 };
      groupMap.set(key, g);
      groups.push(g);
    }
    g.files.push(f);
    g.totalBytes += (f.sizeBytes || 0);
    if (f.status === 'active') g.activeCount++;
    else g.waitingCount++;
  });

  const folderSVG = '<svg class="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"/></svg>';

  const html = groups.map(g => {
    const isCollapsed = collapsedQueueFolders.has(g.folder);
    const activePill = g.activeCount > 0
      ? '<span class="badge b-av1" style="margin-left:0.35rem;">' + esc(t('status_active')) + ' ×' + g.activeCount + '</span>'
      : '';
    const removeFolderBtn = g.waitingCount > 0
      ? '<button type="button" class="btn btn-sm btn-danger" data-qfolder="' + esc(g.folder) + '" onclick="event.stopPropagation(); removeQueueFolder(this.dataset.qfolder)">' + esc(t('btn_remove_folder')) + '</button>'
      : '';

    const rows = g.files.map(f => {
      let badge = '<span class="badge">' + esc(t('status_pending')) + '</span>';
      let rowCls = '';
      const canRemove = f.status !== 'active';
      if (f.status === 'active') {
        rowCls = ' class="row-active"';
        badge = '<span class="badge b-av1">' + esc(t('status_active')) + (f.pct > 0 ? ' · ' + f.pct + '%' : '') + '</span>';
      } else if (f.status === 'ready') {
        badge = '<span class="badge b-ok">' + esc(t('status_ready')) + (f.detail ? ' (' + esc(f.detail) + ')' : '') + '</span>';
      } else if (f.status === 'analyzing') {
        badge = '<span class="badge b-hevc">' + esc(t('status_analyzing')) + '</span>';
      }
      const actionCell = canRemove
        ? '<button type="button" class="btn btn-sm btn-danger" title="' + esc(t('btn_remove_file')) + '" onclick="removeQueueFile(' + f.fileNum + ')">✕</button>'
        : '<span class="muted" title="' + esc(t('status_active')) + '">—</span>';
      return '<tr' + rowCls + '>' +
        '<td class="muted">' + f.fileNum + '</td>' +
        '<td>' + badge + '</td>' +
        '<td>' + esc(f.name) + (f.status === 'active' && f.stage ? ' <span class="muted">(' + esc(f.stage) + ')</span>' : '') + '</td>' +
        '<td>' + (f.heightP > 0 ? f.heightP + 'p' : '—') + '</td>' +
        '<td>' + fmtBytes(f.sizeBytes) + '</td>' +
        '<td style="text-align:right; width:48px;">' + actionCell + '</td>' +
      '</tr>';
    }).join('');

    return '<div class="rf-folder-card' + (isCollapsed ? ' collapsed' : '') + '" data-qfolder="' + esc(g.folder) + '">' +
      '<div class="rf-folder-hdr" onclick="toggleQueueFolder(this.parentElement.dataset.qfolder)">' +
        '<div class="rf-folder-row1">' +
          '<div class="rf-folder-title"><span class="run-folder-caret">▾</span>' + folderSVG +
            '<span class="rf-folder-name">' + esc(g.label) + '</span>' +
            '<span class="rf-folder-count">(' + g.files.length + ' · ' + fmtBytes(g.totalBytes) + ')</span>' +
            activePill +
          '</div>' +
          '<div style="display:flex; align-items:center; gap:0.45rem;">' + removeFolderBtn + '</div>' +
        '</div>' +
      '</div>' +
      '<div class="rf-folder-body">' +
        '<div class="table-wrap"><table><thead><tr>' +
          '<th>#</th><th>' + esc(t('col_status')) + '</th><th>' + esc(t('col_file')) + '</th><th>' + esc(t('col_res')) + '</th><th>' + esc(t('col_size')) + '</th><th></th>' +
        '</tr></thead><tbody>' + rows + '</tbody></table></div>' +
      '</div>' +
    '</div>';
  }).join('');

  const moreNote = totalWaiting > qFiles.length
    ? '<div class="muted" style="margin-top:0.5rem;">… +' + (totalWaiting - qFiles.length) + '</div>'
    : '';
  qfBox.innerHTML = html + moreNote;
}

function renderConcurrencyChart(domId, existingChart, samples) {
  const el = document.getElementById(domId);
  if (!el || typeof echarts === 'undefined') return existingChart;
  const chart = existingChart || echarts.init(el);
  const times = samples.map(p => localClock(p.ts));
  const activeVals = samples.map(p => p.activeWorkers || 0);
  const maxVals = samples.map(p => p.maxWorkers || 1);
  const stateKeys = { full: 'act_full', eco_throttled: 'act_eco_throttled', auto_paused: 'act_paused_auto', manual_paused: 'act_paused_manual' };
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
        return '<strong>' + esc(times[idx]) + '</strong> (' + esc(t(stateKeys[st] || st)) + ')<br/>' +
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
    if (!r.ok) showToast(t('err_remove_batch'));
  } catch (e) {
    showToast(e.message);
  }
}

async function removeQueueFile(fileNum) {
  try {
    const r = await apiFetch('./api/queue/remove', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({fileNum})
    });
    const d = await r.json().catch(() => ({}));
    if (!r.ok) {
      showToast(d.error || t('err_remove_file'));
      return;
    }
    showToast(t('queue_removed_file'));
    if (window._showingFullQueue) loadFullQueue();
  } catch (e) {
    showToast(e.message);
  }
}

async function removeQueueFolder(folder) {
  try {
    const r = await apiFetch('./api/queue/remove', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({folder})
    });
    const d = await r.json().catch(() => ({}));
    if (!r.ok) {
      showToast(d.error || t('err_remove_folder'));
      return;
    }
    const n = d.removed || 1;
    showToast(t('queue_removed_folder') + ' (' + n + ')');
    if (window._showingFullQueue) loadFullQueue();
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
  detail.textContent = t('act_last_input') + ' ' + idleTxt + ' — ' + t('act_threshold') + ' ' + (a.idleMinutes || 3) + ' min';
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
    if (!r.ok) { showToast(d.error || t('err_mode')); return; }
    modeSel._dirty = false;
    idleInp._dirty = false;
    renderActivity(d);
    showToast(t('mode_applied') + ' ' + modeSel.options[modeSel.selectedIndex].text);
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
    if (!r.ok) showToast(d.error || t('err_action'));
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
    outSel.innerHTML = '<option value="" data-i18n="opt_same_drive">' + esc(t('opt_same_drive')) + '</option>';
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
    defOut.innerHTML = '<option value="" data-i18n="opt_ask_tui">' + esc(t('opt_ask_tui')) + '</option>' +
      '<option value="same" data-i18n="opt_same_drive">' + esc(t('opt_same_drive')) + '</option>';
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
    document.getElementById('defWebListenAddr').value = c.webListenAddr || '127.0.0.1:8300';
    document.getElementById('defNewAuthToken').value = '';
    document.getElementById('defClearAuthToken').checked = false;
    document.getElementById('defNoPinTailscale').checked = !!c.noPinTailscale;
    document.getElementById('defNoPinLocal').checked = !!c.noPinLocal;
    document.getElementById('defNotifyEnabled').checked = !!c.notifyEnabled;
    document.getElementById('defNotifyTopic').value = c.notifyTopic || '';
    document.getElementById('notifyServer').textContent = c.notifyServer;
    onNotifyChange();
    hasPIN = c.hasAuthToken;
    document.getElementById('defAuthStatus').textContent = t(hasPIN ? 'pin_set' : 'pin_none');
  } catch (e) {
    showToast(e.message);
  }
}

// newNotifyTopic returns a channel name that nobody can guess.
function newNotifyTopic() {
  const abc = 'abcdefghijkmnpqrstuvwxyz23456789'; // 32 characters
  return 'reforge-' + Array.from(crypto.getRandomValues(new Uint8Array(20)), b => abc[b % 32]).join('');
}

function onNotifyChange() {
  const on = document.getElementById('defNotifyEnabled').checked;
  const topic = document.getElementById('defNotifyTopic');
  if (on && !topic.value && document.activeElement !== topic) topic.value = newNotifyTopic();
  document.getElementById('notifyDetails').style.display = on ? 'block' : 'none';
  const server = document.getElementById('notifyServer').textContent;
  const host = server.replace(/^https?:\/\//, '');
  // Only the Android app opens ntfy:// links.
  const android = /Android/i.test(navigator.userAgent);
  const name = encodeURIComponent(topic.value.trim());
  const link = document.getElementById('notifyOpen');
  link.style.display = android ? '' : 'none';
  link.href = 'ntfy://' + host + '/' + name + '?display=Reforge' + (server.startsWith('http://') ? '&secure=false' : '');
}

async function testNotification() {
  const btn = document.getElementById('btnNotifyTest');
  btn.disabled = true;
  try {
    const r = await apiFetch('./api/notify/test', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({topic: document.getElementById('defNotifyTopic').value})
    });
    const d = await r.json();
    showToast(r.ok ? t('ntf_test_ok') : d.error);
  } catch (e) {
    showToast(e.message);
  } finally {
    btn.disabled = false;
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
    clearAuthToken: document.getElementById('defClearAuthToken').checked,
    noPinTailscale: document.getElementById('defNoPinTailscale').checked,
    noPinLocal: document.getElementById('defNoPinLocal').checked,
    notifyEnabled: document.getElementById('defNotifyEnabled').checked,
    notifyTopic: document.getElementById('defNotifyTopic').value.trim()
  };
  try {
    const r = await apiFetch('./api/config', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify(payload)
    });
    const d = await r.json();
    if (!r.ok) { showToast(d.error || t('err_save')); return; }
    document.getElementById('cfgRestartBanner').style.display = d.restartRequired ? 'block' : 'none';
    await loadDefaultConfig(false);
    showToast(t('cfg_saved'));
  } catch (e) {
    showToast(e.message);
  }
}

let lastAdvisorReport = null;

async function runPCAdvisor() {
  const btn = document.getElementById('btnRunAdvisor');
  const box = document.getElementById('advisorResultBox');
  btn.disabled = true;
  btn.textContent = t('adv_running');
  box.removeAttribute('data-i18n');
  box.innerHTML = '<div class="muted">' + esc(t('adv_running_body')) + '</div>';
  try {
    const r = await apiFetch('./api/advisor/run', { method: 'POST' });
    const d = await r.json();
    if (!r.ok) {
      box.innerHTML = '<div class="muted" style="color:var(--err);">' + esc(t('error_prefix')) + ' ' + esc(d.error || t('adv_failed')) + '</div>';
      return;
    }
    lastAdvisorReport = d;
    renderAdvisorReport(d);
  } catch (e) {
    box.innerHTML = '<div class="muted" style="color:var(--err);">' + esc(t('error_prefix')) + ' ' + esc(e.message) + '</div>';
  } finally {
    btn.disabled = false;
    btn.textContent = t('adv_btn');
  }
}

function renderAdvisorReport(d) {
  const box = document.getElementById('advisorResultBox');
  const rows = (d.results || []).map(res => {
    if (res.error) {
      return '<tr><td>' + esc(res.label) + '</td><td colspan="4" style="color:var(--err);">' + esc(res.error) + '</td></tr>';
    }
    const diff = res.sizeVsHevcPct ? (res.sizeVsHevcPct < 0 ? res.sizeVsHevcPct.toFixed(0) + '% vs HEVC' : '+' + res.sizeVsHevcPct.toFixed(0) + '% vs HEVC') : esc(t('adv_reference'));
    let parCell = res.parallelJobs === 1 ? '1 job' : res.parallelJobs + ' jobs';
    if (res.parallelJobs > 1 && res.parallelFps > 0) {
      const gain = res.parallelGainPct >= 1 ? ', +' + res.parallelGainPct.toFixed(0) + '% vs 1 job' : '';
      parCell += ' <span class="muted">(' + res.parallelFps.toFixed(0) + ' fps total' + gain + ')</span>';
    }
    return '<tr>' +
      '<td><strong>' + esc(res.encoder) + '</strong> <span class="badge ' + (res.kind === 'GPU' ? 'b-hevc' : 'b-av1') + '">' + esc(res.kind) + '</span></td>' +
      '<td>' + res.fps.toFixed(1) + ' fps (' + res.speedX.toFixed(1) + '×)</td>' +
      '<td>' + fmtBytes(res.outputBytes) + ' <span class="muted">(' + diff + ')</span></td>' +
      '<td>' + (res.vmaf > 0 ? res.vmaf.toFixed(1) : '—') + '</td>' +
      '<td>' + parCell + '</td>' +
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
        '<button class="btn btn-sm btn-primary" onclick="applyAdvisorRec(' + idx + ')">' + esc(t('adv_apply')) + '</button>' +
      '</div>' +
    '</div>'
  ).join('');

  box.innerHTML =
    '<div class="muted" style="margin-bottom:0.55rem;">CPU : ' + d.cpuCores + ' threads · ' + esc(t('adv_done_in')) + ' ' + (d.durationMs / 1000).toFixed(1) + ' s</div>' +
    '<div class="table-wrap"><table><thead><tr><th>' + esc(t('adv_col_encoder')) + '</th><th>' + esc(t('adv_col_speed')) + '</th><th>' + esc(t('adv_col_size')) + '</th><th>VMAF</th><th>' + esc(t('adv_col_parallel')) + '</th></tr></thead><tbody>' + rows + '</tbody></table></div>' +
    cards;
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
    if (!r.ok) { showToast(d.error || t('err_read_dir')); return; }
    currentDirPath = d.path;
    currentDirParent = d.parent || '';
    document.getElementById('currentBrowsePath').textContent = d.path;
    document.getElementById('currentBrowseVideos').textContent =
      d.directVideoFiles > 0 ? ' — ' + d.directVideoFiles + ' ' + t('direct_videos') + ' (' + fmtBytes(d.directVideoBytes) + ')' : '';
    const box = document.getElementById('dirList');
    if (!d.subdirs || d.subdirs.length === 0) {
      box.innerHTML = '<div class="muted" style="padding:0.6rem;">' + esc(t('no_subdirs')) + '</div>';
    } else {
      box.innerHTML = d.subdirs.map(sub =>
        '<div class="dir-item" data-path="' + esc(sub.path) + '" onclick="browsePath(this.dataset.path)">' +
          '<span>📁 ' + esc(sub.name) + '</span>' +
          '<button class="btn btn-sm" data-path="' + esc(sub.path) + '" onclick="event.stopPropagation(); addPath(this.dataset.path)">+ ' + esc(t('btn_add')) + '</button>' +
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

// A retry handles the rejected files only, whatever their codec: the options
// that widen the selection do not apply to it.
function onRetryRejectedChange() {
  const on = document.getElementById('cfgRetryRejected').checked;
  for (const id of ['cfgForceHevc', 'cfgForceAv1', 'cfgBypass']) {
    document.getElementById(id).disabled = on;
  }
}

async function startRemoteRun() {
  if (selectedPaths.length === 0) {
    showToast(t('need_folder'));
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
    retryRejected: document.getElementById('cfgRetryRejected').checked,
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
      showToast(d.error || t('err_start'));
      return;
    }
    selectedPaths = [];
    renderSelectedPaths();
    document.getElementById('cfgRetryRejected').checked = false; // asked for once, not for the next run
    onRetryRejectedChange();
    showToast(t(d.queued ? 'run_queued' : 'run_started'));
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
  const mobNav = document.getElementById('mobileRunNav');
  const mobSel = document.getElementById('mobileRunSelect');
  if (!runs || runs.length === 0) {
    pane.innerHTML = '<div class="muted">' + esc(t('runs_none')) + '</div>';
    if (mobNav) mobNav.style.display = 'none';
    return;
  }
  if (mobNav) mobNav.style.display = '';
  if (mobSel) {
    mobSel.innerHTML = runs.map((run, idx) => {
      const saved = Math.max(0, (run.OriginalBytes || 0) - (run.ConvertedBytes || 0));
      const dt = localTime(run.StartedAt);
      const sel = (requestedRunId === run.ID) ? ' selected' : '';
      return '<option value="' + run.ID + '"' + sel + '>(' + (idx + 1) + '/' + runs.length + ') Run #' + run.ID + ' · ' + esc(dt) + ' · +' + fmtBytes(saved) + '</option>';
    }).join('');
  }
  pane.innerHTML = runs.map(run => {
    const saved = (run.OriginalBytes || 0) - (run.ConvertedBytes || 0);
    const pct = run.OriginalBytes > 0 ? ((saved / run.OriginalBytes) * 100).toFixed(1) + '%' : '0%';
    const isAv1 = (run.Encoder || '').includes('av1');
    const badge = '<span class="badge ' + (isAv1 ? 'b-av1' : 'b-hevc') + '">' + esc(run.Encoder || 'auto') + '</span>';
    const pj = run.ParallelJobs > 0 ? ' · ' + run.ParallelJobs + ' threads' : '';
    const paths = run.SourcePaths || [];
    const primaryPath = paths.length > 0 ? paths[0] : '';
    const moreCount = paths.length > 1 ? ' (+' + (paths.length - 1) + ')' : '';
    const activeCls = (requestedRunId === run.ID) ? ' active' : '';
    const folderSVG = '<svg class="ico" style="width:14px;height:14px;color:var(--warn);" viewBox="0 0 24 24"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>';
    return '<div class="run-card' + activeCls + '" id="rcard-' + run.ID + '" onclick="selectRun(' + run.ID + ')">' +
      '<div class="run-card-head">' +
        '<span class="run-card-title">Run #' + run.ID + '</span>' + badge +
      '</div>' +
      '<div class="run-card-meta">' + esc(localTime(run.StartedAt)) + pj + '</div>' +
      (primaryPath ? '<div class="run-card-folder">' + folderSVG + '<span class="run-card-folder-path" title="' + esc(primaryPath) + '">' + esc(primaryPath) + '</span>' + (moreCount ? '<span class="run-card-more">' + moreCount + '</span>' : '') + '</div>' : '') +
      '<div class="run-card-foot">' +
        '<span class="mono">' + (run.AttachedTotal || run.FileCount || 0) + ' ' + esc(t('runs_files_word')) + '</span>' +
        '<span class="run-card-saved">' + esc(t('runs_gain_word')) + ': ' + fmtBytes(saved > 0 ? saved : 0) + ' (' + pct + ')</span>' +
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

function stepRun(delta) {
  if (!cachedRuns || !cachedRuns.length) return;
  const idx = cachedRuns.findIndex(x => x.ID === requestedRunId);
  const nextIdx = (idx < 0 ? 0 : idx) + delta;
  if (nextIdx >= 0 && nextIdx < cachedRuns.length) {
    selectRun(cachedRuns[nextIdx].ID);
  }
}

function updateMobileRunNav(id) {
  const mobSel = document.getElementById('mobileRunSelect');
  if (mobSel) mobSel.value = String(id);
  if (!cachedRuns || !cachedRuns.length) return;
  const idx = cachedRuns.findIndex(x => x.ID === id);
  const prevBtn = document.getElementById('btnRunPrev');
  const nextBtn = document.getElementById('btnRunNext');
  if (prevBtn) prevBtn.disabled = (idx <= 0);
  if (nextBtn) nextBtn.disabled = (idx < 0 || idx >= cachedRuns.length - 1);
}

async function selectRun(id) {
  requestedRunId = id;
  if (activeTab === 'runs') {
    const h = '#runs/' + id;
    if (window.location.hash !== h) history.replaceState(null, '', h);
  }
  document.querySelectorAll('.run-card').forEach(el => el.classList.remove('active'));
  const card = document.getElementById('rcard-' + id);
  if (card) {
    card.classList.add('active');
    if (window.innerWidth <= 860 && card.scrollIntoView) {
      card.scrollIntoView({ behavior: 'smooth', block: 'nearest', inline: 'start' });
    }
  }
  updateMobileRunNav(id);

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

    let metaHTML = '<div class="card orig-offer" id="runOriginals" data-run="' + id + '" style="display:none;"></div>';
    if (runMeta && runMeta.SourcePaths && runMeta.SourcePaths.length > 0) {
      const sortedPaths = runMeta.SourcePaths.slice().sort((a, b) => {
        const al = a.toLowerCase(), bl = b.toLowerCase();
        return al < bl ? -1 : (al > bl ? 1 : 0);
      });
      metaHTML += '<div class="card" style="padding:0.65rem 0.9rem; margin-bottom:0.75rem;">' +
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
      // Find shared parent directory prefix across folders so we don't repeat D:\Media_Archive\ 150 times
      const parentDirs = groups.map(g => parentFolderOf(g.dir));
      const firstParent = parentDirs[0] || '';
      const sharedParent = (groups.length > 1 && firstParent && parentDirs.every(p => p.toLowerCase() === firstParent.toLowerCase())) ? firstParent : '';
      let groupsWithSavings = 0;

      const folderSVG = '<svg class="ico" style="width:15px;height:15px;color:var(--warn);" viewBox="0 0 24 24"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>';

      const foldersHTML = groups.map((g, gi) => {
        const saved = Math.max(0, g.orig - g.final);
        if (saved > 0) groupsWithSavings++;
        const pct = g.orig > 0 ? (saved / g.orig * 100) : 0;
        const shortName = (g.dir || '—').split(/[\\/]/).filter(Boolean).pop() || g.dir;
        const subParent = (!sharedParent && parentFolderOf(g.dir)) ? parentFolderOf(g.dir) : '';

        let rightPill = '<span class="badge">0 B</span>';
        if (g.errs > 0) {
          rightPill = '<span class="badge b-err">' + g.errs + ' ' + esc(t('err_word')) + '</span>';
        } else if (saved > 0) {
          rightPill = '<span class="badge b-ok">−' + fmtBytes(saved) + ' (' + pct.toFixed(1) + '%)</span>';
        }

        const sizeLine = saved > 0
          ? fmtBytes(g.orig) + ' → <span style="color:var(--ok);">' + fmtBytes(g.final) + '</span> · ' + g.kept + '/' + g.files.length + ' ' + esc(t('kept_badge')).replace(/^✓\s*/, '')
          : fmtBytes(g.orig) + ' · ' + g.files.length + ' ' + esc(t('runs_files_word'));

        const desktopRows = g.files.map(f => {
          const name = (f.SourcePath || f.FileHash || '').split(/[\\/]/).pop();
          let stBadge = '<span class="badge b-ok">' + esc(t('kept_badge')) + '</span>';
          if (f.Error) stBadge = '<span class="badge b-err" title="' + esc(f.Error) + '">✗ ' + esc(noteLabel(f.Error)) + '</span>';
          else if (f.Note === 'not_beneficial' || f.Note === 'low_quality') stBadge = '<span class="badge b-warn">~ ' + esc(noteLabel(f.Note)) + '</span>';
          else if (f.Note) stBadge = '<span class="badge">= ' + esc(noteLabel(f.Note)) + '</span>';
          const codecs = esc(fmtCodec(f.SourceCodec) + (f.TargetCodec ? ' → ' + f.TargetCodec.toUpperCase() : ''));
          const crf = f.EffectiveCRF > 0 ? 'q=' + f.EffectiveCRF : '—';
          const vmaf = f.VMAFScore > 0 ? f.VMAFScore.toFixed(1) : '—';
          const sizes = f.ConvertedSize > 0 && !f.Note && !f.Error
            ? fmtBytes(f.OriginalSize) + ' → <span style="color:var(--ok);">' + fmtBytes(f.ConvertedSize) + '</span>'
            : fmtBytes(f.OriginalSize);
          return '<tr><td>' + stBadge + '</td><td class="mono" style="word-break:break-word;">' + esc(name) + '</td><td class="mono">' + codecs + '</td><td class="mono">' + crf + '</td><td class="mono">' + vmaf + '</td><td class="mono">' + sizes + '</td></tr>';
        }).join('');

        const mobileItems = g.files.map(f => {
          const name = (f.SourcePath || f.FileHash || '').split(/[\\/]/).pop();
          let stBadge = '<span class="badge b-ok">' + esc(t('kept_badge')) + '</span>';
          if (f.Error) stBadge = '<span class="badge b-err" title="' + esc(f.Error) + '">✗ ' + esc(noteLabel(f.Error)) + '</span>';
          else if (f.Note === 'not_beneficial' || f.Note === 'low_quality') stBadge = '<span class="badge b-warn">~ ' + esc(noteLabel(f.Note)) + '</span>';
          else if (f.Note) stBadge = '<span class="badge">= ' + esc(noteLabel(f.Note)) + '</span>';
          const codecs = esc(fmtCodec(f.SourceCodec) + (f.TargetCodec ? ' → ' + f.TargetCodec.toUpperCase() : ''));
          const crf = f.EffectiveCRF > 0 ? ' · q=' + f.EffectiveCRF : '';
          const vmaf = f.VMAFScore > 0 ? ' · VMAF ' + f.VMAFScore.toFixed(1) : '';
          const sizes = f.ConvertedSize > 0 && !f.Note && !f.Error
            ? fmtBytes(f.OriginalSize) + ' → <span style="color:var(--ok);">' + fmtBytes(f.ConvertedSize) + '</span>'
            : fmtBytes(f.OriginalSize);
          return '<div class="rf-file-item">' +
            '<div class="rf-file-top"><span class="rf-file-name">' + esc(name) + '</span>' + stBadge + '</div>' +
            '<div class="rf-file-meta"><span>' + codecs + crf + vmaf + '</span><span>' + sizes + '</span></div>' +
          '</div>';
        }).join('');

        const cls = (defaultCollapsed ? ' collapsed' : '') + (saved > 0 ? ' has-savings' : '');
        return '<div class="rf-folder-card' + cls + '" data-grp="' + gi + '" data-saved="' + (saved > 0 ? '1' : '0') + '">' +
          '<div class="rf-folder-hdr" onclick="toggleRunFolder(' + gi + ')" title="' + esc(g.dir) + '">' +
            '<div class="rf-folder-row1">' +
              '<div class="rf-folder-title"><span class="run-folder-caret">▾</span>' + folderSVG +
                '<span class="rf-folder-name">' + esc(shortName) + '</span>' +
                '<span class="rf-folder-count">(' + g.files.length + ')</span></div>' +
              rightPill +
            '</div>' +
            '<div class="rf-folder-row2">' +
              '<span>' + sizeLine + '</span>' +
              (subParent ? '<span class="rf-folder-parent">' + esc(subParent) + '</span>' : '') +
            '</div>' +
          '</div>' +
          '<div class="rf-folder-body">' +
            '<div class="table-wrap" style="border:none; border-radius:0;"><table><thead><tr>' +
              '<th>' + esc(t('col_status')) + '</th><th>' + esc(t('col_file')) + '</th><th>Codecs</th><th>CRF</th><th>VMAF</th><th>' + esc(t('col_size')) + '</th>' +
            '</tr></thead><tbody>' + desktopRows + '</tbody></table></div>' +
            '<div class="rf-file-list">' + mobileItems + '</div>' +
          '</div>' +
        '</div>';
      }).join('');

      const filterBtn = (groups.length > 1 && groupsWithSavings > 0 && groupsWithSavings < groups.length)
        ? '<button class="btn btn-sm" id="btnFilterSavedFolders" onclick="toggleFilterSavedFolders()">' + esc(t('runs_filter_saved')) + ' (' + groupsWithSavings + ')</button>'
        : '';

      const barHTML = '<div class="run-folder-bar">' +
        '<div class="muted" style="font-size:0.8rem;">' + groups.length + ' ' + esc(t('runs_folders_lbl')) + ' · ' + files.length + ' ' + esc(t('runs_files_word')) + '</div>' +
        '<div class="controls-bar">' +
        filterBtn +
        '<button class="btn btn-sm" onclick="setAllRunFolders(false)">' + esc(t('runs_expand_all')) + '</button>' +
        '<button class="btn btn-sm" onclick="setAllRunFolders(true)">' + esc(t('runs_collapse_all')) + '</button>' +
        '</div></div>' +
        (sharedParent ? '<div class="rf-root-hint">' + esc(t('runs_root_lbl')) + ' ' + esc(sharedParent) + '</div>' : '');

      detail.innerHTML = metaHTML + concHTML + barHTML + '<div class="rf-folder-list">' + foldersHTML + '</div>';
    }
    refreshOriginalsOffer();
    renderRunOriginals();
    if (samples && samples.length > 0) {
      runConcChart = null;
      runConcChart = renderConcurrencyChart('chartRunConcurrency', null, samples);
    }
  } catch (e) {
    detail.innerHTML = '<div class="muted">' + esc(t('error_prefix')) + ' ' + esc(e.message) + '</div>';
  }
}

function toggleRunFolder(gi) {
  const card = document.querySelector('#runDetailPane .rf-folder-card[data-grp="' + gi + '"]');
  if (card) card.classList.toggle('collapsed');
}

function setAllRunFolders(collapse) {
  document.querySelectorAll('#runDetailPane .rf-folder-card').forEach(card => {
    card.classList.toggle('collapsed', collapse);
  });
}

function toggleFilterSavedFolders() {
  const btn = document.getElementById('btnFilterSavedFolders');
  if (!btn) return;
  const active = btn.classList.toggle('btn-primary');
  document.querySelectorAll('#runDetailPane .rf-folder-card').forEach(card => {
    const hasSaved = card.getAttribute('data-saved') === '1';
    card.classList.toggle('filtered-out', active && !hasSaved);
  });
}

// ── Dashboard & Analytics Tab ────────────────────────────────────────────────

let cachedDashboard = null;
let formatsChart = null;

// ── Originals ────────────────────────────────────────────────────────────────
let originals = null;
let originalsBusy = false;
const origTicked = new Set();
const origFailures = new Map(); // id -> result of the last attempt
const origBatchSize = 10;

const busyStates = ['setup', 'running', 'paused', 'stopping_after_current', 'stopping_now'];
let origLoadedFor = '';

// refreshOriginalsOffer checks the files again when a run starts or ends, and
// not at each update, because that wakes up the drives.
function refreshOriginalsOffer() {
  if (!latestSnap || (activeTab !== 'live' && activeTab !== 'runs')) return;
  const key = ((latestSnap.runMeta || {}).runId || 0) + ' ' + busyStates.includes(latestSnap.state);
  if (key === origLoadedFor || originalsBusy) return;
  origLoadedFor = key;
  loadOriginals();
}

function origQualitySummary(list) {
  const unmeasured = list.filter(x => !x.metric).length;
  const badge = (cls, text) => '<span class="badge ' + cls + '">' + esc(text) + '</span>';
  let html = '';
  [['vmaf', 1], ['ssim', 3]].forEach(([metric, digits]) => {
    const scores = list.filter(x => x.metric === metric).map(x => x.score);
    if (!scores.length) return;
    const low = scores.reduce((a, b) => Math.min(a, b)).toFixed(digits), high = scores.reduce((a, b) => Math.max(a, b)).toFixed(digits);
    html += badge(metric === 'vmaf' ? 'b-ok' : '', metric.toUpperCase() + ' ' + (low === high ? low : low + ' – ' + high));
  });
  if (unmeasured) html += badge('b-warn', unmeasured + ' ' + t('orig_without_score'));
  return html;
}

// renderOriginalsOffer proposes the latest finished run that still has originals,
// also days later, until the visitor chooses "Not now".
function renderOriginalsOffer() {
  const busy = latestSnap && busyStates.includes(latestSnap.state);
  const current = busy ? (latestSnap.runMeta || {}).runId : 0;
  const finished = originals.items.filter(x => x.run && x.run !== current);
  const run = finished.reduce((n, x) => Math.max(n, x.run), 0);
  const list = finished.filter(x => x.run === run);
  document.getElementById('origOffer').style.display = run > Number(localStorage.getItem('origOfferDismissed') || 0) ? '' : 'none';
  document.getElementById('origOfferTitle').textContent = t('orig_offer_title') + ' (Run #' + run + ')';
  document.getElementById('origOfferText').textContent = countAndSize(list) + ' ' + t('orig_offer_text');
  document.getElementById('origOfferQuality').innerHTML = origQualitySummary(list);
  document.getElementById('btnOfferRun').dataset.run = run;
  const all = document.getElementById('btnOfferAll');
  all.style.display = originals.items.length > list.length ? '' : 'none';
  all.textContent = t('orig_offer_all') + ' (' + fmtBytes(sumSizes(originals.items)) + ')';
}

function dismissOriginalsOffer() {
  localStorage.setItem('origOfferDismissed', document.getElementById('btnOfferRun').dataset.run);
  document.getElementById('origOffer').style.display = 'none';
}

// openOriginalsOf shows the originals of one run, or all of them for ''. With
// all, it selects them and asks for the confirmation.
function openOriginalsOf(run, all) {
  ['origDrive', 'origQuality', 'origSearch'].forEach(id => { document.getElementById(id).value = ''; });
  document.getElementById('origRun').value = run;
  if (all && !originalsBusy) origTicked.clear();
  renderOriginals();
  switchTab('originals');
  if (all) { tickOriginals(true); askTrashOriginals(); }
}

// renderRunOriginals puts the same offer in the details of a run.
function renderRunOriginals() {
  const box = document.getElementById('runOriginals');
  if (!box || !originals) return;
  const list = originals.items.filter(x => x.run === Number(box.dataset.run));
  box.style.display = list.length ? '' : 'none';
  box.innerHTML = '<div><div class="muted">' + esc(countAndSize(list) + ' ' + t('orig_offer_text')) + '</div>' +
    '<div class="orig-offer-quality">' + origQualitySummary(list) + '</div></div>' +
    '<div class="controls-bar">' +
    '<button class="btn btn-sm btn-primary" data-run="' + box.dataset.run + '" onclick="openOriginalsOf(this.dataset.run, true)">' + esc(t('orig_offer_replace')) + '</button>' +
    '<button class="btn btn-sm" data-run="' + box.dataset.run + '" onclick="openOriginalsOf(this.dataset.run)">' + esc(t('orig_offer_btn')) + '</button></div>';
}

async function loadOriginals() {
  if (originalsBusy) return;
  if (!originals) document.getElementById('origCount').textContent = t('orig_loading');
  try {
    const r = await apiFetch('./api/originals');
    const d = await r.json();
    if (!r.ok) { document.getElementById('origCount').textContent = d.error; return; }
    originals = d;
    const ids = new Set(d.items.map(x => x.id));
    [...origTicked].forEach(id => { if (!ids.has(id)) origTicked.delete(id); });
    renderOriginals();
    renderOriginalsOffer();
    renderRunOriginals();
  } catch (e) {
    showToast(e.message);
  }
}

function originalsShown() {
  const drive = document.getElementById('origDrive').value;
  const quality = document.getElementById('origQuality').value;
  const run = Number(document.getElementById('origRun').value);
  const words = document.getElementById('origSearch').value.trim().toLowerCase();
  return originals.items.filter(x =>
    (!drive || x.drive === drive) &&
    (!run || x.run === run) &&
    (!quality || (quality === 'measured') === (x.metric !== '')) &&
    (!words || x.path.toLowerCase().includes(words)));
}

const sumSizes = list => list.reduce((n, x) => n + x.size, 0);
const countAndSize = list => list.length + ' ' + t('orig_word') + (sumSizes(list) ? ' · ' + fmtBytes(sumSizes(list)) : '');

function origQualityBadge(x) {
  if (!x.metric) return '<span class="badge b-warn">' + esc(t('orig_unmeasured')) + '</span>';
  if (x.metric !== 'vmaf') return '<span class="badge">' + esc(x.metric.toUpperCase()) + ' ' + x.score.toFixed(3) + '</span>';
  return '<span class="badge b-ok">VMAF ' + x.score.toFixed(1) + '</span>' +
    (x.scoreMin > 0 ? '<div class="muted num">min ' + x.scoreMin.toFixed(1) + '</div>' : '');
}

function renderOriginals() {
  if (!originals) return;
  const drives = document.getElementById('origDrive');
  const chosen = drives.value;
  drives.innerHTML = '<option value="">' + esc(t('all_drives')) + '</option>' +
    originals.bins.map(b => '<option value="' + esc(b.drive) + '">' + esc(b.drive) + '</option>').join('');
  drives.value = originals.bins.some(b => b.drive === chosen) ? chosen : '';

  const runs = document.getElementById('origRun');
  const chosenRun = runs.value;
  const ids = [...new Set(originals.items.map(x => x.run))].filter(id => id).sort((a, b) => b - a);
  runs.innerHTML = '<option value="">' + esc(t('orig_run_all')) + '</option>' +
    ids.map(id => '<option value="' + id + '">Run #' + id + '</option>').join('');
  runs.value = ids.includes(Number(chosenRun)) ? chosenRun : '';

  document.getElementById('origBins').textContent = originals.bins.map(b => b.drive + ' (' +
    (!b.available ? t('orig_bin_none') : b.room < 0 ? t('orig_bin_ok') : t('orig_bin_room') + ' ' + fmtBytes(b.room)) + ')').join(' · ');
  const hidden = Object.keys(originals.hidden).sort().map(k => originals.hidden[k] + ' ' + t('orig_hidden_' + k));
  document.getElementById('origHidden').textContent = hidden.length ? t('orig_hidden') + ' ' + hidden.join(' · ') : '';

  const shown = originalsShown();
  const unmeasured = shown.filter(x => !x.metric).length;
  document.getElementById('origCount').textContent = originals.items.length === 0 ? t('orig_none') :
    countAndSize(shown) + (unmeasured ? ' · ' + unmeasured + ' ' + t('orig_without_score') : '');
  document.getElementById('origBody').innerHTML = shown.map((x, i) => {
    const cut = Math.max(x.path.lastIndexOf('/'), x.path.lastIndexOf(String.fromCharCode(92)));
    const fail = origFailures.get(x.id);
    return '<tr>' +
      '<td><input type="checkbox" id="orig' + i + '" data-id="' + esc(x.id) + '"' + (origTicked.has(x.id) ? ' checked' : '') + ' onchange="onOriginalTick(this)"></td>' +
      '<td><label for="orig' + i + '"><span class="orig-name">' + esc(x.path.slice(cut + 1)) + '</span>' +
        '<div class="muted orig-dir">' + esc(x.path.slice(0, cut)) + '</div>' +
        '<div class="muted orig-dir">' + esc(t('orig_copy')) + ' ' + esc(x.copyPath) + '</div></label>' +
        (fail ? '<div class="orig-fail">' + esc(origReason(fail)) + '</div>' : '') + '</td>' +
      '<td class="num">' + (x.gone ? '<span class="badge">' + esc(t('orig_gone')) + '</span>' : fmtBytes(x.size)) + ' → ' + fmtBytes(x.copySize) + '</td>' +
      '<td>' + origQualityBadge(x) + '</td>' +
      '<td class="muted num">' + esc(localTime(x.convertedAt)) + '</td>' +
    '</tr>';
  }).join('');
  renderOrigSelection();
}

function origReason(res) {
  return t('orig_err_' + res.reason) + (res.detail ? ' (' + res.detail + ')' : '');
}

const tickedOriginals = () => originals ? originals.items.filter(x => origTicked.has(x.id)) : [];

function renderOrigSelection() {
  const list = tickedOriginals();
  document.getElementById('btnOrigTrash').disabled = originalsBusy || list.length === 0;
  if (originalsBusy) return;
  const shown = new Set(originalsShown().map(x => x.id));
  const all = document.getElementById('origAll');
  const ticked = list.filter(x => shown.has(x.id)).length;
  all.checked = ticked > 0 && ticked === shown.size;
  all.indeterminate = ticked > 0 && ticked < shown.size;
  all.disabled = shown.size === 0;
  document.getElementById('origAllText').textContent = t(all.checked ? 'orig_untick' : 'orig_tick') + ' (' + shown.size + ')';
  const outside = list.filter(x => !shown.has(x.id)).length;
  const unmeasured = list.filter(x => !x.metric).length;
  document.getElementById('origSelection').textContent = t('orig_ticked') + ' ' + countAndSize(list) +
    (unmeasured ? ' · ' + unmeasured + ' ' + t('orig_without_score') : '') +
    (outside ? ' (' + outside + ' ' + t('orig_outside') + ')' : '');
}

function onOriginalTick(box) {
  if (box.checked) origTicked.add(box.dataset.id); else origTicked.delete(box.dataset.id);
  renderOrigSelection();
}

function tickOriginals(on) {
  if (!originals || originalsBusy) return;
  if (on) originalsShown().forEach(x => origTicked.add(x.id)); else origTicked.clear();
  renderOriginals();
}

function askTrashOriginals() {
  const list = tickedOriginals();
  if (!list.length || originalsBusy) return;
  const unmeasured = list.filter(x => !x.metric).length;
  const tight = originals.bins.filter(b => {
    const size = sumSizes(list.filter(x => x.drive === b.drive));
    return size > 0 && (!b.available || (b.room >= 0 && size > b.room));
  }).map(b => b.drive);
  const gone = list.filter(x => x.gone).length;
  document.getElementById('origAskCount').textContent = countAndSize(list) + (gone ? ' · ' + gone + ' ' + t('orig_ask_gone') : '');
  document.getElementById('btnOrigBinOnly').style.display = gone === list.length ? 'none' : '';
  document.getElementById('origAskUnmeasured').textContent = unmeasured ? unmeasured + ' ' + t('orig_ask_unmeasured') : '';
  document.getElementById('origAskRoom').textContent = tight.length ? tight.join(', ') + ' ' + t('orig_ask_room') : '';
  document.getElementById('origModal').classList.add('open');
}

function closeOrigModal() { document.getElementById('origModal').classList.remove('open'); }

// trashOriginals sends the ticked originals to the Recycle Bin. With replace,
// the new files also take their places.
async function trashOriginals(replace) {
  if (originalsBusy) return;
  const ids = tickedOriginals().filter(x => replace || !x.gone).map(x => x.id);
  const batch = replace ? 1 : origBatchSize; // a copy to another drive takes minutes
  originalsBusy = true;
  origFailures.clear();
  renderOrigSelection();
  const bar = document.getElementById('origSelection');
  let moved = 0, failed = 0, problem = '', needPIN = false;
  try {
    for (let i = 0; i < ids.length; i += batch) {
      bar.textContent = t('orig_moving') + ' ' + (i + 1) + ' / ' + ids.length + '…';
      const r = await fetch('./api/originals/trash', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({ids: ids.slice(i, i + batch), replace})
      });
      if (r.status === 401) { needPIN = true; break; }
      const d = await r.json();
      if (!r.ok) { problem = d.error; break; }
      d.results.forEach(res => {
        origTicked.delete(res.id);
        if (res.reason) { failed++; origFailures.set(res.id, res); } else moved++;
      });
    }
  } catch (e) {
    problem = e.message;
  }
  originalsBusy = false;
  if (needPIN) {
    renderOrigSelection();
    askPIN(() => trashOriginals(replace));
    return;
  }
  showToast(problem || moved + ' ' + t('orig_moved') + (failed ? ' · ' + failed + ' ' + t('orig_not_moved') : ''));
  await loadOriginals();
}

// Times are stored in UTC; shows them as "2026-01-31 18:05" in the time zone of the browser.
function localTime(stored) {
  const d = new Date(stored || '');
  if (isNaN(d)) return stored || '';
  const two = n => String(n).padStart(2, '0');
  return d.getFullYear() + '-' + two(d.getMonth() + 1) + '-' + two(d.getDate()) + ' ' + two(d.getHours()) + ':' + two(d.getMinutes());
}

// localClock shows a stored UTC time as "18:05:42" in the time zone of the browser.
function localClock(stored) {
  const d = new Date(stored || '');
  if (isNaN(d)) return stored || '';
  return [d.getHours(), d.getMinutes(), d.getSeconds()].map(n => String(n).padStart(2, '0')).join(':');
}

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

let dashboardRequest = 0;

// loadDashboard loads the numbers of the chosen drive, or of all drives.
async function loadDashboard() {
  const request = ++dashboardRequest;
  const drvSel = document.getElementById('dbDriveFilter');
  const prevDrv = drvSel.value;
  try {
    const r = await apiFetch('./api/dashboard?drive=' + encodeURIComponent(prevDrv));
    const d = await r.json();
    if (request !== dashboardRequest) return; // another drive was chosen meanwhile
    if (!r.ok) { showToast(d.error); return; }
    cachedDashboard = d;

    drvSel.innerHTML = '<option value="" data-i18n="all_drives">' + esc(t('all_drives')) + '</option>';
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

  document.getElementById('dbKpiGrid').innerHTML =
    '<div class="kpi"><div class="kpi-label">' + (t('db_total_files')) + '</div><div class="kpi-val">' + (st.TotalFiles || 0) + '</div>' +
      '<div class="kpi-sub">' + (t('db_kept')) + ': ' + (st.SuccessCount || 0) + ' (HEVC: ' + (st.KeptHEVC || 0) + ' · AV1: ' + (st.KeptAV1 || 0) + ')</div></div>' +
    '<div class="kpi"><div class="kpi-label">' + (t('db_total_saved')) + '</div><div class="kpi-val" style="color:var(--ok)">' + fmtBytes(saved > 0 ? saved : 0) + '</div>' +
      '<div class="kpi-sub">-' + pct + '% ' + (t('db_on_kept')) + '</div></div>' +
    '<div class="kpi"><div class="kpi-label">' + (t('db_last_days')) + '</div><div class="kpi-val" style="color:var(--accent-light)">' +
      fmtBytes((d.spaceSavedWeek && d.spaceSavedWeek.BytesSaved) || 0) + '</div>' +
      '<div class="kpi-sub">' + (t('preset_30d')) + ': ' + fmtBytes((d.spaceSavedMonth && d.spaceSavedMonth.BytesSaved) || 0) + '</div></div>' +
    '<div class="kpi"><div class="kpi-label">' + (t('db_vmaf')) + '</div><div class="kpi-val" style="color:var(--info)">' +
      (st.VMAFCount > 0 ? st.AvgVMAF.toFixed(1) : '—') + '</div>' +
      '<div class="kpi-sub">' + (st.VMAFCount > 0 ? 'Min ' + st.MinVMAF.toFixed(1) + ' (' + st.VMAFCount + ' ' + (t('runs_files_word')) + ')' : (t('db_no_vmaf'))) + '</div></div>';

  const sizeRow = (label, files, before, after) => {
    const gain = (before || 0) - (after || 0);
    const gainPct = before > 0 ? ((gain / before) * 100).toFixed(1) : '0.0';
    return '<tr><td>' + label + '</td><td>' + (files || 0) + '</td><td>' + fmtBytes(before) + '</td><td>' + fmtBytes(after) + '</td>' +
      '<td style="color:var(--ok)"><span>' + fmtBytes(gain) + '</span> <span>(' + gainPct + '%)</span></td></tr>';
  };
  document.getElementById('dbSizesBody').innerHTML =
    sizeRow('<span class="badge b-hevc">H265 (HEVC)</span>', st.KeptHEVC, st.KeptHEVCOriginal, st.KeptHEVCConverted) +
    sizeRow('<span class="badge b-av1">AV1</span>', st.KeptAV1, st.KeptAV1Original, st.KeptAV1Converted) +
    sizeRow('Total', st.SuccessCount, st.KeptOriginal, st.KeptConverted);

  // Recent table
  const tbody = document.getElementById('dbRecentBody');
  const rec = d.recent || [];
  tbody.innerHTML = rec.slice(0, 40).map(x => {
    const name = (x.SourcePath || '').split(/[\\/]/).pop();
    const isKept = !x.Error && !x.Note && x.ConvertedSize > 0;
    const sv = isKept ? (x.OriginalSize || 0) - (x.ConvertedSize || 0) : 0;
    const sp = isKept && x.OriginalSize > 0 ? ((sv / x.OriginalSize) * 100).toFixed(1) + '%' : '';
    const tBadge = (x.TargetCodec || 'hevc') === 'av1'
      ? '<span class="badge b-av1">AV1</span>' : '<span class="badge b-hevc">HEVC</span>';
    let stBadge = '<span class="badge b-ok">' + esc(t('kept_badge')) + '</span>';
    if (x.Error) stBadge = '<span class="badge b-err" title="' + esc(x.Error) + '">✗ ' + esc(noteLabel(x.Error)) + '</span>';
    else if (x.Note === 'not_beneficial' || x.Note === 'low_quality') stBadge = '<span class="badge b-warn">~ ' + esc(noteLabel(x.Note)) + '</span>';
    else if (x.Note) stBadge = '<span class="badge">= ' + esc(noteLabel(x.Note)) + '</span>';

    return '<tr>' +
      '<td class="muted">' + esc(localTime(x.ConvertedAt)) + '</td>' +
      '<td>' + esc(name) + '</td>' +
      '<td>' + esc(fmtCodec(x.SourceCodec)) + (x.TargetCodec ? ' → ' + tBadge : '') + '</td>' +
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
          { value: st.KeptAV1 || 0, name: t('donut_av1'), itemStyle: { color: '#7c3aed' } },
          { value: st.KeptHEVC || 0, name: t('donut_hevc'), itemStyle: { color: '#38bdf8' } },
          { value: (st.AlreadyHEVC || 0) + (st.AlreadyAV1 || 0), name: t('donut_already'), itemStyle: { color: '#22c55e' } },
          { value: (st.NotBeneficial || 0) + (st.LowQuality || 0), name: t('donut_discarded'), itemStyle: { color: '#f59e0b' } },
          { value: st.SkippedDolbyVision || 0, name: 'Dolby Vision', itemStyle: { color: '#a855f7' } },
          { value: st.ErrorCount || 0, name: t('kpi_errors'), itemStyle: { color: '#ef4444' } }
        ].filter(item => item.value > 0)
      }]
    }, true);

    if (!formatsChart) formatsChart = echarts.init(document.getElementById('chartFormats'));
    const fmts = (d.formats || []).slice().sort((a, b) => (b.Count || 0) - (a.Count || 0)).slice(0, 10);
    formatsChart.setOption({
      tooltip: { trigger: 'axis', backgroundColor: '#131826', borderColor: '#28324e', textStyle: { color: '#e5e7eb' } },
      grid: { left: 110, right: 30, top: 15, bottom: 25 },
      xAxis: { type: 'value', axisLabel: { color: '#8b95b0' }, splitLine: { lineStyle: { color: '#1f293d' } } },
      yAxis: { type: 'category', inverse: true, data: fmts.map(f => fmtCodec(f.SourceCodec) + (f.SourceContainer ? ' (' + f.SourceContainer + ')' : '')), axisLabel: { color: '#e5e7eb', fontSize: 11 } },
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

  document.getElementById('tlPeriodSummary').textContent = dates.length > 0
    ? periodFiles + ' ' + t('tl_converted') + ' · ' + fmtBytes(periodSaved) + ' ' + t('tl_saved_across') + ' ' + dates.length + ' ' + t('tl_active_days')
    : t('tl_none');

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
      name: t('space_saved'),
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
        return '<strong>' + esc(dt) + '</strong> (' + cnt + ' ' + esc(t('runs_files_word')) + ')<br/>' +
          (params.length > 1 ? esc(t('tl_day_total')) + ' <strong style="color:#86efac">' + fmtBytes(totalDay) + '</strong><br/>' : '') +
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
