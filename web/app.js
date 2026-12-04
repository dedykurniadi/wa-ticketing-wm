'use strict';

const $ = (s, r = document) => r.querySelector(s);

// Membuat elemen DOM. Semua teks dari pesan dimasukkan lewat textContent (aman dari XSS).
function el(tag, attrs = {}, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === 'class') e.className = v;
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (v !== false && v != null) e.setAttribute(k, v === true ? '' : v);
  }
  for (const kid of kids.flat()) {
    if (kid == null || kid === false) continue;
    e.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
  }
  return e;
}

// ---------- ikon (SVG statis buatan sendiri; bukan input pengguna) ----------
const ICONS = {
  chat: '<path d="M4 4h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H9l-5 4V6a2 2 0 0 1 2-2z"/>',
  search: '<path d="M10 3a7 7 0 1 0 4.4 12.4l4.6 4.6 1.4-1.4-4.6-4.6A7 7 0 0 0 10 3zm0 2a5 5 0 1 1 0 10 5 5 0 0 1 0-10z"/>',
  refresh: '<path d="M12 4a8 8 0 0 0-7.9 7H1.5l3.4 4 3.4-4H5.7A6.3 6.3 0 1 1 12 18.3a6.2 6.2 0 0 1-4.4-1.8l-1.3 1.4A8 8 0 1 0 12 4z"/>',
  logout: '<path d="M5 3h8v2H5v14h8v2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zm11 4 5 5-5 5-1.4-1.4 2.6-2.6H9v-2h8.2l-2.6-2.6L16 7z"/>',
  back: '<path d="M20 11H7.8l5.6-5.6L12 4l-8 8 8 8 1.4-1.4L7.8 13H20z"/>',
  calendar: '<path d="M7 2v2H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2V2h-2v2H9V2zM5 9h14v11H5zm2 2v2h2v-2zm4 0v2h2v-2zm4 0v2h2v-2z"/>',
  copy: '<path d="M8 2h10a2 2 0 0 1 2 2v12h-2V4H8zM4 6h10a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2zm0 2v12h10V8z"/>',
  info: '<path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm-1 5h2v2h-2zm0 4h2v6h-2z"/>',
  close: '<path d="M6.4 5 5 6.4 10.6 12 5 17.6 6.4 19l5.6-5.6 5.6 5.6 1.4-1.4-5.6-5.6L19 6.4 17.6 5 12 10.6z"/>',
  clip: '<path d="M16.5 6v11.5a4 4 0 0 1-8 0V5a2.5 2.5 0 0 1 5 0v10.5a1 1 0 0 1-2 0V6H10v9.5a2.5 2.5 0 0 0 5 0V5a4 4 0 0 0-8 0v12.5a5.5 5.5 0 0 0 11 0V6z"/>',
  send: '<path d="M3 20.5v-6.8L13 12 3 10.3V3.5L22 12z"/>',
  person: '<path d="M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9zm0 2c-4 0-8 2-8 5v2h16v-2c0-3-4-5-8-5z"/>',
  group: '<path d="M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zm7 0a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM9 13c-3.3 0-7 1.7-7 4v2h14v-2c0-2.3-3.7-4-7-4zm7.3.1c1.800.4 4.700 1.600 4.700 3.900v2h-3v-2c0-1.700-.8-3-1.700-3.900z"/>',
  ticket: '<path d="M4 5h16a1 1 0 0 1 1 1v3a3 3 0 0 0 0 6v3a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-3a3 3 0 0 0 0-6V6a1 1 0 0 1 1-1zm6 3v2h4V8zm0 6v2h4v-2z"/>',
  doc: '<path d="M6 2h8l6 6v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zm7 1.500V9h5.500z"/>',
  theme: '<path d="M12 3a9 9 0 1 0 9 9c0-.46-.04-.92-.1-1.36a5.39 5.39 0 0 1-4.4 2.26 5.4 5.4 0 0 1-3.14-9.8c-.44-.06-.9-.1-1.36-.1z"/>',
  check: '<path d="M9 16.2 4.8 12l-1.4 1.4L9 19 21 7l-1.4-1.4z"/>',
  up: '<path d="M7.4 15.4 12 10.8l4.6 4.6L18 14l-6-6-6 6z"/>',
  down: '<path d="M7.4 8.6 12 13.2l4.6-4.6L18 10l-6 6-6-6z"/>',
  zoom: '<path d="M15.5 14h-.79l-.28-.27A6.5 6.5 0 1 0 14 15.5l.27.28v.79l5 5 1.5-1.5-5-5zm-6 0a4.5 4.5 0 1 1 0-9 4.5 4.5 0 0 1 0 9zm-2-5h4v1h-4zm1.5-1.5h1v4h-1z"/>',
  download: '<path d="M5 20h14v-2H5v2zM19 9h-4V3H9v6H5l7 7 7-7z"/>',
  gear: '<path d="M19.14 12.94c.04-.3.06-.61.06-.94s-.02-.64-.07-.94l2.03-1.58a.49.49 0 0 0 .12-.61l-1.92-3.32a.49.49 0 0 0-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54a.48.48 0 0 0-.48-.41h-3.84a.48.48 0 0 0-.48.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96a.49.49 0 0 0-.59.22L2.74 8.87a.48.48 0 0 0 .12.61l2.03 1.58c-.05.3-.07.62-.07.94s.02.64.07.94l-2.03 1.58a.49.49 0 0 0-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.48-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32c.12-.22.07-.47-.12-.61l-2.01-1.58zM12 15.6A3.6 3.6 0 1 1 12 8.4a3.6 3.6 0 0 1 0 7.2z"/>',
  service: '<path d="M4 5h16a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1zm1 2v2h2V7H5zm-1 6h16a1 1 0 0 1 1 1v4a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-4a1 1 0 0 1 1-1zm1 2v2h2v-2H5z"/>',
  report: '<path d="M4 19h16v2H4v-2zm2-2V9h3v8H6zm5 0V5h3v12h-3zm5 0v-6h3v6h-3z"/>',
  tick1: '<path d="M9 16.2 4.8 12l-1.4 1.4L9 19 21 7l-1.4-1.4z"/>',
  tick2: '<path d="M18 7l-1.41-1.41-6.34 6.34 1.41 1.41L18 7zm4.24-1.41L11.66 16.17 7.48 12l-1.41 1.41L11.66 19l12-12-1.42-1.41zM.41 13.41L6 19l1.41-1.41L1.83 12 .41 13.41z"/>',
  clock: '<path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20zm0 18a8 8 0 1 1 0-16 8 8 0 0 1 0 16zm.5-13H11v6l5.2 3.1.8-1.2-4.5-2.7z"/>',
  pin: '<path d="M16 12V4h1V2H7v2h1v8l-2 2v2h5v6l1 1 1-1v-6h5v-2l-2-2z"/>',
  archive: '<path d="M20.54 5.23 19.15 3.55C18.88 3.21 18.47 3 18 3H6c-.47 0-.88.21-1.16.55L3.46 5.23C3.17 5.57 3 6.02 3 6.5V19c0 1.1.9 2 2 2h14c1.1 0 2-.9 2-2V6.5c0-.48-.17-.93-.46-1.27zM12 17.5 6.5 12H10v-2h4v2h3.5L12 17.5zM5.12 5l.81-1h12l.94 1H5.12z"/>',
  mute: '<path d="M16.5 12c0-1.77-1.02-3.29-2.5-4.03v2.21l2.45 2.45c.03-.2.05-.41.05-.63zm2.5 0c0 .94-.2 1.82-.54 2.64l1.51 1.51A8.796 8.796 0 0 0 21 12c0-4.28-2.99-7.86-7-8.77v2.06c2.89.86 5 3.54 5 6.71zM4.27 3 3 4.27 7.73 9H3v6h4l5 5v-6.73l4.25 4.25c-.67.52-1.42.93-2.25 1.18v2.06a8.99 8.99 0 0 0 3.69-1.81L19.73 21 21 19.73l-9-9L4.27 3zM12 4 9.91 6.09 12 8.18V4z"/>',
  reply: '<path d="M10 9V5l-7 7 7 7v-4.1c5 0 8.5 1.6 11 5.1-1-5-4-10-11-11z"/>',
  forward: '<path d="M14 9V5l7 7-7 7v-4.1c-5 0-8.5 1.6-11 5.1 1-5 4-10 11-11z"/>',
  edit: '<path d="M3 17.25V21h3.75L17.81 9.94l-3.75-3.75L3 17.25zM20.71 7.04a1 1 0 0 0 0-1.41l-2.34-2.34a1 1 0 0 0-1.41 0l-1.83 1.83 3.75 3.75 1.83-1.83z"/>',
  trash: '<path d="M6 19a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z"/>',
  upload: '<path d="M5 20h14v-2H5v2zM5 10h4v6h6v-6h4l-7-7-7 7z"/>',
  key: '<path d="M12.65 10C11.83 7.67 9.61 6 7 6c-3.31 0-6 2.69-6 6s2.69 6 6 6c2.61 0 4.83-1.67 5.65-4H17v4h4v-4h2v-4H12.65zM7 14c-1.1 0-2-.9-2-2s.9-2 2-2 2 .9 2 2-.9 2-2 2z"/>',
  notification: '<path d="M12 22c1.1 0 2-.9 2-2h-4c0 1.1.89 2 2 2zm6-6v-5c0-3.07-1.64-5.64-4.5-6.32V4c0-.83-.67-1.5-1.5-1.5s-1.5.67-1.5 1.5v.68C7.63 5.36 6 7.92 6 11v5l-2 2v1h16v-1l-2-2z"/>',
  camera: '<path d="M9.4 5 8 6.4 5.2 6.4C4 6.4 3 7.4 3 8.6v9.8c0 1.2 1 2.2 2.2 2.2h13.6c1.2 0 2.2-1 2.2-2.2V8.6c0-1.2-1-2.2-2.2-2.2h-2.8L14.6 5H9.4zm2.6 13.5a4.7 4.7 0 1 1 0-9.4 4.7 4.7 0 0 1 0 9.4zm0-1.8a2.9 2.9 0 1 0 0-5.8 2.9 2.9 0 0 0 0 5.8z"/>',
  business: '<path d="M20 4H4c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h16c1.1 0 2-.9 2-2V6c0-1.1-.9-2-2-2zm0 14H4V8l8 5 8-5v10zm-8-7L4 6h16l-8 5z"/>',
};
function icon(name) {
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  s.setAttribute('viewBox', '0 0 24 24');
  s.setAttribute('aria-hidden', 'true');
  s.innerHTML = ICONS[name] || '';
  return s;
}
function injectIcons(root = document) {
  root.querySelectorAll('[data-icon]').forEach((n) => {
    if (!n.firstChild) n.append(icon(n.dataset.icon));
  });
}

const MAX_RENDERED_MSGS = 400;

const state = {
  me: null,
  chats: [],
  cur: null,          // chat yang sedang dibuka
  msgs: [],           // pesan yang tampil (lama -> baru)
  hasMore: false,     // masih ada pesan lebih lama dalam filter
  hasNewer: false,    // masih ada pesan lebih baru (saat lompat ke history / trim jendela)
  ctxMore: true,      // masih ada konteks sebelum filter
  fmt: null,
  ws: null,
  wsTimer: null,
  wsConnectTimer: null,
  wsProbeTimer: null,
  wsDelay: 1000,
  tab: 'all',         // all | group | personal | contacts | tickets | services | reports
  lastChatTab: 'all',
  curWAReadID: 0,     // batas pesan masuk yang sudah ditandai dibaca ke WA (on_reply)
  newMsgs: 0,
  pinBottom: false,
  selectMode: false,
  selectedMsgs: new Map(),
  attach: null,       // { file, url }
  replyTo: null,      // pesan yang sedang dibalas (quote)
  mentions: [],       // [{ jid, tok }] mention terpilih di composer
  groupMembersCache: new Map(),
  categories: [],
  agents: null,       // agen helpdesk (untuk assign); null = belum dimuat
  tk: null,           // tiket yang sedang tampil di panel
  roTicket: null,     // tiket aktif yang sedang dipantau NOC secara read-only di #chat
  tkTab: 'detail',
  ct: null,           // kontak yang sedang dibuka di detail lengkap
  ctTab: 'attr',      // attr | history | notes | media
  threadLast: 0,
  msgHits: [],
  msgHighlight: '',
  msgSearch: { open: false, q: '', hits: [], idx: -1, timer: null },
  cal: { chatId: 0, days: [], map: new Map(), max: 0, month: '', from: '', to: '', pos: null },
};

const TYPE_LABEL = {
  image: 'Foto', video: 'Video', audio: 'Pesan suara', document: 'Dokumen',
  sticker: 'Stiker', location: 'Lokasi', contact: 'Kontak', poll: 'Polling',
  albumMessage: 'Album media', interactive: 'Pesan Interaktif', interactiveMessage: 'Pesan Interaktif',
};
const MAX_UPLOAD = 25 * 1024 * 1024;

// ---------- API ----------
async function api(path, opts = {}) {
  const o = { credentials: 'same-origin', ...opts };
  o.headers = { 'X-Requested-With': 'fetch', ...(opts.headers || {}) };
  if (o.body && typeof o.body !== 'string' && !(o.body instanceof FormData)) {
    o.body = JSON.stringify(o.body);
    o.headers['Content-Type'] = 'application/json';
  } else if (!o.body && o.method && o.method.toUpperCase() === 'POST') {
    o.headers['Content-Type'] = 'application/json';
  }
  const res = await fetch(path, o);
  if (res.status === 401 && path !== '/api/login') {
    showLogin();
    const err = new Error('Sesi berakhir, silakan masuk lagi');
    err.status = 401;
    throw err;
  }
  const isJSON = (res.headers.get('content-type') || '').includes('json');
  const data = isJSON ? await res.json() : await res.text();
  if (!res.ok) {
    const err = new Error((data && data.error) || res.statusText);
    err.status = res.status;
    throw err;
  }
  return data;
}

function toast(msg) {
  const t = $('#toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(toast.t);
  toast.t = setTimeout(() => t.classList.remove('show'), 3200);
}

// ---------- waktu (zona waktu server) ----------
function initFmt() {
  const timeZone = state.me.timezone || 'Asia/Jakarta';
  state.fmt = {
    day: new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }),
    year: new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric' }),
    time: new Intl.DateTimeFormat('id-ID', { timeZone, hour: '2-digit', minute: '2-digit', hour12: false }),
    timeSec: new Intl.DateTimeFormat('id-ID', { timeZone, hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }),
    dayMon: new Intl.DateTimeFormat('id-ID', { timeZone, day: 'numeric', month: 'short' }),
    dayMonYear: new Intl.DateTimeFormat('id-ID', { timeZone, day: 'numeric', month: 'short', year: 'numeric' }),
    utcDate: new Intl.DateTimeFormat('id-ID', { timeZone: 'UTC', day: 'numeric', month: 'short', year: 'numeric' }),
    utcMonth: new Intl.DateTimeFormat('id-ID', { timeZone: 'UTC', month: 'long', year: 'numeric' }),
    short: new Intl.DateTimeFormat('id-ID', { timeZone, day: '2-digit', month: '2-digit', year: '2-digit' }),
    long: new Intl.DateTimeFormat('id-ID', { timeZone, weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }),
  };
}
const dayKey = (iso) => state.fmt.day.format(new Date(iso));       // YYYY-MM-DD
const todayStr = () => state.fmt.day.format(new Date());
const clock = (iso) => state.fmt.time.format(new Date(iso)).replace(/\./g, ':');
function msgTime(iso) {
  const d = new Date(iso);
  const sameYear = state.fmt.year.format(d) === state.fmt.year.format(new Date());
  const datePart = (sameYear ? state.fmt.dayMon : state.fmt.dayMonYear).format(d);
  const timePart = state.fmt.timeSec.format(d).replace(/\./g, ':');
  return `${datePart}, ${timePart}`;
}
function addDays(s, n) {
  const d = new Date(s + 'T00:00:00Z');
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}
function humanSize(n) {
  if (!n) return '';
  if (n < 1024) return n + ' B';
  if (n < 1048576) return (n / 1024).toFixed(0) + ' KB';
  return (n / 1048576).toFixed(1) + ' MB';
}

// ---------- avatar ----------
const AV_COLORS = ['#6b7c85', '#00a884', '#8e44ad', '#d35400', '#2980b9', '#c0392b', '#16a085', '#7f8c8d', '#b7791f'];
const NAME_COLORS = ['#1f7aec', '#06a05a', '#d4531b', '#9b4dca', '#c2185b', '#00897b', '#b58900', '#e91e63'];
function hashStr(s) { let h = 0; for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0; return Math.abs(h); }
const avatarColor = (k) => AV_COLORS[hashStr(k) % AV_COLORS.length];
const nameColor = (k) => NAME_COLORS[hashStr(k) % NAME_COLORS.length];

function initials(name) {
  const m = (name || '').trim().match(/[\p{L}\p{N}]+/gu);
  if (!m) return '';
  const a = m[0][0], b = m.length > 1 ? m[1][0] : '';
  return (a + b).toUpperCase();
}

const picStatus = new Map(); // jid -> 'ok' | 'none' (hindari kedip & request berulang)
function avatarPlaceholder(a, name, type) {
  const ini = type === 'group' ? '' : initials(name);
  if (ini) a.textContent = ini; else a.append(icon(type === 'group' ? 'group' : 'person'));
}
function avatar(jid, name, type, cls = '') {
  const a = el('div', { class: 'avatar ' + cls });
  a.style.background = avatarColor(jid || name || '?');
  const st = jid ? picStatus.get(jid) : 'none';
  if (st !== 'ok') avatarPlaceholder(a, name, type);
  if (jid && st !== 'none') {
    const img = el('img', {
      alt: '',
      class: st === 'ok' ? 'loaded' : '',
      decoding: st === 'ok' ? 'sync' : 'async',
      loading: st === 'ok' ? null : 'lazy',
    });
    img.addEventListener('load', () => {
      picStatus.set(jid, 'ok');
      if (!img.classList.contains('loaded')) img.classList.add('reveal');
    });
    img.addEventListener('error', () => {
      picStatus.set(jid, 'none');
      img.remove();
      if (!a.firstChild) avatarPlaceholder(a, name, type);
    });
    img.src = '/api/pictures/' + encodeURIComponent(jid) + (cls && cls.includes('xl') ? '?hd=1' : '');
    if (img.complete && img.naturalWidth > 0) {
      picStatus.set(jid, 'ok');
      img.classList.add('loaded');
    }
    a.append(img);
  }
  return a;
}

// ---------- tema & tampilan login ----------
function initTheme() {
  const saved = localStorage.getItem('wa_theme');
  if (saved === 'light' || saved === 'dark') {
    document.documentElement.dataset.theme = saved;
  }
}
initTheme();
$('#theme-btn').addEventListener('click', () => {
  const cur = document.documentElement.dataset.theme ||
    (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  const next = cur === 'dark' ? 'light' : 'dark';
  document.documentElement.dataset.theme = next;
  localStorage.setItem('wa_theme', next);
  toast('Tema ' + (next === 'dark' ? 'gelap' : 'terang'));
});

let isUnloading = false;
window.addEventListener('beforeunload', () => { isUnloading = true; });
window.addEventListener('pagehide', () => { isUnloading = true; });

function hideWSStatus() {
  clearTimeout(state.wsBannerTimer);
  state.wsBannerTimer = null;
  const el = $('#ws-status');
  if (el) el.hidden = true;
}

function showWSStatusSoon(delay = 2000) {
  if (isUnloading || !state.me) return;
  if (state.ws && state.ws.readyState === WebSocket.OPEN) return;
  if (state.wsBannerTimer) return;
  state.wsBannerTimer = setTimeout(() => {
    state.wsBannerTimer = null;
    if (isUnloading || !state.me) return;
    if (state.ws && state.ws.readyState === WebSocket.OPEN) return;
    const el = $('#ws-status');
    if (el) el.hidden = false;
  }, delay);
}

function clearWSTimers() {
  clearTimeout(state.wsTimer);
  clearTimeout(state.wsConnectTimer);
  clearTimeout(state.wsProbeTimer);
  clearTimeout(state.wsBannerTimer);
  state.wsTimer = null;
  state.wsConnectTimer = null;
  state.wsProbeTimer = null;
  state.wsBannerTimer = null;
}

function showLogin() {
  notifySnap = null; // keluar/ganti akun: baseline notifikasi diulang
  if (BASE_TITLE) document.title = BASE_TITLE;
  clearWSTimers();
  hideWSStatus();
  document.querySelectorAll('dialog[open]').forEach((d) => {
    try { d.close(); } catch {}
  });
  if (state.ws) { const ws = state.ws; state.ws = null; try { ws.close(); } catch {} }
  state.me = null;
  state.roTicket = null;
  state.cur = null;
  $('#ro-banner').hidden = true;
  $('#ws-status').hidden = true;
  $('#analyze').hidden = true;
  $('#app').hidden = true;
  $('#login-view').hidden = false;
  $('#login-form').password.value = '';
}

$('#login-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const f = e.target;
  $('#login-error').textContent = '';
  try {
    await api('/api/login', { method: 'POST', body: { username: f.username.value, password: f.password.value } });
    await boot();
  } catch (err) {
    $('#login-error').textContent = err.message;
  }
});

$('#logout').addEventListener('click', async () => {
  document.querySelectorAll('dialog[open]').forEach((d) => {
    try { d.close(); } catch {}
  });
  try { await api('/api/logout', { method: 'POST', body: {} }); } catch { /* abaikan */ }
  state.cur = null;
  showLogin();
});

// ---------- daftar chat ----------
const jidNumber = (jid) => jid.split('@')[0];

function chatTitle(c) {
  if (c.name) return c.name;
  return c.type === 'group' ? 'Grup ' + jidNumber(c.jid) : '+' + jidNumber(c.jid);
}

function previewText(c) {
  if (c.last_type === 'system') return (c.last_body || '').replace(/\s+/g, ' ');
  const label = TYPE_LABEL[c.last_type];
  let t = c.last_body ? c.last_body : (label || (c.last_type && c.last_type !== 'text' ? c.last_type : ''));
  if (label && c.last_body) t = label + ': ' + c.last_body;
  return (c.last_from_me ? 'Anda: ' : '') + t.replace(/\s+/g, ' ');
}

function chatTime(iso) {
  if (!iso) return '';
  return dayKey(iso) === todayStr() ? clock(iso) : state.fmt.short.format(new Date(iso));
}

function highlightText(text, q) {
  const s = String(text || '');
  if (!q) return s;
  const low = s.toLowerCase(), ql = q.toLowerCase();
  if (!ql || !low.includes(ql)) return s;
  const frag = document.createDocumentFragment();
  let pos = 0, idx;
  while ((idx = low.indexOf(ql, pos)) !== -1) {
    if (idx > pos) frag.append(document.createTextNode(s.slice(pos, idx)));
    frag.append(el('mark', { class: 'hl' }, s.slice(idx, idx + ql.length)));
    pos = idx + ql.length;
  }
  if (pos < s.length) frag.append(document.createTextNode(s.slice(pos)));
  return frag;
}

function msgSnippet(m, q) {
  const s = msgSummary(m) || (m.media && m.media.file_name) || '(tanpa teks)';
  if (!q || s.length <= 120) return s;
  const i = s.toLowerCase().indexOf(q.toLowerCase());
  if (i <= 50) return s.slice(0, 120) + '…';
  return '…' + s.slice(i - 35, i + 85) + (i + 85 < s.length ? '…' : '');
}

function chatSubtitle(c) {
  const parts = [c.type === 'group' ? 'Grup · ' + jidNumber(c.jid) : '+' + jidNumber(c.jid)];
  if (c.type === 'group' && c.is_left) parts.push('Sudah keluar');
  if (c.is_muted) parts.push('Dibisukan');
  if (c.is_archived) parts.push('Diarsipkan');
  return parts.join(' · ');
}

function renderChats() {
  const ul = $('#chat-list');
  const q = $('#search').value.trim();
  const list = state.chats
    .filter((c) => {
      if (state.tab === 'archived') return !!c.is_archived;
      if (c.is_archived) return false;
      if (state.tab === 'unread') return (c.wa_unread || 0) > 0 || !!c.marked_unread;
      return state.tab === 'all' || c.type === state.tab;
    })
    .sort((a, b) => {
      const pa = a.pinned_at ? Date.parse(a.pinned_at) : 0;
      const pb = b.pinned_at ? Date.parse(b.pinned_at) : 0;
      if (pa !== pb) return pb - pa;
      const ta = a.last_message_at ? Date.parse(a.last_message_at) : 0;
      const tb = b.last_message_at ? Date.parse(b.last_message_at) : 0;
      return tb - ta || (b.id - a.id);
    });
  const hits = q.length >= 2 && state.tab !== 'archived' && state.tab !== 'unread'
    ? state.msgHits.filter((h) => state.tab === 'all' || h.chat_type === state.tab)
    : [];
  const nodes = list.map((c) => {
    const unread = c.wa_unread || 0;
    const unreadDot = unread > 0
      ? el('span', { class: 'dot ci-unread' + (c.is_muted ? ' muted' : ''), title: unread + ' pesan belum dibaca' }, unread)
      : (c.marked_unread ? el('span', { class: 'dot ci-unread dot-only' + (c.is_muted ? ' muted' : ''), title: 'Ditandai belum dibaca' }) : null);
    return el('li', {
      'data-id': c.id,
      class: state.cur && state.cur.id === c.id ? 'active' : '',
      onclick: () => openChat(c),
      oncontextmenu: (e) => {
        if (isNOC()) return;
        e.preventDefault();
        openChatContextMenu(e.clientX, e.clientY, c);
      },
    },
      avatar(c.jid, c.name, c.type),
      el('div', { class: 'row-body' },
        el('div', { class: 'row-top' },
          el('div', { class: 'ci-name' }, chatTitle(c)),
          c.type === 'group' && c.is_left ? el('span', { class: 'badge-left', title: 'Anda sudah keluar dari grup ini' }, 'Keluar') : null,
          c.is_muted ? el('span', { class: 'ci-flag', title: 'Notifikasi dibisukan' }, icon('mute')) : null,
          c.pinned_at ? el('span', { class: 'ci-flag', title: 'Chat disematkan' }, icon('pin')) : null,
          unreadDot,
          el('div', { class: 'ci-time' }, chatTime(c.last_message_at))),
        !isPersonal() && (c.services || []).length ? el('div', { class: 'ci-svc' }, svcSummary(c.services)) : null,
        el('div', { class: 'ci-prev' }, previewText(c))),
    );
  });
  if (hits.length) {
    if (nodes.length) nodes.unshift(el('li', { class: 'list-sec' }, 'Chat'));
    nodes.push(el('li', { class: 'list-sec' }, `Pesan (${hits.length})`));
    hits.forEach((h) => {
      const cName = h.chat_name || (h.chat_type === 'group' ? 'Grup ' + jidNumber(h.chat_jid) : '+' + jidNumber(h.chat_jid));
      const sender = h.from_me ? 'Anda: ' : (h.chat_type === 'group' && h.sender_name ? h.sender_name + ': ' : '');
      nodes.push(el('li', { onclick: () => openMessageHit(h, q) },
        avatar(h.chat_jid, h.chat_name, h.chat_type),
        el('div', { class: 'row-body' },
          el('div', { class: 'row-top' },
            el('div', { class: 'ci-name' }, cName),
            el('div', { class: 'ci-time' }, chatTime(h.sent_at))),
          el('div', { class: 'ci-prev' }, sender, highlightText(msgSnippet(h, q), q)))));
    });
  }
  ul.replaceChildren(...nodes);
  if (!nodes.length) {
    const emptyMsg = q ? 'Tidak ada chat atau pesan cocok'
      : (state.tab === 'archived' ? 'Belum ada chat diarsipkan'
        : (state.tab === 'unread' ? 'Semua chat sudah dibaca' : 'Belum ada chat'));
    ul.append(el('li', { class: 'empty-row' }, emptyMsg));
  }
}

let chatsTimer = null;
function refreshChatsSoon() {
  clearTimeout(chatsTimer);
  chatsTimer = setTimeout(() => loadChats().catch(() => {}), 250);
}

async function loadChats() {
  const q = $('#search').value.trim();
  if (isNOC()) return;
  const tabType = state.tab === 'personal' || state.tab === 'group' ? state.tab : '';
  const isArchivedTab = state.tab === 'archived';
  const isUnreadTab = state.tab === 'unread';
  const cp = new URLSearchParams({ q });
  if (tabType) cp.set('type', tabType);
  if (isArchivedTab) cp.set('archived', '1');
  if (isUnreadTab) cp.set('unread', '1');
  const sp = new URLSearchParams({ limit: '30', q });
  if (tabType) sp.set('type', tabType);
  const [data, msgData] = await Promise.all([
    api('/api/chats?' + cp),
    q.length >= 2 && !isArchivedTab && !isUnreadTab
      ? api('/api/messages/search?' + sp).catch(() => ({ messages: [] }))
      : Promise.resolve({ messages: [] }),
  ]);
  if ($('#search').value.trim() !== q) return;
  state.chats = data.chats;
  state.msgHits = msgData.messages || [];
  if (state.cur) {
    const fresh = state.chats.find((c) => c.id === state.cur.id);
    if (fresh) {
      state.cur = fresh;
      $('#chat-title').textContent = chatTitle(fresh);
      $('#chat-sub').textContent = chatSubtitle(fresh);
      renderSvcBar();
    }
  }
  renderChats();
}

$('#search').addEventListener('input', () => {
  const val = $('#search').value;
  const clearBtn = $('#search-clear');
  if (clearBtn) clearBtn.hidden = !val;
  if (state.tab === 'contacts') loadContactsSoon();
  else if (state.tab === 'tickets') loadTicketsSoon();
  else if (state.tab === 'services') loadServicesSoon();
  else refreshChatsSoon();
});
// tombol clear search
const _searchClear = $('#search-clear');
if (_searchClear) {
  _searchClear.addEventListener('click', () => {
    $('#search').value = '';
    _searchClear.hidden = true;
    $('#search').dispatchEvent(new Event('input'));
    $('#search').focus();
  });
}

// ---------- chip & tab kontak ----------
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const contactName = (c) => c.name || (c.phone ? '+' + c.phone : '+' + jidNumber(c.jid));

// Mode personal (APP_MODE=personal): tanpa tiket, layanan, dan laporan.
function isPersonal() { return !!(state.features && state.features.tickets === false); }

function setTab(tab, svcOpts) {
  if (isPersonal() && (tab === 'tickets' || tab === 'services' || tab === 'reports')) tab = state.lastChatTab || 'all';
  state.tab = tab;
  const isChatTab = tab === 'all' || tab === 'unread' || tab === 'group' || tab === 'personal' || tab === 'archived';
  const isRp = tab === 'reports';
  const isSvc = tab === 'services';
  const isSet = tab === 'settings';

  if (isChatTab) state.lastChatTab = tab;
  document.querySelectorAll('.chips button').forEach((b) => b.classList.toggle('on', b.dataset.tab === tab));
  document.querySelectorAll('#nav-rail .nav-btn').forEach((b) => {
    let on = false;
    if (b.dataset.rail === 'chats') on = isChatTab;
    else if (b.dataset.rail === 'settings' || b.id === 'nav-profile-btn') on = isSet;
    else on = b.dataset.tab === tab;
    b.classList.toggle('on', on);
  });
  $('.chips').hidden = !isChatTab;

  const searchRow = $('#search').closest('.search-row');
  if (searchRow) searchRow.hidden = isRp || isSet;
  $('#search').placeholder = tab === 'tickets' ? 'Cari tiket…'
    : isSvc ? 'Cari layanan atau pelanggan…'
    : tab === 'contacts' ? 'Cari kontak…'
    : 'Cari chat atau pesan';

  $('#chat-list').hidden = tab === 'contacts' || tab === 'tickets' || isSvc || isRp || isSet;
  $('#service-list').hidden = !isSvc;
  $('#service-actions').hidden = !isSvc;
  $('#contact-list').hidden = tab !== 'contacts';
  $('#ticket-list').hidden = tab !== 'tickets';
  $('#ticket-filter').hidden = tab !== 'tickets';
  $('#settings-sidebar').hidden = !isSet;

  $('#report').hidden = !isRp;
  $('#services-page').hidden = !isSvc;
  $('#settings-view').hidden = !isSet;

  if (!isSvc) {
    sf.returnChat = null;
    sf.returnTab = '';
    $('#svc-return-chat').hidden = true;
  }

  if (!isSet) stopSystemStatusTimer();
  if (isRp || isSvc || isSet) {
    $('#empty').hidden = true;
    $('#chat').hidden = true;
    $('#info').hidden = true;
    state.cur = null;
    state.roTicket = null;
    setSelectMode(false);
    if (isRp) {
      $('#app').classList.add('show-chat');
      loadReport();
    } else if (isSvc) {
      sf.returnChat = (svcOpts && svcOpts.returnChat) || null;
      sf.returnTab = (svcOpts && svcOpts.returnTab) || state.lastChatTab || 'all';
      const retBtn = $('#svc-return-chat');
      retBtn.hidden = !sf.returnChat;
      retBtn.title = sf.returnChat ? 'Kembali ke ' + chatTitle(sf.returnChat) : '';
      if (svcOpts && svcOpts.service) openServiceForm(svcOpts.service);
      else setServicePageMode('list');
    } else if (isSet) {
      const stage = (svcOpts && svcOpts.settingsStage !== undefined) ? svcOpts.settingsStage : (state.currentSettingsStage || null);
      openSettingsSubStage(stage);
    }
  } else if (!state.cur) {
    $('#chat').hidden = true;
    $('#empty').hidden = false;
  } else {
    $('#empty').hidden = true;
    $('#chat').hidden = false;
  }

  if (tab === 'contacts') loadContacts();
  else if (tab === 'tickets') loadTickets();
  else if (isSvc) loadServices();
  else if (!isRp && !isSet) {
    renderChats();
    loadChats().catch(() => {});
  }
}
document.querySelectorAll('.chips button').forEach((b) =>
  b.addEventListener('click', () => setTab(b.dataset.tab)));
document.querySelectorAll('#nav-rail .nav-btn').forEach((b) =>
  b.addEventListener('click', () => {
    if (b.id === 'nav-profile-btn') {
      setTab('settings', { settingsStage: 'profile' });
    } else if (b.dataset.rail === 'settings') {
      setTab('settings', { settingsStage: null });
    } else {
      setTab(b.dataset.tab || state.lastChatTab || 'all');
    }
  }));

let contactsTimer = null;
function loadContactsSoon() {
  clearTimeout(contactsTimer);
  contactsTimer = setTimeout(loadContacts, 250);
}

async function loadContacts() {
  const q = $('#search').value.trim();
  const ul = $('#contact-list');
  if (!ul.children.length) ul.replaceChildren(el('li', { class: 'empty-row' }, 'Memuat…'));
  try {
    const data = await api('/api/contacts?limit=300&q=' + encodeURIComponent(q));
    ul.replaceChildren(...data.contacts.map((c) =>
      el('li', { onclick: () => openContact(c) },
        avatar(c.jid, c.name || c.push_name, 'personal'),
        el('div', { class: 'row-body' },
          el('div', { class: 'ci-name' }, contactName(c)),
          el('div', { class: 'ci-prev' }, c.phone ? '+' + c.phone : c.jid)))));
    if (!data.contacts.length) {
      ul.append(el('li', { class: 'empty-row' }, 'Belum ada kontak. Coba tombol sinkron.'));
    }
  } catch (err) { toast(err.message); }
}

async function openContact(c) {
  await openContactDetail(c.jid);
}

async function openContactChat(jid) {
  try {
    const chat = await api('/api/contacts/' + encodeURIComponent(jid) + '/chat', { method: 'POST', body: {} });
    $('#search').value = '';
    setTab('all');
    await loadChats();
    openChat(chat);
  } catch (err) { toast(err.message); }
}

function fmtRelTime(iso) {
  if (!iso) return '–';
  const d = new Date(iso);
  return state.fmt.dayMonYear.format(d) + ' ' + clock(iso);
}

async function openContactDetail(jid, opts = {}) {
  if (!jid) return;
  state.tk = null;
  if (opts.tab) state.ctTab = opts.tab;
  else if (!state.ct || state.ct.jid !== jid) state.ctTab = 'attr';
  const panel = $('#info'), body = $('#info-body');
  panel.classList.add('full');
  panel.hidden = false;
  $('#app').classList.add('show-chat');
  $('#info-title').textContent = 'Detail kontak';
  body.replaceChildren(el('p', { class: 'hint', style: 'padding:16px' }, 'Memuat…'));
  try {
    const [d, custRes] = await Promise.all([
      api('/api/contacts/' + encodeURIComponent(jid)),
      isAdmin() && !isPersonal() ? api('/api/customers').catch(() => ({ customers: [] })) : Promise.resolve({ customers: [] }),
    ]);
    state.ct = d;
    renderContactDetailPanel(d, custRes.customers || []);
  } catch (err) {
    body.replaceChildren(el('p', { class: 'error', style: 'padding:16px' }, err.message));
  }
}

function renderContactDetailPanel(d, customers = []) {
  const body = $('#info-body');
  $('#info-title').textContent = 'Kontak · ' + d.display_name;
  const admin = isAdmin();
  let tags = [...(d.tags || [])];

  const topbar = el('div', { class: 'ct-topbar' },
    el('div', { class: 'ct-crumb' },
      el('span', { class: 'muted' }, 'Kontak'),
      el('span', { class: 'muted' }, '›'),
      el('strong', {}, d.display_name)),
    el('div', { class: 'ct-top-act' },
      el('button', { class: 'primary', type: 'button', onclick: () => openContactChat(d.jid) }, 'Kirim pesan')));

  const tagsBox = el('div', { class: 'ct-tags' });
  const renderTags = () => {
    const nodes = tags.map((t, idx) => el('span', { class: 'ct-tag' },
      t,
      admin ? el('button', {
        type: 'button', title: 'Hapus tag',
        onclick: () => { tags.splice(idx, 1); renderTags(); },
      }, '×') : null));
    if (admin) {
      nodes.push(el('button', {
        class: 'ct-tag-add', type: 'button',
        onclick: () => {
          const val = (prompt('Tambah tag kontak:') || '').trim();
          if (!val) return;
          if (!tags.some((x) => x.toLowerCase() === val.toLowerCase())) {
            tags.push(val.slice(0, 40));
            renderTags();
          }
        },
      }, '+ tag'));
    } else if (!nodes.length) {
      nodes.push(el('span', { class: 'hint' }, 'Tanpa tag'));
    }
    tagsBox.replaceChildren(...nodes);
  };
  renderTags();

  const hero = el('div', { class: 'ct-hero' },
    avatar(d.jid, d.display_name, 'personal', 'xl'),
    el('div', { class: 'ct-hero-main' },
      el('h3', {}, d.display_name),
      el('div', { class: 'ct-jid' },
        d.jid,
        d.lid ? el('span', { class: 'badge', title: 'Alias WhatsApp LID' }, d.lid) : null),
      el('div', { class: 'ct-act' },
        `Terdaftar ${fmtRelTime(d.created_at)} · Aktif terakhir ${d.last_active_at ? fmtRelTime(d.last_active_at) : 'belum ada aktivitas'}`),
      tagsBox));

  const nameIn = el('input', { type: 'text', value: d.name || '', placeholder: 'Nama tersimpan', disabled: !admin });
  const pushIn = el('input', { type: 'text', value: d.push_name || '–', disabled: true, title: 'Nama profil dari WhatsApp (otomatis)' });
  const emailIn = el('input', { type: 'email', value: d.email || '', placeholder: 'Email kontak', disabled: !admin });
  const phoneIn = el('input', { type: 'text', value: d.phone ? '+' + d.phone : '', placeholder: '+628...', disabled: !admin });
  const cityIn = el('input', { type: 'text', value: d.city || '', placeholder: 'Nama kota', disabled: !admin });
  const custOpts = [el('option', { value: '' }, 'Pilih pelanggan / perusahaan…')];
  const seenCust = new Set();
  customers.forEach((c) => {
    seenCust.add(c.id);
    custOpts.push(el('option', { value: String(c.id), selected: d.customer_id === c.id }, c.name));
  });
  if (d.customer_id && !seenCust.has(d.customer_id)) {
    custOpts.push(el('option', { value: String(d.customer_id), selected: true }, d.customer_name || ('#' + d.customer_id)));
  }
  const custSel = el('select', { disabled: !admin }, ...custOpts);
  const bioIn = el('textarea', { rows: 2, placeholder: 'Catatan bio / keterangan kontak', disabled: !admin }, d.bio || '');

  const form = el('form', {
    class: 'ct-form',
    onsubmit: async (e) => {
      e.preventDefault();
      if (!admin) return;
      const btn = form.querySelector('button[type=submit]');
      btn.disabled = true;
      try {
        const updated = await api('/api/contacts/' + encodeURIComponent(d.jid), {
          method: 'PUT',
          body: {
            name: nameIn.value.trim(),
            phone: phoneIn.value.trim(),
            email: emailIn.value.trim(),
            city: cityIn.value.trim(),
            bio: bioIn.value.trim(),
            customer_id: custSel.value ? Number(custSel.value) : null,
            tags,
          },
        });
        state.ct = updated;
        renderContactDetailPanel(updated, customers);
        loadChats().catch(() => {});
        if (state.tab === 'contacts') loadContacts();
        if (state.cur && state.cur.id === updated.chat_id) {
          $('#chat-title').textContent = updated.display_name;
          loadMessages();
        }
        toast('Detail kontak diperbarui');
      } catch (err) { toast(err.message); }
      finally { btn.disabled = false; }
    },
  },
    el('h4', {}, 'Detail kontak'),
    el('div', { class: 'ct-grid2' },
      el('label', {}, 'Nama kontak', nameIn),
      el('label', {}, 'Push name (WA)', pushIn),
      el('label', {}, 'Email', emailIn),
      el('label', {}, 'Nomor telepon', phoneIn),
      el('label', {}, 'Kota', cityIn),
      isPersonal() ? null : el('label', {}, 'Pelanggan / Perusahaan', custSel)),
    el('label', {}, 'Bio / Keterangan', bioIn),
    admin
      ? el('div', { class: 'ct-form-act' }, el('button', { class: 'primary', type: 'submit' }, 'Simpan kontak'))
      : el('p', { class: 'hint' }, 'Hanya admin yang dapat mengubah atau menghapus kontak.'));

  const leftChildren = [topbar, hero, form];
  if (admin) {
    leftChildren.push(el('div', { class: 'ct-danger' },
      el('h4', {}, 'Hapus kontak'),
      el('p', { class: 'hint' }, 'Menghapus entri dari daftar kontak. Riwayat chat dan tiket tetap aman.'),
      el('button', {
        class: 'danger', type: 'button',
        onclick: async () => {
          if (!confirm(`Hapus kontak "${d.display_name}" (${d.jid})?`)) return;
          try {
            await api('/api/contacts/' + encodeURIComponent(d.jid), { method: 'DELETE' });
            state.ct = null;
            $('#info').hidden = true;
            $('#info').classList.remove('full');
            if (!state.cur) $('#app').classList.remove('show-chat');
            if (state.tab === 'contacts') loadContacts();
            loadChats().catch(() => {});
            toast('Kontak dihapus');
          } catch (err) { toast(err.message); }
        },
      }, 'Hapus kontak')));
  }

  const rightBody = el('div', { class: 'ct-tab-body' });
  const tabBtn = (key, label, count = 0) => el('button', {
    type: 'button',
    class: state.ctTab === key ? 'on' : '',
    onclick: () => { state.ctTab = key; renderContactRight(); },
  }, label, count > 0 ? el('span', { class: 'dot' }, count) : null);
  const tabsBar = el('div', { class: 'tabs' });

  const renderContactRight = () => {
    tabsBar.replaceChildren(...[
      tabBtn('attr', 'Atribut'),
      isPersonal() ? null : tabBtn('history', 'Riwayat', (d.tickets || []).length),
      tabBtn('notes', 'Catatan', (d.notes || []).length),
      tabBtn('media', 'Media', (d.media || []).length)].filter(Boolean));

    if (state.ctTab === 'history') {
      const tks = d.tickets || [];
      if (!tks.length) {
        rightBody.replaceChildren(el('p', { class: 'hint ct-empty' }, 'Belum ada tiket terkait kontak ini.'));
        return;
      }
      rightBody.replaceChildren(el('ul', { class: 'members clickable ct-list' }, ...tks.map((t) =>
        el('li', { onclick: () => openTicket(t.id) },
          el('div', { class: 'm-main' },
            el('div', { class: 'm-name' }, el('span', { class: 'tk-num' }, t.number), ' ', t.title),
            el('div', { class: 'm-sub' }, `${STATUS_LABEL[t.status] || t.status} · ${PRIORITY_LABEL[t.priority] || t.priority} · ${chatTime(t.updated_at)}`)),
          statusBadge(t.status)))));
      return;
    }

    if (state.ctTab === 'notes') {
      const noteIn = el('textarea', { rows: 2, placeholder: 'Tulis catatan internal untuk kontak ini…' });
      const noteForm = !isNOC() ? el('form', {
        class: 'ct-note-form',
        onsubmit: async (e) => {
          e.preventDefault();
          const txt = noteIn.value.trim();
          if (!txt) return;
          const btn = noteForm.querySelector('button[type=submit]');
          btn.disabled = true;
          try {
            const added = await api('/api/contacts/' + encodeURIComponent(d.jid) + '/notes', {
              method: 'POST', body: { body: txt },
            });
            d.notes = [added, ...(d.notes || [])];
            noteIn.value = '';
            renderContactRight();
          } catch (err) { toast(err.message); }
          finally { btn.disabled = false; }
        },
      }, noteIn, el('button', { class: 'primary', type: 'submit' }, 'Tambah')) : null;
      const notes = d.notes || [];
      const listEl = notes.length
        ? el('div', { class: 'ct-notes' }, ...notes.map((n) =>
            el('div', { class: 'ct-note' },
              el('div', { class: 'ct-note-head' },
                el('strong', {}, n.agent_name),
                el('span', { class: 'muted' }, fmtRelTime(n.created_at)),
                (admin || (state.me && state.me.id === n.agent_id))
                  ? el('button', {
                      class: 'link', type: 'button', style: 'margin-left:auto;padding:0;font-size:12px',
                      onclick: async () => {
                        try {
                          await api(`/api/contacts/${encodeURIComponent(d.jid)}/notes/${n.id}`, { method: 'DELETE' });
                          d.notes = d.notes.filter((x) => x.id !== n.id);
                          renderContactRight();
                        } catch (err) { toast(err.message); }
                      },
                    }, 'Hapus')
                  : null),
              el('div', { class: 'ct-note-body' }, n.body))))
        : el('p', { class: 'hint ct-empty' }, 'Belum ada catatan kontak.');
      rightBody.replaceChildren(noteForm, listEl);
      return;
    }

    if (state.ctTab === 'media') {
      const items = d.media || [];
      if (!items.length) {
        rightBody.replaceChildren(el('p', { class: 'hint ct-empty' }, 'Belum ada media yang dikirim kontak ini.'));
        return;
      }
      // sub-tab: semua, gambar, video, dokumen
      const mediaSubTabs = ['all', 'image', 'video', 'doc'];
      const mediaSubLabels = { all: 'Semua', image: 'Gambar', video: 'Video', doc: 'Dokumen' };
      if (!state.mediaSubTab) state.mediaSubTab = 'all';
      const subTabBar = el('div', { class: 'ct-media-subtabs' });
      const renderSubTabs = () => {
        subTabBar.replaceChildren(...mediaSubTabs.map((k) => el('button', {
          type: 'button', class: 'ct-media-stab' + (state.mediaSubTab === k ? ' on' : ''),
          onclick: () => { state.mediaSubTab = k; renderMediaContent(); },
        }, mediaSubLabels[k])));
      };

      const renderMediaContent = () => {
        renderSubTabs();
        const filter = state.mediaSubTab;
        const nonStickers = items.filter((m) => m.kind !== 'sticker');
        let filtered = nonStickers;
        if (filter === 'image') filtered = nonStickers.filter((m) => m.kind === 'image');
        else if (filter === 'video') filtered = nonStickers.filter((m) => m.kind === 'video');
        else if (filter === 'doc') filtered = nonStickers.filter((m) => m.kind !== 'image' && m.kind !== 'video');

        if (!filtered.length) {
          rightBody.querySelector('.ct-media-timeline')?.replaceWith(el('div', { class: 'ct-media-timeline' }, el('p', { class: 'hint ct-empty' }, 'Tidak ada item di kategori ini.')));
          return;
        }

        // Grouping berdasarkan tanggal
        const fmtGroup = (iso) => {
          if (!iso) return 'Tanggal tidak diketahui';
          const d = new Date(iso);
          const now = new Date();
          const isThisYear = d.getFullYear() === now.getFullYear();
          return isThisYear
            ? d.toLocaleDateString('id-ID', { month: 'long', day: 'numeric' })
            : d.toLocaleDateString('id-ID', { year: 'numeric', month: 'long', day: 'numeric' });
        };
        const groups = new Map();
        for (const m of filtered) {
          const key = fmtGroup(m.sent_at);
          if (!groups.has(key)) groups.set(key, []);
          groups.get(key).push(m);
        }

        const timeline = el('div', { class: 'ct-media-timeline' });
        for (const [dateLabel, groupItems] of groups) {
          const isGrid = groupItems.some((m) => m.kind === 'image' || m.kind === 'sticker' || m.kind === 'video');
          const grid = el('div', { class: isGrid ? 'ct-media-grid' : 'ct-media-docs' },
            ...groupItems.map((m) => {
              const src = `/api/media/${m.id}`;
              if (m.kind === 'image' || m.kind === 'sticker') {
                return el('button', {
                  type: 'button', class: 'ct-media-tile', title: m.file_name || fmtRelTime(m.sent_at),
                  onclick: () => openLightbox(src, m.file_name || ''),
                }, el('img', { src: `/api/media/${m.id}?thumb=1`, loading: 'lazy', alt: m.file_name || 'gambar' }));
              }
              if (m.kind === 'video') {
                return el('button', {
                  type: 'button', class: 'ct-media-tile ct-media-doc', title: m.file_name || 'Video',
                  onclick: () => window.open(src, '_blank', 'noopener'),
                }, el('span', { class: 'ct-m-kind' }, 'VIDEO'), el('span', { class: 'ct-m-name' }, m.file_name || fmtRelTime(m.sent_at)));
              }
              return el('a', {
                class: 'ct-media-tile ct-media-doc',
                href: src + (m.mime === 'application/pdf' ? '' : '?download=1'),
                onclick: m.mime === 'application/pdf' ? (e) => { e.preventDefault(); openPDF(src, m.file_name || 'dokumen.pdf'); } : undefined,
              }, el('span', { class: 'ct-m-kind' }, (m.kind || 'DOC').toUpperCase()),
                el('span', { class: 'ct-m-name' }, m.file_name || fmtRelTime(m.sent_at)));
            }));
          timeline.append(
            el('div', { class: 'ct-media-group' },
              el('div', { class: 'ct-media-date' }, dateLabel),
              grid));
        }
        const existing = rightBody.querySelector('.ct-media-timeline');
        if (existing) existing.replaceWith(timeline);
        else rightBody.append(timeline);
      };

      rightBody.replaceChildren(subTabBar, el('div', { class: 'ct-media-timeline' }));
      renderMediaContent();
      return;
    }

    // Default tab: Atribut & grup bersama & layanan
    const attrs = el('dl', { class: 'facts' },
      fact('Nama tersimpan', d.name || '–'),
      fact('Push name (WA)', d.push_name || '–'),
      fact('Nomor', d.phone ? '+' + d.phone : '–'),
      fact('JID', d.jid),
      fact('LID', d.lid || ''),
      isPersonal() ? null : fact('Pelanggan', d.customer_name || ''),
      fact('Email', d.email || ''),
      fact('Kota', d.city || ''));
    const secs = [el('div', { class: 'info-sec' }, attrs)];
    if ((d.services || []).length) {
      secs.push(el('div', { class: 'info-sec' },
        el('div', { class: 'sec-title' }, 'Layanan tertaut'),
        el('div', { class: 'ct-svcs' }, ...d.services.map((sv) => svcCard(sv)))));
    }
    const cg = d.common_groups || [];
    secs.push(el('div', { class: 'info-sec flat' },
      el('div', { class: 'sec-title' }, cg.length ? `${cg.length} grup yang sama` : 'Grup yang sama'),
      cg.length
        ? el('ul', { class: 'members clickable' }, ...cg.map((g) => el('li', {
            onclick: () => openChat({ id: g.id, jid: g.jid, type: 'group', name: g.name }),
          },
            avatar(g.jid, g.name, 'group', 'sm'),
            el('div', { class: 'm-main' },
              el('div', { class: 'm-name' }, g.name || jidNumber(g.jid)),
              el('div', { class: 'm-sub' }, g.member_count ? `${g.member_count} anggota` : 'Grup')),
            g.role && g.role !== 'member' ? el('span', { class: 'role' }, g.role === 'superadmin' ? 'pemilik' : 'admin') : null)))
        : el('p', { class: 'hint' }, 'Tidak terhubung di grup bersama.')));
    rightBody.replaceChildren(...secs);
  };

  renderContactRight();
  body.replaceChildren(el('div', { class: 'ct-layout' },
    el('div', { class: 'ct-left' }, ...leftChildren),
    el('div', { class: 'ct-right' }, tabsBar, rightBody)));
}

// ---------- filter tanggal ----------
function rangeParams(p = new URLSearchParams()) {
  if (state.cal.from) p.set('from', state.cal.from);
  if (state.cal.to) p.set('to', state.cal.to);
  return p;
}
const filterActive = () => !!(state.cal.from || state.cal.to);

function calRangeText(from = state.cal.from, to = state.cal.to) {
  if (!from && !to) return 'Semua tanggal · seret untuk pilih';
  if (from && (!to || from === to)) return fmtYMDLabel(from);
  return `${fmtYMDLabel(from)} – ${fmtYMDLabel(to)}`;
}

function syncFilterBtn() {
  const btn = $('#filter-btn');
  btn.classList.toggle('on', filterActive() || !$('#cal-panel').hidden);
  btn.title = filterActive() ? 'Filter tanggal: ' + calRangeText() : 'Filter tanggal';
}

const fmtYMDLabel = (s) => (s && /^\d{4}-\d{2}-\d{2}$/.test(s) ? state.fmt.utcDate.format(new Date(s + 'T00:00:00Z')) : (s || '…'));

function heatLevel(count, max) {
  if (!count || count <= 0) return 0;
  if (max <= 8) return Math.min(4, Math.max(1, Math.ceil((count / Math.max(1, max)) * 4)));
  return Math.min(4, Math.max(1, Math.ceil(Math.sqrt(count / max) * 4)));
}

function clampCalPos(left, top) {
  const panel = $('#cal-panel');
  const w = panel.offsetWidth || 276;
  const h = panel.offsetHeight || 280;
  return {
    left: Math.max(8, Math.min(left, window.innerWidth - w - 8)),
    top: Math.max(8, Math.min(top, window.innerHeight - h - 8)),
  };
}

function positionCalPanel() {
  const panel = $('#cal-panel');
  if (panel.hidden) return;
  let pos = state.cal.pos;
  if (!pos) {
    const anchor = $('#filter-btn').getBoundingClientRect();
    const w = panel.offsetWidth || 276;
    pos = { left: anchor.right - w, top: anchor.bottom + 6 };
  }
  pos = clampCalPos(pos.left, pos.top);
  state.cal.pos = pos;
  panel.style.left = pos.left + 'px';
  panel.style.top = pos.top + 'px';
  panel.style.right = 'auto';
}

function closeCalendarPanel() {
  $('#cal-panel').hidden = true;
  syncFilterBtn();
}

function openCalendarPanel() {
  const panel = $('#cal-panel');
  panel.hidden = false;
  if (state.cur && state.cal.chatId !== state.cur.id) loadChatCalendar(state.cur.id);
  else renderCalendar();
  positionCalPanel();
  syncFilterBtn();
}

function setDateRange(from, to) {
  state.cal.from = from || '';
  state.cal.to = to || '';
  if (from) state.cal.month = from.slice(0, 7);
  syncFilterBtn();
  renderCalendar();
  loadMessages(true);
}

(() => {
  const panel = $('#cal-panel');
  let winDrag = null;
  let rangeDrag = null;

  const paintDrag = () => {
    if (!rangeDrag) return;
    const lo = rangeDrag.start <= rangeDrag.end ? rangeDrag.start : rangeDrag.end;
    const hi = rangeDrag.start <= rangeDrag.end ? rangeDrag.end : rangeDrag.start;
    panel.querySelectorAll('.cal-day[data-date]').forEach((b) => {
      const d = b.dataset.date;
      const inR = d >= lo && d <= hi;
      b.classList.toggle('sel', inR);
      b.classList.toggle('sel-edge', d === lo || d === hi);
    });
    const lbl = $('#cal-range-lbl');
    if (lbl) lbl.textContent = calRangeText(lo, hi);
  };

  panel.addEventListener('pointerdown', (e) => {
    if (e.button > 0) return;
    const dayBtn = e.target.closest('.cal-day[data-date]');
    if (dayBtn) {
      const ds = dayBtn.dataset.date;
      rangeDrag = { id: e.pointerId, start: ds, end: ds, moved: false };
      panel.setPointerCapture(e.pointerId);
      paintDrag();
      e.preventDefault();
      return;
    }
    const head = e.target.closest('.cal-head');
    if (!head || e.target.closest('button')) return;
    const r = panel.getBoundingClientRect();
    winDrag = { id: e.pointerId, dx: e.clientX - r.left, dy: e.clientY - r.top, head };
    head.classList.add('dragging');
    panel.setPointerCapture(e.pointerId);
    e.preventDefault();
  });
  panel.addEventListener('pointermove', (e) => {
    if (rangeDrag && e.pointerId === rangeDrag.id) {
      const hit = document.elementFromPoint(e.clientX, e.clientY);
      const dayBtn = hit && hit.closest ? hit.closest('.cal-day[data-date]') : null;
      if (dayBtn && panel.contains(dayBtn)) {
        if (dayBtn.dataset.date !== rangeDrag.end) {
          rangeDrag.end = dayBtn.dataset.date;
          if (rangeDrag.end !== rangeDrag.start) rangeDrag.moved = true;
          paintDrag();
        }
      }
      return;
    }
    if (!winDrag || e.pointerId !== winDrag.id) return;
    const pos = clampCalPos(e.clientX - winDrag.dx, e.clientY - winDrag.dy);
    state.cal.pos = pos;
    panel.style.left = pos.left + 'px';
    panel.style.top = pos.top + 'px';
    panel.style.right = 'auto';
  });
  const endDrag = (e) => {
    if (rangeDrag && e.pointerId === rangeDrag.id) {
      const lo = rangeDrag.start <= rangeDrag.end ? rangeDrag.start : rangeDrag.end;
      const hi = rangeDrag.start <= rangeDrag.end ? rangeDrag.end : rangeDrag.start;
      const moved = rangeDrag.moved;
      rangeDrag = null;
      if (!moved && state.cal.from === lo && state.cal.to === hi) {
        setDateRange('', '');
      } else {
        setDateRange(lo, hi);
      }
      return;
    }
    if (!winDrag || e.pointerId !== winDrag.id) return;
    winDrag.head.classList.remove('dragging');
    winDrag = null;
  };
  panel.addEventListener('pointerup', endDrag);
  panel.addEventListener('pointercancel', endDrag);
  window.addEventListener('resize', () => {
    if (!panel.hidden && state.cal.pos) positionCalPanel();
  });
})();

function shiftCalMonth(delta) {
  const cur = state.cal.month || todayStr().slice(0, 7);
  const [y, m] = cur.split('-').map(Number);
  const d = new Date(Date.UTC(y, m - 1 + delta, 1));
  state.cal.month = d.toISOString().slice(0, 7);
  renderCalendar();
}

function renderCalendar() {
  const panel = $('#cal-panel');
  if (panel.hidden) return;
  const from = state.cal.from, to = state.cal.to;
  const ym = state.cal.month || (from ? from.slice(0, 7) : '') ||
    (state.cal.days.length ? state.cal.days[state.cal.days.length - 1].key.slice(0, 7) : todayStr().slice(0, 7));
  state.cal.month = ym;
  const [y, m] = ym.split('-').map(Number);
  const title = state.fmt.utcMonth.format(new Date(Date.UTC(y, m - 1, 1)));
  const firstDow = (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7; // Senin = 0
  const daysInMonth = new Date(Date.UTC(y, m, 0)).getUTCDate();
  const today = todayStr();

  const cells = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'].map((wd) => el('div', { class: 'cal-wd' }, wd));
  for (let i = 0; i < firstDow; i++) cells.push(el('div', {}));
  for (let day = 1; day <= daysInMonth; day++) {
    const dateStr = `${y}-${String(m).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
    const cnt = state.cal.map.get(dateStr) || 0;
    const lvl = heatLevel(cnt, state.cal.max);
    const inRange = !!(from || to) && (!from || dateStr >= from) && (!to || dateStr <= to);
    const edge = inRange && (dateStr === from || dateStr === to);
    const cls = 'cal-day' + (lvl ? ' lvl-' + lvl : '') + (inRange ? ' sel' : '') + (edge ? ' sel-edge' : '') + (dateStr === today ? ' today' : '');
    cells.push(el('button', {
      type: 'button',
      class: cls,
      'data-date': dateStr,
      title: `${fmtYMDLabel(dateStr)}: ${cnt ? cnt + ' pesan' : 'tidak ada pesan'}`,
    }, day));
  }

  panel.replaceChildren(
    el('div', { class: 'cal-head', title: 'Geser jendela kalender' },
      el('button', { type: 'button', title: 'Bulan sebelumnya', onclick: () => shiftCalMonth(-1) }, '‹'),
      el('strong', {}, title),
      el('button', { type: 'button', title: 'Bulan berikutnya', onclick: () => shiftCalMonth(1) }, '›'),
      el('button', { type: 'button', title: 'Ke bulan ini', onclick: () => { state.cal.month = today.slice(0, 7); renderCalendar(); } }, 'Kini'),
      el('button', { type: 'button', title: 'Tutup kalender', 'aria-label': 'Tutup kalender', onclick: closeCalendarPanel }, '×')),
    el('div', { class: 'cal-grid' }, ...cells),
    el('div', { class: 'cal-range-bar' },
      el('span', { id: 'cal-range-lbl' }, calRangeText(from, to)),
      filterActive() ? el('button', { class: 'link', type: 'button', onclick: () => setDateRange('', '') }, 'Reset') : null),
    el('div', { class: 'cal-legend' },
      el('span', {}, 'Kosong'), el('span', { class: 'cal-swatch', title: '0 pesan' }),
      el('span', {}, 'Sedikit'), el('span', { class: 'cal-swatch lvl-1' }), el('span', { class: 'cal-swatch lvl-2' }),
      el('span', { class: 'cal-swatch lvl-3' }), el('span', { class: 'cal-swatch lvl-4' }), el('span', {}, 'Banyak')),
  );
  positionCalPanel();
}

async function loadChatCalendar(chatId) {
  if (!chatId || state.roTicket || isNOC()) return;
  try {
    const data = await api(`/api/chats/${chatId}/calendar`);
    if (!state.cur || state.cur.id !== chatId) return;
    const days = data.days || [];
    const map = new Map();
    let max = 0;
    days.forEach((d) => {
      map.set(d.key, d.count);
      if (d.count > max) max = d.count;
    });
    const prevMonth = state.cal.chatId === chatId ? state.cal.month : '';
    const month = prevMonth || (state.cal.from ? state.cal.from.slice(0, 7) : (days.length ? days[days.length - 1].key.slice(0, 7) : todayStr().slice(0, 7)));
    state.cal = { chatId, days, map, max, month, from: state.cal.from, to: state.cal.to, pos: state.cal.pos };
    renderCalendar();
  } catch { /* abaikan */ }
}

$('#filter-btn').addEventListener('click', () => {
  if ($('#cal-panel').hidden) openCalendarPanel();
  else closeCalendarPanel();
});

// ---------- pesan ----------
function updateROBanner(tk) {
  const b = $('#ro-banner');
  if (!tk || !isNOC()) { b.hidden = true; return; }
  b.hidden = false;
  b.classList.toggle('ended', !!tk.end_message_id);
  b.textContent = tk.end_message_id
    ? `Pantau chat ${tk.number} (read-only) · Percakapan berakhir pada pesan yang ditandai helpdesk.`
    : `Pantau chat ${tk.number} (read-only · live) · Mulai dari pesan tiket hingga pesan terbaru.`;
}

function markChatRead(chatId, upToId = 0) {
  if (isNOC() || state.roTicket || !chatId) return;
  const c = state.chats.find((x) => x.id === chatId);
  if (c) {
    const hadManual = !!c.marked_unread;
    c.unread = 0;
    c.marked_unread = false;
    if (hadManual) renderChats();
    syncUnreadRingtoneState(state.chats);
  }
  api(`/api/chats/${chatId}/read`, { method: 'POST', body: { up_to_id: upToId || 0 } })
    .then((res) => {
      if (res && res.wa_read_id && state.cur && state.cur.id === chatId && !state.roTicket) {
        if (advanceWAReadID(res.wa_read_id)) syncUnreadBubbles();
      }
    })
    .catch(() => {});
}

let ctxChat = null;
function closeChatContextMenu() {
  ctxChat = null;
  $('#ctx-menu').hidden = true;
}

function openChatContextMenu(x, y, c) {
  ctxChat = c;
  const menu = $('#ctx-menu');
  const setLbl = (act, txt) => {
    const span = menu.querySelector(`button[data-act="${act}"] .ctx-lbl`);
    if (span) span.textContent = txt;
  };
  const unreadBtn = menu.querySelector('button[data-act="unread"]');
  const readBtn = menu.querySelector('button[data-act="read"]');
  const isUnread = (c.wa_unread || 0) > 0 || !!c.marked_unread;
  if (unreadBtn) unreadBtn.hidden = isUnread;
  if (readBtn) readBtn.hidden = !isUnread;
  setLbl('pin', c.pinned_at ? 'Lepas sematan' : 'Sematkan chat');
  setLbl('mute', c.is_muted ? 'Bunyikan notifikasi' : 'Bisukan notifikasi');
  setLbl('archive', c.is_archived ? 'Keluarkan dari arsip' : 'Arsipkan chat');
  menu.hidden = false;
  const rect = menu.getBoundingClientRect();
  const left = Math.max(8, Math.min(x, window.innerWidth - rect.width - 8));
  const top = Math.max(8, Math.min(y, window.innerHeight - rect.height - 8));
  menu.style.left = left + 'px';
  menu.style.top = top + 'px';
}

async function markChatAsUnread(c) {
  if (!c || isNOC()) return;
  try {
    await api(`/api/chats/${c.id}/unread`, { method: 'POST' });
    c.marked_unread = true;
    renderChats();
    refreshChatsSoon();
    toast('Ditandai belum dibaca');
  } catch (err) { toast(err.message); }
}

async function toggleChatFlag(c, patch, okMsg) {
  if (!c || isNOC()) return;
  try {
    const res = await api(`/api/chats/${c.id}/flags`, { method: 'PATCH', body: patch });
    c.pinned_at = res.pinned_at || null;
    c.is_archived = !!res.is_archived;
    c.is_muted = !!res.is_muted;
    if (state.cur && state.cur.id === c.id) {
      state.cur.pinned_at = c.pinned_at;
      state.cur.is_archived = c.is_archived;
      state.cur.is_muted = c.is_muted;
      $('#chat-sub').textContent = chatSubtitle(state.cur);
    }
    renderChats();
    refreshChatsSoon();
    toast(okMsg);
  } catch (err) { toast(err.message); }
}

async function markChatReadWithReceipt(c) {
  if (!c || isNOC()) return;
  try {
    const res = await api(`/api/chats/${c.id}/read`, { method: 'POST', body: { up_to_id: 0, force_wa: true } });
    c.unread = 0;
    c.marked_unread = false;
    c.wa_unread = 0;
    if (state.cur && state.cur.id === c.id && !state.roTicket) {
      if (res && advanceWAReadID(res.wa_read_id)) syncUnreadBubbles();
    }
    renderChats();
    refreshChatsSoon();
    if (res && res.wa_sent) toast('Ditandai sudah dibaca & terkirim ke WhatsApp');
    else if (state.features && state.features.send) toast('Chat sudah ditandai dibaca');
    else toast('Ditandai dibaca di aplikasi (kirim WA nonaktif)');
  } catch (err) { toast(err.message); }
}

$('#ctx-menu').addEventListener('click', (e) => {
  const btn = e.target.closest('button[data-act]');
  if (!btn || !ctxChat) return;
  const c = ctxChat;
  const act = btn.dataset.act;
  closeChatContextMenu();
  if (act === 'read') markChatReadWithReceipt(c);
  else if (act === 'unread') markChatAsUnread(c);
  else if (act === 'pin') toggleChatFlag(c, { pinned: !c.pinned_at }, c.pinned_at ? 'Sematan dilepas' : 'Chat disematkan');
  else if (act === 'mute') toggleChatFlag(c, { muted: !c.is_muted }, c.is_muted ? 'Notifikasi dibunyikan' : 'Chat dibisukan');
  else if (act === 'archive') toggleChatFlag(c, { archived: !c.is_archived }, c.is_archived ? 'Dikeluarkan dari arsip' : 'Chat diarsipkan');
  else if (act === 'info') {
    if (c.type === 'personal') openContactDetail(c.jid);
    else openInfo(false, c);
  }
});
document.addEventListener('pointerdown', (e) => {
  if (!$('#ctx-menu').hidden && !e.target.closest('#ctx-menu')) closeChatContextMenu();
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && !$('#ctx-menu').hidden) closeChatContextMenu();
});
$('#chat-list').addEventListener('scroll', closeChatContextMenu, { passive: true });
window.addEventListener('blur', closeChatContextMenu);
window.addEventListener('resize', closeChatContextMenu);

function openChat(c, opts = {}) {
  const prevId = state.cur && state.cur.id;
  state.roTicket = null;
  $('#ro-banner').hidden = true;
  closeMsgSearch(false);
  if (opts.highlight) state.msgHighlight = opts.highlight;
  state.cur = c;
  state.msgs = [];
  state.curWAReadID = 0;
  state.hasNewer = false;
  state.newMsgs = 0;
  state.pinBottom = false;
  msgLastScrollTop = 0;
  setSelectMode(false);
  $('#cal-panel').hidden = true;
  if (prevId !== c.id) state.cal = { chatId: 0, days: [], map: new Map(), max: 0, month: '', from: '', to: '', pos: state.cal.pos };
  else { state.cal.from = ''; state.cal.to = ''; }
  syncFilterBtn();
  clearAttach();
  clearReplyTo();
  state.mentions = [];
  closeMentionPop();
  state.ct = null;
  $('#info').classList.remove('full');
  $('#info').hidden = true;
  $('#report').hidden = true;
  $('#services-page').hidden = true;
  $('#settings-view').hidden = true;
  $('#empty').hidden = true;
  $('#chat').hidden = false;
  $('#app').classList.add('show-chat');
  $('#chat-title').textContent = chatTitle(c);
  $('#chat-sub').textContent = chatSubtitle(c);
  // personal chat: chat-sub bisa di-klik untuk copy nomor
  const chatSubEl = $('#chat-sub');
  if (c.type === 'personal') chatSubEl.setAttribute('data-copyable', '1');
  else chatSubEl.removeAttribute('data-copyable');
  if (prevId !== c.id) {
    $('#head-avatar').replaceWith(Object.assign(avatar(c.jid, c.name, c.type), { id: 'head-avatar' }));
  }
  document.querySelectorAll('#chat-list li').forEach((li) => {
    const active = Number(li.dataset.id) === c.id;
    li.classList.toggle('active', active);
  });
  renderSvcBar();
  updateScrollBtn();
  if (opts.load !== false) loadMessages(true);
  markChatRead(c.id);
  $('#text').focus();
}

async function openMessageHit(h, q) {
  const existing = state.chats.find((c) => c.id === h.chat_id);
  const c = existing || { id: h.chat_id, jid: h.chat_jid, type: h.chat_type, name: h.chat_name };
  openChat(c, { load: false, highlight: q });
  await loadMessages();
  await revealMessage(h.id);
}

$('#back').addEventListener('click', () => {
  closeMsgSearch(false);
  closeCalendarPanel();
  if (isNOC()) {
    state.roTicket = null;
    state.cur = null;
    state.tk = null;
    $('#chat').hidden = true;
    $('#info').hidden = true;
    $('#ro-banner').hidden = true;
    markTicketRow();
  }
  $('#app').classList.remove('show-chat');
});

// klik chat-title / head-avatar membuka kontak atau info grup
function openCurrentChatInfo() {
  const c = state.cur;
  if (!c) return;
  if (c.type === 'personal') openContactDetail(c.jid);
  else openInfo(false, c);
}
document.addEventListener('click', (e) => {
  if (e.target.closest('#chat-title') || e.target.closest('#head-avatar')) {
    openCurrentChatInfo();
  }
});
// klik chat-sub copy nomor telepon (personal saja)
document.addEventListener('click', (e) => {
  if (!e.target.closest('#chat-sub')) return;
  const c = state.cur;
  if (!c || c.type !== 'personal') return;
  const num = jidNumber(c.jid);
  if (!num) return;
  navigator.clipboard.writeText('+' + num).then(() => toast('Nomor +' + num + ' disalin')).catch(() => {});
});

function chatMessagesEndpoint() {
  return state.roTicket
    ? `/api/tickets/${state.roTicket.id}/chat?`
    : `/api/chats/${state.cur.id}/messages?`;
}

function isUnreadMsg(m) {
  return !state.roTicket && !isNOC() && !m.from_me && !m.ctx && !m.deleted_at && m.type !== 'system' && m.id > (state.curWAReadID || 0);
}

function advanceWAReadID(candidate) {
  const next = Number(candidate || 0);
  if (next > (state.curWAReadID || 0)) {
    state.curWAReadID = next;
    return true;
  }
  return false;
}

function syncUnreadBubbles() {
  const byId = new Map(state.msgs.map((m) => [m.id, m]));
  document.querySelectorAll('#messages .row-msg').forEach((row) => {
    const bubble = row.querySelector('.msg');
    if (!bubble) return;
    const unread = rowMsgIds(row).some((id) => {
      const m = byId.get(id);
      return m && isUnreadMsg(m);
    });
    bubble.classList.toggle('unread', unread);
  });
}

async function syncWAReadState() {
  const chat = state.cur;
  if (!chat || state.roTicket || isNOC()) return;
  try {
    const data = await api(`/api/chats/${chat.id}/messages?limit=1`);
    if (!state.cur || state.cur.id !== chat.id || state.roTicket) return;
    if (advanceWAReadID(data.wa_read_id)) syncUnreadBubbles();
  } catch { /* abaikan */ }
}

async function loadMessages(scrollTopOnFilter = false) {
  const chat = state.cur;
  if (!chat) return;
  const roID = state.roTicket ? state.roTicket.id : 0;
  if (!state.msgs.length) $('#messages').replaceChildren(el('div', { class: 'none' }, 'Memuat…'));
  const p = rangeParams(new URLSearchParams({ limit: '100' }));
  try {
    const data = await api(chatMessagesEndpoint() + p);
    if (!state.cur || state.cur.id !== chat.id || (state.roTicket ? state.roTicket.id : 0) !== roID) return;
    state.msgs = data.messages;
    state.curWAReadID = Number(data.wa_read_id || 0);
    state.hasMore = data.has_more;
    state.hasNewer = false;
    state.ctxMore = !state.roTicket;
    state.newMsgs = 0;
    const toTop = scrollTopOnFilter && filterActive();
    renderMessages({ stick: !toTop, scrollTop: toTop });
  } catch (err) { toast(err.message); }
}

async function loadOlder(stepLimit = 100) {
  const chat = state.cur;
  const first = state.msgs[0];
  if (!chat || !first) return;
  const roID = state.roTicket ? state.roTicket.id : 0;
  const useRange = state.hasMore || !!state.roTicket; // NOC hanya boleh baca di dalam jendela tiket
  const p = new URLSearchParams({ before: String(first.id), limit: String(state.hasMore ? stepLimit : 20) });
  if (useRange && !state.roTicket) rangeParams(p);
  try {
    const data = await api(chatMessagesEndpoint() + p);
    if (!state.cur || state.cur.id !== chat.id || (state.roTicket ? state.roTicket.id : 0) !== roID) return;
    advanceWAReadID(data.wa_read_id);
    if (!state.hasMore && !state.roTicket) data.messages.forEach((m) => { m.ctx = true; });
    state.msgs = data.messages.concat(state.msgs);
    if (state.msgs.length > MAX_RENDERED_MSGS) {
      state.msgs = state.msgs.slice(0, MAX_RENDERED_MSGS);
      state.hasNewer = true;
    }
    if (state.hasMore || state.roTicket) state.hasMore = data.has_more; else state.ctxMore = data.has_more;
    renderMessages({ keepScroll: true });
  } catch (err) { toast(err.message); }
}

async function loadNewer(stepLimit = 100) {
  const chat = state.cur;
  const last = state.msgs[state.msgs.length - 1];
  if (!chat || !last) return;
  const roID = state.roTicket ? state.roTicket.id : 0;
  const p = new URLSearchParams({ after: String(last.id), limit: String(stepLimit) });
  if (!state.roTicket) rangeParams(p);
  const box = $('#messages');
  const prevTop = box.scrollTop;
  try {
    const data = await api(chatMessagesEndpoint() + p);
    if (!state.cur || state.cur.id !== chat.id || (state.roTicket ? state.roTicket.id : 0) !== roID) return;
    advanceWAReadID(data.wa_read_id);
    const have = new Set(state.msgs.map((m) => m.id));
    const fresh = (data.messages || []).filter((m) => !have.has(m.id));
    state.msgs = state.msgs.concat(fresh);
    state.hasNewer = !!data.has_more;
    if (state.msgs.length > MAX_RENDERED_MSGS) {
      state.msgs = state.msgs.slice(state.msgs.length - MAX_RENDERED_MSGS);
      state.hasMore = true;
    }
    renderMessages();
    if (state.hasNewer) {
      box.scrollTop = prevTop;
      syncBottomPin(box);
    } else {
      scrollToBottom();
    }
  } catch (err) { toast(err.message); }
}

const nearBottom = () => { const b = $('#messages'); return b.scrollHeight - b.scrollTop - b.clientHeight < 200; };
const isAtBottom = (b = $('#messages')) => b.scrollHeight - b.scrollTop - b.clientHeight <= 24;
let msgLastScrollTop = 0;

function syncBottomPin(b = $('#messages')) {
  msgLastScrollTop = b.scrollTop;
  state.pinBottom = isAtBottom(b);
  updateScrollBtn();
}

function scrollToBottom() {
  if (state.hasNewer && state.cur) {
    loadMessages();
    return;
  }
  const b = $('#messages');
  state.pinBottom = true;
  b.scrollTop = b.scrollHeight;
  msgLastScrollTop = b.scrollTop;
  state.newMsgs = 0;
  updateScrollBtn();
}

function stickIfPinned() {
  if (!state.pinBottom || state.hasNewer) return;
  const b = $('#messages');
  b.scrollTop = b.scrollHeight;
  msgLastScrollTop = b.scrollTop;
  updateScrollBtn();
}

function updateScrollBtn() {
  const b = $('#messages');
  const far = !!(state.cur && (state.hasNewer || (state.msgs.length > 0 && (b.scrollHeight - b.scrollTop - b.clientHeight > 220))));
  $('#scroll-bottom').hidden = !far;
  if (!far) state.newMsgs = 0;
  const dot = $('#new-msg-dot');
  dot.textContent = state.newMsgs;
  dot.hidden = state.newMsgs === 0;
}
$('#messages').addEventListener('scroll', () => {
  const b = $('#messages');
  // Saat media baru dimuat, scrollHeight bertambah tanpa menurunkan scrollTop;
  // hanya lepas pin jika pengguna memang men-scroll ke atas menjauhi dasar.
  if (isAtBottom(b)) {
    state.pinBottom = true;
  } else if (b.scrollTop < msgLastScrollTop - 2) {
    state.pinBottom = false;
  }
  msgLastScrollTop = b.scrollTop;
  updateScrollBtn();
}, { passive: true });
if (typeof ResizeObserver !== 'undefined') {
  new ResizeObserver(stickIfPinned).observe($('#messages'));
}
$('#scroll-bottom').addEventListener('click', scrollToBottom);

async function appendNew(opts = {}) {
  const chat = state.cur;
  if (!chat) return;
  if (state.hasNewer) {
    state.newMsgs += 1;
    updateScrollBtn();
    return;
  }
  const roID = state.roTicket ? state.roTicket.id : 0;
  const last = [...state.msgs].reverse().find((m) => !m.ctx);
  const p = state.roTicket ? new URLSearchParams({ limit: '100' }) : rangeParams(new URLSearchParams({ limit: '100' }));
  if (last) p.set('after', String(last.id));
  try {
    const data = await api(chatMessagesEndpoint() + p);
    if (!state.cur || state.cur.id !== chat.id || (state.roTicket ? state.roTicket.id : 0) !== roID) return;
    let readAdvanced = advanceWAReadID(data.wa_read_id);
    if (!data.messages.length) {
      if (readAdvanced) syncUnreadBubbles();
      return;
    }
    const have = new Set(state.msgs.map((m) => m.id));
    const fresh = data.messages.filter((m) => !have.has(m.id));
    for (const m of fresh) {
      if (m.from_me && advanceWAReadID(m.id)) readAdvanced = true;
    }
    if (!fresh.length) {
      if (readAdvanced) syncUnreadBubbles();
      return;
    }

    const box = $('#messages');
    const stick = state.pinBottom || nearBottom();
    const prevLast = state.msgs[state.msgs.length - 1];
    if (!state.msgs.length) box.querySelectorAll('.none').forEach((n) => n.remove());
    const startIdx = state.msgs.length;
    state.msgs = state.msgs.concat(fresh);

    if (stick && state.msgs.length > MAX_RENDERED_MSGS) {
      state.msgs = state.msgs.slice(state.msgs.length - MAX_RENDERED_MSGS);
      state.hasMore = true;
      renderMessages({ stick: true });
    } else {
      let renderFrom = startIdx;
      let lastDay = prevLast ? dayKey(prevLast.sent_at) : '';
      if (startIdx > 0 && sameAlbumGroup(state.msgs[startIdx - 1], state.msgs[startIdx])) {
        const [tailStart] = groupBoundsAt(state.msgs, startIdx - 1);
        const oldRow = findMsgRow(state.msgs[tailStart].id);
        if (oldRow) oldRow.remove();
        renderFrom = tailStart;
        lastDay = dayKey(state.msgs[tailStart].sent_at);
      }

      if (opts.removePendingId) {
        box.querySelector(`.row-msg.pending[data-pending="${opts.removePendingId}"]`)?.remove();
      }
      for (const m of fresh) {
        if (!m.from_me) continue;
        const match = [...box.querySelectorAll('.row-msg.pending')].find((n) => n.dataset.body === (m.body || ''));
        if (match) match.remove();
      }
      const frag = document.createDocumentFragment();
      frag.append(...renderMsgNodes(state.msgs, renderFrom, lastDay));
      const firstPending = box.querySelector('.row-msg.pending');
      if (firstPending) box.insertBefore(frag, firstPending);
      else box.append(frag);
      if (readAdvanced) syncUnreadBubbles();

      if (stick) {
        scrollToBottom();
        if (!document.hidden && fresh.some((m) => !m.from_me)) {
          markChatRead(chat.id, fresh[fresh.length - 1].id);
        }
      } else {
        state.newMsgs += fresh.filter((m) => !m.from_me).length;
        updateScrollBtn();
      }
    }
    if (!$('#cal-panel').hidden && !state.roTicket && !isNOC()) loadChatCalendar(chat.id);
  } catch { /* abaikan; event berikutnya akan mencoba lagi */ }
}

// ---------- isi pesan ----------
function docCard(md, src, hl = '') {
  const isPDF = md && ((md.mime || '').toLowerCase() === 'application/pdf' || /\.pdf$/i.test(md.file_name || ''));
  const attrs = isPDF
    ? {
        class: 'doc',
        href: src,
        target: '_blank',
        rel: 'noopener',
        title: 'Buka pratinjau PDF',
        onclick: (e) => {
          if (state.selectMode || e.metaKey || e.ctrlKey || e.shiftKey) return;
          e.preventDefault();
          openPDF(src, md.file_name || 'dokumen.pdf');
        },
      }
    : { class: 'doc', href: src, download: md.file_name || '', target: '_blank', rel: 'noopener' };
  return el('a', attrs,
    icon('doc'),
    el('div', {},
      el('div', { class: 'dn' }, highlightText(md.file_name || 'Berkas', hl)),
      el('div', { class: 'ds' }, [md.mime, humanSize(md.size)].filter(Boolean).join(' · '))));
}

function mediaNode(m, onResize, hl = '') {
  const md = m.media;
  if (!md) return null;
  const label = (TYPE_LABEL[md.kind] || 'Lampiran').toLowerCase();
  if (md.status === 'pending') return el('div', { class: 'media-ph' }, el('span', { class: 'spin' }), 'Mengunduh ' + label + '…');
  if (md.status === 'failed') return el('div', { class: 'media-ph failed' }, 'Gagal mengunduh ' + label);
  const src = '/api/media/' + md.id;
  switch (md.kind) {
    case 'image':
    case 'sticker': {
      const thumbSrc = md.kind === 'image' ? src + '?thumb=1' : src;
      const img = el('img', { class: 'media-img' + (m.media.kind === 'sticker' ? ' sticker' : ''), src: thumbSrc, alt: md.file_name || label, loading: 'lazy' });
      img.addEventListener('error', () => {
        img.replaceWith(docCard(md, src, hl));
        if (onResize) onResize();
      });
      img.addEventListener('load', () => {
        img.classList.add('loaded');
        if (onResize) onResize();
      });
      if (img.complete && img.naturalWidth > 0) img.classList.add('loaded');
      if (md.kind !== 'sticker') img.addEventListener('click', () => {
        if (!state.selectMode) openLightbox(src, md.file_name || '');
      });
      return img;
    }
    case 'video': {
      const video = el('video', { class: 'media-video', src, controls: true, preload: 'metadata' });
      if (onResize) video.addEventListener('loadedmetadata', onResize);
      return video;
    }
    case 'audio':
      return el('audio', { class: 'media-audio', src, controls: true, preload: 'none' });
    default:
      return docCard(md, src, hl);
  }
}

function statusTick(m) {
  if (!m.from_me || !m.wa_status) return null;
  if (m.wa_status >= 3) return el('span', { class: 'wa-tick read', title: m.wa_status === 4 ? 'Diputar' : 'Dibaca' }, icon('tick2'));
  if (m.wa_status === 2) return el('span', { class: 'wa-tick', title: 'Diterima' }, icon('tick2'));
  return el('span', { class: 'wa-tick', title: 'Terkirim' }, icon('tick1'));
}

function sameAlbumGroup(a, b) {
  if (!a || !b || !a.album_id || a.album_id !== b.album_id) return false;
  if ((a.type !== 'image' && a.type !== 'video') || (b.type !== 'image' && b.type !== 'video')) return false;
  return dayKey(a.sent_at) === dayKey(b.sent_at)
    && a.from_me === b.from_me
    && (a.sender_jid || '') === (b.sender_jid || '')
    && (a.agent_name || '') === (b.agent_name || '');
}

function groupBoundsAt(msgs, idx) {
  let start = idx, end = idx;
  while (start > 0 && sameAlbumGroup(msgs[start - 1], msgs[start])) start--;
  while (end + 1 < msgs.length && sameAlbumGroup(msgs[end], msgs[end + 1])) end++;
  return [start, end];
}

function rowMsgIds(row) {
  return row.dataset.ids ? row.dataset.ids.split(',').map(Number) : [Number(row.dataset.id)];
}

function findMsgRow(id) {
  return $(`#messages .row-msg[data-id="${id}"]`)
    || $(`#messages .album-item[data-id="${id}"]`)?.closest('.row-msg')
    || null;
}

function bubbleMeta(items, first) {
  const m0 = items[0];
  const last = items[items.length - 1];
  const group = state.cur && state.cur.type === 'group';
  // from_me tanpa agen = dikirim dari aplikasi WhatsApp (HP/perangkat tertaut), bukan lewat WATI.
  const viaApp = m0.from_me && !m0.agent_name;
  const who = m0.from_me
    ? (m0.agent_name || 'via App WA')
    : (group ? (m0.sender_name || (m0.sender_jid ? '+' + jidNumber(m0.sender_jid) : 'Anggota')) : null);
  const whoEl = who && (first || m0.from_me)
    ? el('div', { class: 'who' + (m0.from_me ? (viaApp ? ' via-app' : ' agent') : '') }, who) : null;
  if (whoEl && !m0.from_me) whoEl.style.color = nameColor(m0.sender_jid || who);

  const activeTk = state.roTicket || state.tk;
  const tkSeen = new Set(), endSeen = new Set();
  const tickets = [], endList = [];
  items.forEach((m) => {
    (m.tickets || []).forEach((t) => {
      if (!tkSeen.has(t.id)) { tkSeen.add(t.id); tickets.push(t); }
    });
    (m.end_tickets || []).forEach((t) => {
      if (!endSeen.has(t.id)) { endSeen.add(t.id); endList.push(t); }
    });
    if (activeTk && activeTk.end_message_id === m.id && !endSeen.has(activeTk.id)) {
      endSeen.add(activeTk.id);
      endList.push({ id: activeTk.id, number: activeTk.number, status: activeTk.status });
    }
  });
  const tks = [
    ...tickets.map((t) =>
      el('button', { class: 'tk-chip', type: 'button', title: 'Buka tiket ' + t.number, onclick: () => openTicket(t.id) }, t.number)),
    ...endList.map((t) =>
      el('button', { class: 'tk-chip end', type: 'button', title: 'Batas akhir chat ' + t.number, onclick: () => openTicket(t.id) }, 'Akhir · ' + t.number)),
  ];
  const editedItem = items.find((m) => !!m.edited_at);
  const edited = !!editedItem;
  const deletedItem = items.find((m) => !!m.deleted_at);
  const deleted = !!deletedItem;

  let timeEls = [];
  if (deleted && deletedItem && deletedItem.deleted_at) {
    const origFull = state.fmt.dayMonYear.format(new Date(last.sent_at)) + ', ' + state.fmt.timeSec.format(new Date(last.sent_at)).replace(/\./g, ':');
    const delFull = state.fmt.dayMonYear.format(new Date(deletedItem.deleted_at)) + ', ' + state.fmt.timeSec.format(new Date(deletedItem.deleted_at)).replace(/\./g, ':');
    timeEls = [
      el('span', { class: 'time', title: origFull },
        el('span', { class: 'original-lbl' }, 'original'),
        msgTime(last.sent_at), statusTick(last)),
      el('span', { class: 'time', title: delFull },
        el('span', { class: 'deleted-lbl' }, 'dihapus'),
        msgTime(deletedItem.deleted_at)),
    ];
  } else {
    timeEls = [
      el('span', {
        class: 'time',
        title: state.fmt.dayMonYear.format(new Date(last.sent_at)) + ', ' + state.fmt.timeSec.format(new Date(last.sent_at)).replace(/\./g, ':'),
      }, edited ? el('span', { class: 'edited-lbl' }, 'diedit') : null,
         msgTime(last.sent_at), statusTick(last)),
    ];
  }

  return { whoEl, tks, hasTicket: tickets.length > 0, hasEnd: endList.length > 0, deleted, timeEls };
}

function buildMsgRow(items, first, bubble, extraAttrs = {}) {
  const m0 = items[0];
  const group = state.cur && state.cur.type === 'group';
  const incoming = !m0.from_me;
  const selected = state.selectMode && items.every((m) => state.selectedMsgs.has(m.id));
  const row = el('div', {
    class: 'row-msg ' + (m0.from_me ? 'out' : 'in') + (first ? ' first' : '') + (selected ? ' selected' : ''),
    ...extraAttrs,
  });
  if (state.selectMode) {
    row.append(el('input', { type: 'checkbox', class: 'msg-check', 'aria-label': 'Pilih pesan', checked: selected }));
  }
  if (incoming && group) {
    row.append(first ? avatar(m0.sender_jid, m0.sender_name, 'personal', 'xs') : el('div', { class: 'av-slot' }));
  }
  row.append(bubble);
  row.addEventListener('click', (e) => {
    if (!state.selectMode) return;
    if (e.target.closest('.tk-chip, a, video, audio')) return;
    const target = items.length === 1 ? m0 : items;
    if (e.target.classList.contains('msg-check')) {
      toggleSelectMsg(target, row, e.target.checked);
      return;
    }
    toggleSelectMsg(target, row);
  });
  return row;
}

function contactNode(body, hl = '') {
  const lines = String(body || '').split('\n').map((s) => s.trim()).filter(Boolean);
  if (!lines.length) return null;
  return el('div', { class: 'contact-list' }, ...lines.map((line) => {
    const sep = line.indexOf(' · ');
    const name = sep >= 0 ? line.slice(0, sep) : line;
    const phone = sep >= 0 ? line.slice(sep + 3) : '';
    return el('div', { class: 'contact-card' },
      el('div', { class: 'contact-av' }, icon('person')),
      el('div', { class: 'contact-meta' },
        el('div', { class: 'contact-name' }, highlightText(name, hl)),
        phone ? el('div', { class: 'contact-phone' }, highlightText(phone, hl)) : null));
  }));
}

function resolveMentionText(text, mentions) {
  const s = String(text || '');
  if (!mentions || !s.includes('@')) return s;
  return s.replace(/@(\d+)/g, (full, id) => (mentions[id] ? '@' + mentions[id] : full));
}

function linkifyText(text, hl = '') {
  const s = String(text || '');
  const re = /(?:https?:\/\/|www\.)[^\s<>"{}|\\^`[\]]+/gi;
  if (!re.test(s)) return highlightText(s, hl);
  re.lastIndex = 0;
  const frag = document.createDocumentFragment();
  let pos = 0, m;
  while ((m = re.exec(s)) !== null) {
    let raw = m[0];
    let trim = '';
    while (/[.,!?;:)\]]$/.test(raw)) {
      const ch = raw.slice(-1);
      if (ch === ')' && (raw.match(/\(/g) || []).length >= (raw.match(/\)/g) || []).length) break;
      if (ch === ']' && (raw.match(/\[/g) || []).length >= (raw.match(/\]/g) || []).length) break;
      trim = ch + trim;
      raw = raw.slice(0, -1);
    }
    if (!raw) continue;
    if (m.index > pos) frag.append(highlightText(s.slice(pos, m.index), hl));
    const href = /^https?:\/\//i.test(raw) ? raw : 'https://' + raw;
    frag.append(el('a', {
      class: 'msg-link',
      href,
      target: '_blank',
      rel: 'noopener noreferrer',
    }, highlightText(raw, hl)));
    if (trim) frag.append(highlightText(trim, hl));
    pos = m.index + m[0].length;
  }
  if (!pos) return highlightText(s, hl);
  if (pos < s.length) frag.append(highlightText(s.slice(pos), hl));
  return frag;
}

function renderBodyText(text, hl = '', mentions = null) {
  const s = String(text || '');
  if (!mentions || !s.includes('@')) return linkifyText(s, hl);
  const re = /@(\d+)/g;
  const frag = document.createDocumentFragment();
  let pos = 0, m;
  while ((m = re.exec(s)) !== null) {
    const name = mentions[m[1]];
    if (!name) continue;
    if (m.index > pos) frag.append(linkifyText(s.slice(pos, m.index), hl));
    frag.append(el('span', { class: 'mention', title: m[0] }, '@', highlightText(name, hl)));
    pos = m.index + m[0].length;
  }
  if (!pos) return linkifyText(s, hl);
  if (pos < s.length) frag.append(linkifyText(s.slice(pos), hl));
  return frag;
}

function quoteNode(m, hl = '') {
  const q = m.reply;
  if (!q) return null;
  const label = TYPE_LABEL[q.type] || (q.type && q.type !== 'text' ? q.type : '');
  const rawBody = (q.body || '').trim();
  const mentions = q.mentions || m.mentions;
  const who = q.sender || 'Pesan';
  const bodyNodes = [];
  if (label) bodyNodes.push(el('span', { class: 'kind' }, '[' + label + ']'));
  if (rawBody) bodyNodes.push(renderBodyText(rawBody, hl, mentions));
  if (!bodyNodes.length) bodyNodes.push('(pesan)');
  return el('div', {
    class: 'quote' + (q.id ? ' clickable' : ''),
    title: q.id ? 'Lihat pesan asli' : undefined,
    onclick: q.id ? (e) => {
      if (state.selectMode) return;
      e.stopPropagation();
      revealMessage(q.id);
    } : undefined,
  },
    el('div', { class: 'quote-who' }, highlightText(who, hl)),
    el('div', { class: 'quote-body' }, ...bodyNodes),
  );
}

function reactionsNode(m) {
  const list = (m && m.reactions) || [];
  if (!list.length || m.deleted_at) return null;
  return el('div', { class: 'msg-reactions' },
    ...list.map((r) => el('button', {
      type: 'button',
      class: 'rx-pill' + (r.mine ? ' mine' : ''),
      title: r.mine ? 'Klik untuk menghapus reaksi Anda' : 'Beri reaksi ' + r.emoji,
      onclick: (e) => {
        e.stopPropagation();
        if (isNOC() || !(state.features && state.features.send)) return;
        sendReaction(m, r.mine ? '' : r.emoji);
      },
    }, r.emoji, r.count > 1 ? el('span', { class: 'rx-cnt' }, r.count) : null)));
}

function bubbleActions(target) {
  return el('div', { class: 'msg-actions' },
    isPersonal() ? null : el('button', { class: 'msg-act', type: 'button', title: 'Jadikan tiket', 'aria-label': 'Jadikan tiket', onclick: (e) => { e.stopPropagation(); openTicketDialog(target); } }, icon('ticket')),
    el('button', {
      class: 'msg-menu-btn', type: 'button', title: 'Opsi pesan', 'aria-label': 'Opsi pesan',
      onclick: (e) => {
        e.stopPropagation();
        const r = e.currentTarget.getBoundingClientRect();
        openMsgMenu(r.right, r.bottom + 4, target);
      },
    }, icon('down')),
  );
}

function makeBubble(m, bodyText, metaTimeEls, isOriginal = false, whoEl = null, tks = [], quote = null, media = null, contact = null, label = null) {
  const hl = state.msgHighlight;
  const deleted = !isOriginal && !!m.deleted_at;
  const visual = !isOriginal && media && m.media && m.media.status === 'ok' && (m.media.kind === 'image' || m.media.kind === 'video') && !bodyText && !quote && !deleted;
  const timeNodes = Array.isArray(metaTimeEls) ? metaTimeEls : (metaTimeEls ? [metaTimeEls] : []);
  return el('div', {
    class: 'msg ' + (m.from_me ? 'out' : 'in') + (m.ctx ? ' ctx' : '') + (isUnreadMsg(m) ? ' unread' : '') + (deleted ? ' deleted' : '') + (isOriginal ? ' is-original' : '') + (media ? ' has-media' : '') + (visual ? ' media-only' : ''),
    oncontextmenu: (e) => {
      if (isNOC() || state.selectMode || e.target.closest('a, video, audio')) return;
      e.preventDefault();
      openMsgMenu(e.clientX, e.clientY, m);
    },
  },
    !isOriginal ? bubbleActions(m) : null,
    whoEl,
    tks.length ? el('div', { class: 'msg-tickets' }, tks) : null,
    quote,
    media,
    contact,
    label ? el('span', { class: 'kind' }, '[' + label.toLowerCase() + ']') : null,
    !contact && bodyText ? el('span', { class: 'body' }, renderBodyText(bodyText, hl, m.mentions)) : null,
    reactionsNode(m),
    ...timeNodes,
  );
}

function renderMsg(m, first) {
  if (m.type === 'system') {
    const actor = m.sender_name || (m.sender_jid ? '+' + jidNumber(m.sender_jid) : '');
    const txt = (actor ? actor + ' ' : '') + (m.body || '');
    return el('div', { class: 'sys-msg', 'data-id': m.id, title: msgTime(m.sent_at) }, txt);
  }
  const hl = state.msgHighlight;
  const quote = quoteNode(m, hl);
  const media = mediaNode(m, stickIfPinned, hl);
  const contact = !media && m.type === 'contact' ? contactNode(m.body, hl) : null;
  const label = !media && !contact ? (TYPE_LABEL[m.type] || (m.type !== 'text' ? m.type : null)) : null;
  const { whoEl, tks, hasTicket, hasEnd, deleted } = bubbleMeta([m], first);

  const hasEditHistory = !deleted && !!(m.edited_at && m.original_body && m.original_body !== m.body);

  if (hasEditHistory) {
    const origTimeEl = el('span', {
      class: 'time',
      title: 'Waktu pesan asli: ' + state.fmt.dayMonYear.format(new Date(m.sent_at)) + ', ' + state.fmt.timeSec.format(new Date(m.sent_at)).replace(/\./g, ':'),
    }, el('span', { class: 'original-lbl' }, 'original'), msgTime(m.sent_at));

    const origBubble = makeBubble(m, m.original_body, [origTimeEl], true, whoEl, tks, quote, media, contact, label);

    const editTimeEl = el('span', {
      class: 'time',
      title: 'Diedit pada: ' + state.fmt.dayMonYear.format(new Date(m.edited_at)) + ', ' + state.fmt.timeSec.format(new Date(m.edited_at)).replace(/\./g, ':'),
    }, el('span', { class: 'edited-lbl' }, 'diedit'),
       msgTime(m.edited_at), statusTick(m));

    const editBubble = makeBubble(m, m.body, [editTimeEl], false, null, [], null, null, null, null);

    const stack = el('div', { class: 'msg-stack' }, origBubble, editBubble);
    return buildMsgRow([m], first, stack, { 'data-id': m.id });
  }

  let timeEls = [];
  if (deleted && m.deleted_at) {
    const origFull = state.fmt.dayMonYear.format(new Date(m.sent_at)) + ', ' + state.fmt.timeSec.format(new Date(m.sent_at)).replace(/\./g, ':');
    const delFull = state.fmt.dayMonYear.format(new Date(m.deleted_at)) + ', ' + state.fmt.timeSec.format(new Date(m.deleted_at)).replace(/\./g, ':');
    timeEls = [
      el('span', { class: 'time', title: origFull },
        el('span', { class: 'original-lbl' }, 'original'),
        msgTime(m.sent_at), statusTick(m)),
      el('span', { class: 'time', title: delFull },
        el('span', { class: 'deleted-lbl' }, 'dihapus'),
        msgTime(m.deleted_at)),
    ];
  } else {
    timeEls = [
      el('span', {
        class: 'time',
        title: state.fmt.dayMonYear.format(new Date(m.sent_at)) + ', ' + state.fmt.timeSec.format(new Date(m.sent_at)).replace(/\./g, ':'),
      }, m.edited_at ? el('span', { class: 'edited-lbl' }, 'diedit') : null,
         msgTime(m.edited_at || m.sent_at), statusTick(m)),
    ];
  }

  const visual = media && m.media.status === 'ok' && (m.media.kind === 'image' || m.media.kind === 'video') && !m.body && !quote && !deleted;
  const bubble = el('div', {
    class: 'msg ' + (m.from_me ? 'out' : 'in') + (m.ctx ? ' ctx' : '') + (isUnreadMsg(m) ? ' unread' : '') + (deleted ? ' deleted' : '') + (media ? ' has-media' : '') + (visual ? ' media-only' : '') + (hasTicket ? ' has-ticket' : '') + (hasEnd ? ' end-msg' : ''),
    oncontextmenu: (e) => {
      if (isNOC() || state.selectMode || e.target.closest('a, video, audio')) return;
      e.preventDefault();
      openMsgMenu(e.clientX, e.clientY, m);
    },
  },
    bubbleActions(m),
    whoEl,
    tks.length ? el('div', { class: 'msg-tickets' }, tks) : null,
    quote,
    media,
    contact,
    label ? el('span', { class: 'kind' }, '[' + label.toLowerCase() + ']') : null,
    !contact && m.body ? el('span', { class: 'body' }, renderBodyText(m.body, hl, m.mentions)) : null,
    reactionsNode(m),
    ...timeEls,
  );
  return buildMsgRow([m], first, bubble, { 'data-id': m.id });
}

function renderAlbum(items, first) {
  const m0 = items[0];
  const hl = state.msgHighlight;
  const quote = quoteNode(m0, hl);
  const { whoEl, tks, hasTicket, hasEnd, deleted, timeEls } = bubbleMeta(items, first);
  const cells = items.map((m) => {
    const media = mediaNode(m, stickIfPinned, hl);
    const label = TYPE_LABEL[m.type] || m.type;
    return el('div', { class: 'album-item', 'data-id': m.id },
      media || el('div', { class: 'media-ph' }, '[' + label.toLowerCase() + ']'));
  });
  const captions = [...new Set(items.map((m) => resolveMentionText((m.body || '').trim(), m.mentions)).filter(Boolean))];
  const captionText = captions.join('\n');
  const grid = el('div', { class: 'album-grid' + (items.length === 3 ? ' n3' : '') }, ...cells);
  const ctxOnly = items.every((m) => m.ctx);
  const bubble = el('div', {
    class: 'msg ' + (m0.from_me ? 'out' : 'in') + (ctxOnly ? ' ctx' : '') + (items.some(isUnreadMsg) ? ' unread' : '') + (deleted ? ' deleted' : '') + ' has-media has-album' + (!captionText && !quote && !deleted ? ' media-only' : '') + (hasTicket ? ' has-ticket' : '') + (hasEnd ? ' end-msg' : ''),
    oncontextmenu: (e) => {
      if (isNOC() || state.selectMode || e.target.closest('a, video, audio')) return;
      e.preventDefault();
      openMsgMenu(e.clientX, e.clientY, items);
    },
  },
    bubbleActions(items),
    whoEl,
    tks.length ? el('div', { class: 'msg-tickets' }, tks) : null,
    quote,
    grid,
    captionText ? el('span', { class: 'body' }, renderBodyText(captionText, hl, m0.mentions)) : null,
    reactionsNode(m0),
    ...timeEls,
  );
  return buildMsgRow(items, first, bubble, {
    'data-album-id': m0.album_id,
    'data-ids': items.map((m) => m.id).join(','),
  });
}

function renderMsgNodes(msgs, startIdx = 0, lastDay = '') {
  const nodes = [];
  for (let i = startIdx; i < msgs.length;) {
    const [gs, ge] = groupBoundsAt(msgs, i);
    const firstMsg = msgs[gs];
    const d = dayKey(firstMsg.sent_at);
    if (d !== lastDay) {
      lastDay = d;
      nodes.push(el('div', { class: 'day' }, state.fmt.long.format(new Date(firstMsg.sent_at))));
    }
    const first = isFirst(gs);
    const items = msgs.slice(gs, ge + 1);
    nodes.push(items.length >= 2 ? renderAlbum(items, first) : renderMsg(firstMsg, first));
    i = ge + 1;
  }
  return nodes;
}

function syncSelectBar() {
  const n = state.selectedMsgs.size;
  $('#select-count').textContent = n + ' pesan dipilih';
  $('#select-ticket').disabled = n === 0;
}

function toggleSelectMsg(input, row, force) {
  const items = Array.isArray(input) ? input : [input];
  const want = typeof force === 'boolean' ? force : !items.every((x) => state.selectedMsgs.has(x.id));
  if (want) {
    const added = items.filter((x) => !state.selectedMsgs.has(x.id)).length;
    if (state.selectedMsgs.size + added > 50) {
      toast('Maksimal 50 pesan per tiket');
      const cb = row.querySelector('.msg-check');
      if (cb) cb.checked = false;
      return;
    }
    items.forEach((x) => state.selectedMsgs.set(x.id, x));
  } else {
    items.forEach((x) => state.selectedMsgs.delete(x.id));
  }
  row.classList.toggle('selected', want);
  const cb = row.querySelector('.msg-check');
  if (cb) cb.checked = want;
  syncSelectBar();
}

function setSelectMode(on) {
  state.selectMode = !!on;
  if (!on) state.selectedMsgs.clear();
  $('#chat').classList.toggle('select-mode', state.selectMode);
  $('#select-btn').classList.toggle('on', state.selectMode);
  $('#select-bar').hidden = !state.selectMode;
  $('#composer').hidden = state.selectMode;
  if (state.selectMode) $('#attach-bar').hidden = true;
  else if (state.attach) $('#attach-bar').hidden = false;
  syncSelectBar();
  document.querySelectorAll('#messages .row-msg').forEach((row) => {
    const ids = rowMsgIds(row);
    const checked = ids.length > 0 && ids.every((id) => state.selectedMsgs.has(id));
    const cb = row.querySelector('.msg-check');
    if (state.selectMode) {
      if (!cb) row.prepend(el('input', { type: 'checkbox', class: 'msg-check', 'aria-label': 'Pilih pesan', checked }));
      else cb.checked = checked;
      row.classList.toggle('selected', checked);
    } else {
      if (cb) cb.remove();
      row.classList.remove('selected');
    }
  });
}

$('#select-btn').addEventListener('click', () => {
  if (!state.cur) return;
  setSelectMode(!state.selectMode);
});
$('#select-cancel').addEventListener('click', () => setSelectMode(false));
$('#select-ticket').addEventListener('click', () => {
  if (!state.selectedMsgs.size) return;
  const msgs = state.msgs.filter((m) => state.selectedMsgs.has(m.id));
  if (msgs.length) openTicketDialog(msgs);
});

function isFirst(i) {
  const m = state.msgs[i], p = state.msgs[i - 1];
  if (!p) return true;
  if (dayKey(p.sent_at) !== dayKey(m.sent_at)) return true;
  return p.from_me !== m.from_me || (p.sender_jid || '') !== (m.sender_jid || '') || (p.agent_name || '') !== (m.agent_name || '');
}

function renderMessages({ stick = false, keepScroll = false, scrollTop = false } = {}) {
  const box = $('#messages');
  const prevHeight = box.scrollHeight, prevTop = box.scrollTop;
  const nodes = [];

  const showOlder = state.hasMore || (filterActive() && state.ctxMore);
  if (showOlder && state.msgs.length) {
    nodes.push(el('button', { class: 'older', type: 'button', onclick: loadOlder },
      state.hasMore ? 'Muat pesan sebelumnya' : 'Tampilkan konteks sebelum filter'));
  }

  nodes.push(...renderMsgNodes(state.msgs, 0, ''));
  if (state.hasNewer && state.msgs.length) {
    nodes.push(el('button', { class: 'older', type: 'button', onclick: () => loadNewer() }, 'Muat pesan lebih baru'));
  }
  if (!state.msgs.length) {
    nodes.push(el('div', { class: 'none' }, filterActive() ? 'Tidak ada pesan pada rentang tanggal ini.' : 'Belum ada pesan.'));
  }
  box.replaceChildren(...nodes);

  if (stick) {
    scrollToBottom();
  } else {
    if (scrollTop) box.scrollTop = 0;
    else if (keepScroll) box.scrollTop = prevTop + (box.scrollHeight - prevHeight);
    syncBottomPin(box);
  }
}

// Perbarui satu pesan (mis. media selesai diunduh) tanpa merender ulang seluruh daftar.
async function patchMessage(id) {
  const i = state.msgs.findIndex((m) => m.id === id);
  if (i < 0) return;
  try {
    const fresh = await api('/api/messages/' + id);
    const j = state.msgs.findIndex((m) => m.id === id);
    if (j < 0) return;
    fresh.ctx = state.msgs[j].ctx;
    state.msgs[j] = fresh;
    const old = findMsgRow(id);
    if (old) {
      const [gs, ge] = groupBoundsAt(state.msgs, j);
      const items = state.msgs.slice(gs, ge + 1);
      const first = isFirst(gs);
      old.replaceWith(items.length >= 2 ? renderAlbum(items, first) : renderMsg(items[0], first));
      stickIfPinned();
    }
  } catch { /* abaikan */ }
}

// ---------- tiket ----------
const STATUS_LABEL = { open: 'Open', in_progress: 'Diproses', resolved: 'Selesai', closed: 'Ditutup' };
const PRIORITY_LABEL = { low: 'Rendah', normal: 'Normal', high: 'Tinggi', urgent: 'Mendesak' };
const statusBadge = (s) => el('span', { class: 'badge s-' + s }, STATUS_LABEL[s] || s);
const prioBadge = (p) => (p && p !== 'normal' ? el('span', { class: 'badge p-' + p }, PRIORITY_LABEL[p] || p) : null);

function msgSummary(m) {
  const label = TYPE_LABEL[m.type];
  const txt = resolveMentionText(m.body, m.mentions);
  return (txt || (label ? '[' + label + ']' : '')).replace(/\s+/g, ' ').trim();
}

async function loadCategories() {
  if (isPersonal() || state.categories.length) return;
  try { state.categories = (await api('/api/ticket-categories')).categories; } catch { /* abaikan */ }
}

let ticketsTimer = null;
function loadTicketsSoon() { clearTimeout(ticketsTimer); ticketsTimer = setTimeout(loadTickets, 250); }

async function loadTickets() {
  const prio = $('#ticket-prio').value;
  const mine = $('#ticket-mine').value;
  const p = new URLSearchParams({ status: $('#ticket-status').value, q: $('#search').value.trim() });
  if (prio) p.set('priority', prio);
  if (mine === 'mine') p.set('mine', '1');
  const ul = $('#ticket-list');
  if (!ul.children.length) ul.replaceChildren(el('li', { class: 'empty-row' }, 'Memuat…'));
  try {
    const data = await api('/api/tickets?' + p);
    const list = data.tickets;
    ul.replaceChildren(...list.map((t) =>
      el('li', { class: state.tk && state.tk.id === t.id ? 'active' : '', 'data-id': t.id, onclick: () => openTicket(t.id) },
        avatar(t.chat_jid, t.chat_name, t.chat_type),
        el('div', { class: 'row-body' },
          el('div', { class: 'row-top' },
            el('div', { class: 'ci-name' }, el('span', { class: 'tk-num' }, t.number), ' ', t.title, t.unread > 0 ? el('span', { class: 'dot', title: 'Chat privat belum dibaca' }, t.unread) : null),
            el('div', { class: 'ci-time' }, chatTime(t.updated_at))),
          el('div', { class: 'ci-prev' }, t.chat_name || (t.chat_type === 'group' ? 'Grup' : '+' + jidNumber(t.chat_jid))),
          el('div', { class: 'tk-line' }, statusBadge(t.status), prioBadge(t.priority),
            t.category ? el('span', { class: 'badge' }, t.category) : null,
            el('span', { class: 'badge' }, t.message_count + ' pesan'))))));
    if (!list.length) ul.append(el('li', { class: 'empty-row' }, 'Tidak ada tiket'));
  } catch (err) { toast(err.message); }
}
['#ticket-status', '#ticket-prio', '#ticket-mine'].forEach((s) => $(s).addEventListener('change', loadTickets));

// dialog: buat tiket baru atau tautkan ke tiket yang sudah ada
const tdlg = { msgs: [], mode: 'new' };

function setTdlgMode(mode) {
  tdlg.mode = mode;
  document.querySelectorAll('#tdlg-mode button').forEach((b) => b.classList.toggle('on', b.dataset.mode === mode));
  $('#tdlg-new').hidden = mode !== 'new';
  $('#tdlg-link').hidden = mode !== 'link';
  $('#tdlg-ok').textContent = mode === 'new' ? 'Buat tiket' : 'Tautkan';
  $('#tdlg-error').textContent = '';
}
document.querySelectorAll('#tdlg-mode button').forEach((b) => b.addEventListener('click', () => setTdlgMode(b.dataset.mode)));
$('#tdlg-cancel').addEventListener('click', () => $('#tdlg').close());

async function openTicketDialog(input) {
  if (!state.cur) return;
  const msgs = Array.isArray(input) ? input : [input];
  if (!msgs.length) return;
  tdlg.msgs = msgs;
  await loadCategories();
  const cat = $('#t-category');
  cat.replaceChildren(el('option', { value: '' }, '(tanpa kategori)'),
    ...state.categories.map((c) => el('option', { value: c.id }, c.name)));
  const firstSum = msgSummary(msgs[0]) || '(pesan tanpa teks)';
  $('#tdlg-quote').textContent = msgs.length === 1
    ? firstSum
    : `${msgs.length} pesan dipilih:\n` + msgs.map((m) => '• ' + (msgSummary(m) || '(pesan tanpa teks)')).join('\n');
  $('#t-title').value = firstSum.slice(0, 80);
  $('#t-priority').value = 'normal';
  $('#t-desc').value = '';
  setTdlgMode('new');
  const svcs = (state.cur.services || []).filter((x) => x.active);
  $('#t-svc-wrap').hidden = false;
  $('#t-services').replaceChildren(...(svcs.length
    ? svcs.map((x) => el('label', {}, el('input', { type: 'checkbox', value: x.id, checked: svcs.length === 1 }), svcLabel(x)))
    : [el('span', { class: 'hint' }, 'Chat ini belum ditautkan ke layanan.')]));
  // tiket aktif di chat ini untuk mode "tautkan"
  const sel = $('#t-existing');
  sel.replaceChildren();
  try {
    const data = await api('/api/tickets?status=active&chat_id=' + state.cur.id);
    const open = data.tickets.filter((tk) => !msgs.every((m) => (m.tickets || []).some((t) => t.id === tk.id)));
    sel.replaceChildren(...open.map((t) => el('option', { value: t.id }, t.number + ' · ' + t.title)));
    $('#t-existing-empty').hidden = open.length > 0;
  } catch { $('#t-existing-empty').hidden = false; }
  $('#tdlg').showModal();
  $('#t-title').focus();
  $('#t-title').select();
}

$('#tform').addEventListener('submit', async (e) => {
  e.preventDefault();
  const msgs = tdlg.msgs;
  if (!msgs.length || !state.cur) return;
  const ids = msgs.map((m) => m.id);
  const btn = $('#tdlg-ok');
  btn.disabled = true;
  $('#tdlg-error').textContent = '';
  try {
    let t;
    if (tdlg.mode === 'new') {
      const title = $('#t-title').value.trim();
      if (!title) { $('#tdlg-error').textContent = 'Judul wajib diisi'; return; }
      t = await api('/api/tickets', { method: 'POST', body: {
        chat_id: state.cur.id, title, description: $('#t-desc').value.trim(),
        priority: $('#t-priority').value,
        category_id: $('#t-category').value ? Number($('#t-category').value) : null,
        message_ids: ids,
        service_ids: [...document.querySelectorAll('#t-services input:checked')].map((i) => Number(i.value)) } });
      toast('Tiket ' + t.number + ' dibuat');
    } else {
      const id = Number($('#t-existing').value);
      if (!id) { $('#tdlg-error').textContent = 'Pilih tiket'; return; }
      t = await api(`/api/tickets/${id}/messages`, { method: 'POST', body: { message_ids: ids } });
      toast(ids.length + ' pesan ditautkan ke ' + t.number);
    }
    $('#tdlg').close();
    setSelectMode(false);
    ids.forEach((id) => patchMessage(id));
    if (state.tab === 'tickets') loadTickets();
  } catch (err) { $('#tdlg-error').textContent = err.message; } finally { btn.disabled = false; }
});

// ---------- panel tiket: Detail | Riwayat | Chat privat ----------
const isNOC = () => !!(state.me && state.me.role === 'noc');
const isAdmin = () => !!(state.me && state.me.role === 'admin');
STATUS_LABEL.escalated = 'Eskalasi NOC';
const ACTION_STYLE = { escalated: 'esc', in_progress: 'go' };

function actionLabel(from, to) {
  if (to === 'in_progress') return from === 'open' ? 'Tangani tiket' : from === 'escalated' ? 'Kembali ke helpdesk' : 'Buka ulang';
  return { escalated: 'Eskalasi ke NOC', resolved: 'Tandai selesai', closed: 'Tutup tiket' }[to] || to;
}

async function loadAgents() {
  if (isNOC() || state.agents) return;
  try { state.agents = (await api('/api/agents')).agents; } catch { state.agents = []; }
}

async function openTicket(id, opts = {}) {
  try {
    await Promise.all([loadCategories(), loadAgents()]);
    const d = await api('/api/tickets/' + id);
    if (isNOC()) {
      const sameTicket = state.roTicket && state.roTicket.id === d.id;
      const endChanged = sameTicket && state.roTicket.end_message_id !== d.end_message_id;
      state.roTicket = d;
      const c = { id: d.chat_id, jid: d.chat_jid, type: d.chat_type, name: d.chat_name };
      state.cur = c;
      state.newMsgs = 0;
      $('#chat').hidden = false;
      $('#empty').hidden = true;
      $('#report').hidden = true;
      $('#services-page').hidden = true;
      $('#settings-view').hidden = true;
      $('#app').classList.add('show-chat');
      $('#chat-title').textContent = chatTitle(c);
      $('#chat-sub').textContent = `${d.number} · ` + (c.type === 'group' ? 'Grup' : '+' + jidNumber(c.jid));
      if (!sameTicket) {
        closeMsgSearch(false);
        state.msgs = [];
        $('#head-avatar').replaceWith(Object.assign(avatar(c.jid, c.name, c.type), { id: 'head-avatar' }));
      }
      updateROBanner(d);
      if (!sameTicket || endChanged) loadMessages();
    } else if (!state.cur || state.cur.id !== d.chat_id) {
      if (!(await ensureChat(d))) return;
    }
    if (opts.tab) state.tkTab = opts.tab;
    else if (!state.tk || state.tk.id !== id) state.tkTab = 'detail';
    state.tk = d;
    const panel = $('#info');
    panel.classList.toggle('full', !state.cur);
    panel.hidden = false;
    if (!state.cur) $('#app').classList.add('show-chat');
    renderTicketPanel();
    if (state.tab === 'tickets') markTicketRow();
  } catch (err) { toast(err.message); }
}

function closeDeletedTicketPanel(id) {
  if (state.tk && state.tk.id === id) {
    state.tk = null;
    $('#info').hidden = true;
    if ($('#info').classList.contains('full')) $('#app').classList.remove('show-chat');
  }
  if (state.roTicket && state.roTicket.id === id) {
    state.roTicket = null;
    state.cur = null;
    $('#chat').hidden = true;
    $('#ro-banner').hidden = true;
  }
  if (state.tab === 'tickets') markTicketRow();
}

async function deleteTicket(d) {
  if (!d || !confirm(`Hapus permanen tiket ${d.number} ("${d.title}")?\nRiwayat, catatan, dan tautan tiket pada pesan akan ikut dihapus.`)) return;
  try {
    await api('/api/tickets/' + d.id, { method: 'DELETE' });
    const msgIds = (d.messages || []).map((m) => m.id);
    if (d.end_message_id && !msgIds.includes(d.end_message_id)) msgIds.push(d.end_message_id);
    closeDeletedTicketPanel(d.id);
    msgIds.forEach((id) => patchMessage(id));
    if (state.tab === 'tickets') loadTickets();
    loadTicketDot();
    toast('Tiket ' + d.number + ' dihapus');
  } catch (err) { toast(err.message); }
}

async function refreshTicket() {
  if (!state.tk) return;
  const id = state.tk.id;
  try {
    const d = await api('/api/tickets/' + id);
    if (!state.tk || state.tk.id !== id) return;
    const prevEnd = state.roTicket ? state.roTicket.end_message_id : null;
    state.tk = d;
    if (isNOC() && state.roTicket && state.roTicket.id === id) {
      state.roTicket = d;
      updateROBanner(d);
      if (prevEnd !== d.end_message_id) loadMessages();
    }
    renderTicketPanel();
    if (state.tab === 'tickets') loadTickets();
    loadTicketDot();
  } catch (err) {
    if (err && err.status === 404) {
      closeDeletedTicketPanel(id);
      if (state.tab === 'tickets') loadTickets();
      loadTicketDot();
      toast('Tiket telah dihapus');
      return;
    }
    toast(err.message);
  }
}

function markTicketRow() {
  document.querySelectorAll('#ticket-list li').forEach((li) => li.classList.toggle('active', Number(li.dataset.id) === (state.tk && state.tk.id)));
}

function renderTicketPanel() {
  const d = state.tk;
  if (!d) return;
  $('#info-title').textContent = d.number;
  const tab = (key, label, n) => el('button', { type: 'button', class: state.tkTab === key ? 'on' : '',
    onclick: () => { state.tkTab = key; renderTicketPanel(); } },
    label, n > 0 ? el('span', { class: 'dot' }, n) : null);
  const body = el('div', { class: 'tab-body' });
  $('#info-body').replaceChildren(
    el('div', { class: 'tabs' }, tab('detail', 'Detail'), tab('events', 'Riwayat'), tab('thread', 'Chat privat', d.unread)), body);
  if (state.tkTab === 'events') renderEvents(body);
  else if (state.tkTab === 'thread') renderThread(body);
  else renderDetail(body);
}

async function ticketCall(path, method, body) {
  try {
    await api('/api/tickets/' + state.tk.id + path, { method, body: body || {} });
    await refreshTicket();
    patchTicketMsgs(state.tk);
    return true;
  } catch (err) { toast(err.message); await refreshTicket(); return false; }
}

function renderDetail(box) {
  const d = state.tk, ro = isNOC();
  const sel = (opts, val, onch) => el('select', { disabled: ro, onchange: (e) => onch(e.target.value) },
    ...opts.map(([v, l]) => el('option', { value: v, selected: String(v) === String(val ?? '') }, l)));
  const title = el('input', { class: 't-title', value: d.title, maxlength: '200', disabled: ro,
    onchange: (e) => { const v = e.target.value.trim(); if (v && v !== d.title) ticketCall('', 'PATCH', { title: v }); else e.target.value = d.title; } });
  const msgs = (d.messages || []).map((m) => {
    const md = mediaNode(m, null);
    return el('div', { class: 'tk-msg' },
      el('div', { class: 'meta' }, state.fmt.short.format(new Date(m.sent_at)) + ' ' + clock(m.sent_at) + ' · ' +
        (m.from_me ? (m.agent_name || 'Kami') : (m.sender_name || (m.sender_jid ? '+' + jidNumber(m.sender_jid) : 'Anggota')))),
      m.body ? m.body : (!md ? (msgSummary(m) || '(tanpa teks)') : null),
      md);
  });

  const nodes = [el('div', { class: 'tk-line' }, statusBadge(d.status), prioBadge(d.priority))];

  if (!ro && d.next_statuses && d.next_statuses.length) {
    nodes.push(el('div', { class: 'actions' }, ...d.next_statuses.map((to) =>
      el('button', { type: 'button', class: ACTION_STYLE[to] || '', onclick: () => {
        if (to === 'escalated') openEscalate();
        else if ((to === 'resolved' || to === 'closed') && d.escalated_at && !d.end_message_id) openCloseDialog(d, to);
        else ticketCall('/status', 'POST', { status: to });
      } },
        actionLabel(d.status, to)))));
  }
  if (d.escalated_at) {
    nodes.push(el('div', { class: 'hint' }, 'Terakhir dieskalasi ke NOC: ' + state.fmt.short.format(new Date(d.escalated_at)) + ' ' + clock(d.escalated_at)));
    nodes.push(el('div', {},
      el('div', { class: 'sec-title' }, 'Batas chat NOC'),
      d.end_message_id
        ? el('div', {}, el('button', { type: 'button', class: 'link-btn', onclick: async () => {
            if (!isNOC() && (!state.cur || state.cur.id !== d.chat_id)) { if (!(await ensureChat(d))) return; }
            if (!isNOC()) $('#info').hidden = true;
            await revealMessage(d.end_message_id);
          } }, `Berakhir pada pesan #${d.end_message_id} (lihat di chat)`))
        : el('div', { class: 'hint' }, 'Masih terbuka (NOC dapat memantau pesan baru)'),
      ro ? null : el('div', {}, el('button', { type: 'button', class: 'link-btn', onclick: () => openCloseDialog(d, '') },
        d.end_message_id ? 'Ubah batas akhir chat' : 'Tandai akhir chat'))));
  }

  nodes.push(el('label', {}, 'Judul', title));
  nodes.push(el('div', { class: 'grid2' },
    el('label', {}, 'Prioritas', sel(Object.entries(PRIORITY_LABEL), d.priority, (v) => ticketCall('', 'PATCH', { priority: v }))),
    el('label', {}, 'Kategori', sel([['0', '(tanpa kategori)'], ...state.categories.map((c) => [c.id, c.name])], d.category_id || 0,
      (v) => ticketCall('', 'PATCH', { category_id: Number(v) })))));

  // penanggung jawab + kolaborator
  const agents = state.agents || [];
  if (ro) {
    nodes.push(el('div', {}, el('div', { class: 'sec-title' }, 'Penanggung jawab'),
      d.assignee_name || '(belum ada)',
      (d.collaborators || []).length ? el('div', { class: 'hint' }, 'Kolaborator: ' + (d.collaborators || []).map((c) => c.name).join(', ')) : null));
  } else {
    nodes.push(el('label', {}, 'Penanggung jawab',
      sel([['0', '(belum ada)'], ...agents.map((a) => [a.id, a.name])], d.assignee_id || 0,
        (v) => ticketCall('/assign', 'POST', { assignee_id: Number(v) || null }))));
    const have = new Set((d.collaborators || []).map((c) => c.id));
    const addable = agents.filter((a) => !have.has(a.id) && a.id !== d.assignee_id);
    nodes.push(el('div', {}, el('div', { class: 'sec-title' }, 'Kolaborator'),
      el('div', { class: 'collabs' },
        ...(d.collaborators || []).map((c) => el('span', { class: 'collab' }, c.name,
          el('button', { type: 'button', 'aria-label': 'Hapus ' + c.name, onclick: () => ticketCall('/collaborators/' + c.id, 'DELETE') }, '×'))),
        addable.length ? el('select', { 'aria-label': 'Tambah kolaborator',
          onchange: (e) => { if (e.target.value) ticketCall('/collaborators', 'POST', { agent_id: Number(e.target.value) }); } },
          el('option', { value: '' }, '+ tambah'), ...addable.map((a) => el('option', { value: a.id }, a.name))) : null)));
  }

  nodes.push(el('div', {}, el('div', { class: 'sec-title' }, 'Layanan'),
    ...(d.services || []).map((x) => svcCard(x, ro ? null : () => ticketCall('/services/' + x.id, 'DELETE'))),
    !(d.services || []).length ? el('div', { class: 'hint' }, 'Belum ada layanan pada tiket ini.') : null,
    ro ? null : el('button', { type: 'button', class: 'link-btn', onclick: () => openLinker({
      title: 'Tambah layanan ke ' + d.number, chosen: () => new Set((state.tk.services || []).map((x) => x.id)),
      pick: (x) => ticketCall('/services', 'POST', { service_id: x.id }) }) }, '+ Tambah layanan')));

  if (d.description) nodes.push(el('div', {}, el('div', { class: 'sec-title' }, 'Catatan'), el('div', { class: 'desc' }, d.description)));
  nodes.push(el('div', { class: 'sec-title' }, 'Chat: ' + (d.chat_name || jidNumber(d.chat_jid)) + ' · dibuat oleh ' + (d.created_by_name || '-') +
    ' · ' + state.fmt.short.format(new Date(d.created_at))));
  nodes.push(el('div', {}, el('div', { class: 'sec-title' }, (d.messages || []).length + ' pesan terkait'), ...msgs));
  const foot = [];
  if (!ro) foot.push(el('button', { class: 'primary', type: 'button', onclick: () => gotoTicketChat(d) }, 'Buka di chat'));
  if (isAdmin()) foot.push(el('button', { class: 'danger', type: 'button', onclick: () => deleteTicket(d) }, 'Hapus tiket'));
  if (foot.length) nodes.push(el('div', { class: 'tk-foot' }, ...foot));
  box.append(el('div', { class: 'tk-detail' }, ...nodes));
}

// ---- riwayat ----
function eventText(e) {
  let x = {};
  try { x = typeof e.data === 'string' ? JSON.parse(e.data) : (e.data || {}); } catch { /* abaikan */ }
  const st = (k) => STATUS_LABEL[k] || k;
  switch (e.kind) {
    case 'created': return ['membuat tiket', ''];
    case 'status': return [`mengubah status ${st(x.from)} → ${st(x.to)}`, x.note || ''];
    case 'escalated': return ['mengeskalasi ke NOC', x.note || ''];
    case 'assigned': return [x.to ? `menetapkan penanggung jawab: ${x.to_name || '#' + x.to}` + (x.from ? ` (sebelumnya ${x.from_name || '#' + x.from})` : '') : 'mengosongkan penanggung jawab', ''];
    case 'collaborator_added': return [`menambah kolaborator: ${x.agent_name || '#' + x.agent}`, ''];
    case 'collaborator_removed': return [`menghapus kolaborator: ${x.agent_name || '#' + x.agent}`, ''];
    case 'service_added': return [`menautkan layanan ${x.code || '#' + x.service}${x.customer ? ' (' + x.customer + ')' : ''}`, ''];
    case 'service_removed': return [`melepas layanan ${x.code || '#' + x.service}${x.customer ? ' (' + x.customer + ')' : ''}`, ''];
    case 'end_message': return [x.to ? 'menandai batas akhir chat NOC' : 'membuka kembali pantauan chat NOC', ''];
    case 'messages_linked': return [`menautkan ${x.messages || 1} pesan`, ''];
    case 'updated': {
      const parts = [];
      if (x.title) parts.push(`judul "${x.title.from}" → "${x.title.to}"`);
      if (x.priority) parts.push(`prioritas ${PRIORITY_LABEL[x.priority.from] || x.priority.from} → ${PRIORITY_LABEL[x.priority.to] || x.priority.to}`);
      if (x.category) parts.push('kategori diubah');
      return ['mengubah ' + parts.join(', '), ''];
    }
    default: return [e.kind, ''];
  }
}

async function renderEvents(box) {
  box.append(el('p', { class: 'hint', style: 'padding:16px' }, 'Memuat…'));
  const id = state.tk.id;
  try {
    const data = await api(`/api/tickets/${id}/events`);
    if (!state.tk || state.tk.id !== id || state.tkTab !== 'events') return;
    box.replaceChildren(el('ul', { class: 'events' }, ...data.events.map((e) => {
      const [text, note] = eventText(e);
      return el('li', { class: e.kind === 'escalated' ? 'esc' : '' },
        el('div', {}, el('strong', {}, e.agent_name || 'Sistem'), ' ' + text),
        el('div', { class: 'meta' }, state.fmt.short.format(new Date(e.created_at)) + ' ' + clock(e.created_at)),
        note ? el('div', { class: 'note' }, note) : null);
    })));
  } catch (err) { box.replaceChildren(el('p', { class: 'error', style: 'padding:16px' }, err.message)); }
}

// ---- chat privat (helpdesk <-> NOC), tidak pernah dikirim ke WhatsApp ----
function threadBubble(m) {
  const mine = state.me && m.agent_id === state.me.id;
  return el('div', { class: 't-msg' + (mine ? ' mine' : ''), 'data-id': m.id },
    mine ? null : el('div', { class: 'who' }, m.agent_name, m.agent_role === 'noc' ? el('span', { class: 'badge' }, 'NOC') : null),
    m.body, el('span', { class: 'time' }, msgTime(m.created_at)));
}

async function renderThread(box) {
  const id = state.tk.id;
  state.threadLast = 0;
  const list = el('div', { class: 'thread', id: 'thread-list' });
  box.append(list);
  try {
    const data = await api(`/api/tickets/${id}/thread`);
    if (!state.tk || state.tk.id !== id || state.tkTab !== 'thread') return;
    list.replaceChildren(...data.messages.map(threadBubble));
    state.threadLast = data.messages.length ? data.messages[data.messages.length - 1].id : 0;
    list.scrollTop = list.scrollHeight;
    if (!data.enabled) {
      list.replaceChildren(el('div', { class: 'thread-note' }, 'Chat privat aktif setelah tiket dieskalasi ke NOC.'));
      return;
    }
    if (!data.messages.length) list.append(el('div', { class: 'thread-note' }, 'Belum ada percakapan.'));
    markThreadRead();
    const ta = el('textarea', { rows: '1', placeholder: 'Pesan privat (tidak dikirim ke pelanggan)', maxlength: '4000' });
    const form = el('form', { class: 'thread-form' }, ta,
      el('button', { class: 'icon-btn send', type: 'submit', 'aria-label': 'Kirim' }, icon('send')));
    ta.addEventListener('keydown', (e) => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); form.requestSubmit(); } });
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      const body = ta.value.trim();
      if (!body) return;
      ta.disabled = true;
      try {
        await api(`/api/tickets/${id}/thread`, { method: 'POST', body: { body } });
        ta.value = '';
        await appendThread();
      } catch (err) { toast(err.message); } finally { ta.disabled = false; ta.focus(); }
    });
    box.append(form);
  } catch (err) { list.replaceChildren(el('p', { class: 'error', style: 'padding:16px' }, err.message)); }
}

async function appendThread() {
  const list = $('#thread-list');
  if (!state.tk || state.tkTab !== 'thread' || !list) return;
  const id = state.tk.id;
  try {
    const data = await api(`/api/tickets/${id}/thread?after=${state.threadLast}`);
    if (!state.tk || state.tk.id !== id || !data.messages.length) return;
    const stick = list.scrollHeight - list.scrollTop - list.clientHeight < 120;
    list.querySelectorAll('.thread-note').forEach((n) => n.remove());
    data.messages.forEach((m) => { if (!list.querySelector(`[data-id="${m.id}"]`)) list.append(threadBubble(m)); });
    state.threadLast = data.messages[data.messages.length - 1].id;
    if (stick) list.scrollTop = list.scrollHeight;
    markThreadRead();
  } catch { /* abaikan */ }
}

async function markThreadRead() {
  if (!state.tk) return;
  const id = state.tk.id;
  try {
    await api(`/api/tickets/${id}/thread/read`, { method: 'POST', body: {} });
    if (state.tk && state.tk.id === id && state.tk.unread) {
      state.tk.unread = 0;
      const b = $('.tabs button:nth-child(3) .dot');
      if (b) b.remove();
    }
    loadTicketDot();
    if (state.tab === 'tickets') loadTicketsSoon();
  } catch { /* abaikan */ }
}

// ---- eskalasi ----
function openEscalate() {
  $('#e-note').value = '';
  $('#e-error').textContent = '';
  $('#edlg').showModal();
  $('#e-note').focus();
}
$('#e-cancel').addEventListener('click', () => $('#edlg').close());
$('#eform').addEventListener('submit', async (e) => {
  e.preventDefault();
  const note = $('#e-note').value.trim();
  if (note.length < 5) { $('#e-error').textContent = 'Tulis pengecekan dasar yang sudah dilakukan (min. 5 karakter).'; return; }
  const btn = $('#e-ok');
  btn.disabled = true;
  try {
    await api(`/api/tickets/${state.tk.id}/status`, { method: 'POST', body: { status: 'escalated', note } });
    $('#edlg').close();
    state.tkTab = 'thread';
    toast('Tiket dieskalasi ke NOC');
    await refreshTicket();
    patchTicketMsgs(state.tk);
  } catch (err) { $('#e-error').textContent = err.message; } finally { btn.disabled = false; }
});

// ---- tandai akhir chat tiket (untuk observer NOC) ----
const cdlg = { ticket: null, to: '' };
async function openCloseDialog(d, to) {
  cdlg.ticket = d;
  cdlg.to = to;
  $('#cdlg-title').textContent = to === 'resolved' ? 'Tandai selesai & akhir chat'
    : to === 'closed' ? 'Tutup tiket & tandai akhir chat'
    : 'Tandai akhir chat NOC';
  $('#cdlg-note').value = '';
  $('#cdlg-note-wrap').hidden = !to;
  $('#cdlg-error').textContent = '';
  const list = $('#cdlg-list');
  list.replaceChildren(el('p', { class: 'hint', style: 'padding:12px' }, 'Memuat pesan…'));
  $('#cdlg').showModal();
  try {
    const page = await api(`/api/tickets/${d.id}/chat?limit=200`);
    const msgs = page.messages || [];
    if (!msgs.length) {
      list.replaceChildren(el('p', { class: 'hint', style: 'padding:12px' }, 'Tidak ada pesan ditemukan.'));
      return;
    }
    const defId = d.end_message_id || msgs[msgs.length - 1].id;
    list.replaceChildren(...msgs.map((m) => {
      const who = m.from_me ? (m.agent_name || 'Kami') : (m.sender_name || (m.sender_jid ? '+' + jidNumber(m.sender_jid) : 'Pelanggan'));
      return el('label', { class: 'cdlg-item' },
        el('input', { type: 'radio', name: 'cdlg-msg', value: m.id, checked: m.id === defId }),
        el('div', { class: 'cm-main' },
          el('div', { class: 'cm-meta' }, `${who} · ${msgTime(m.sent_at)}`),
          el('div', { class: 'cm-body' }, msgSummary(m) || '(tanpa teks)')));
    }));
    list.scrollTop = list.scrollHeight;
  } catch (err) {
    list.replaceChildren(el('p', { class: 'error', style: 'padding:12px' }, err.message));
  }
}
$('#cdlg-cancel').addEventListener('click', () => $('#cdlg').close());
$('#cform').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!cdlg.ticket) return;
  const picked = $('#cdlg-list input[name="cdlg-msg"]:checked');
  if (!picked) { $('#cdlg-error').textContent = 'Pilih salah satu pesan sebagai batas akhir chat.'; return; }
  const endID = Number(picked.value);
  const btn = $('#cdlg-ok');
  btn.disabled = true;
  $('#cdlg-error').textContent = '';
  try {
    if (cdlg.to) {
      await api(`/api/tickets/${cdlg.ticket.id}/status`, {
        method: 'POST',
        body: { status: cdlg.to, note: $('#cdlg-note').value.trim(), end_message_id: endID },
      });
      toast(cdlg.to === 'resolved' ? 'Tiket ditandai selesai' : 'Tiket ditutup');
    } else {
      await api(`/api/tickets/${cdlg.ticket.id}/end-message`, {
        method: 'POST',
        body: { end_message_id: endID },
      });
      toast('Batas akhir chat NOC disimpan');
    }
    const prevEnd = cdlg.ticket.end_message_id;
    $('#cdlg').close();
    await refreshTicket();
    patchTicketMsgs(state.tk, [prevEnd, endID]);
  } catch (err) { $('#cdlg-error').textContent = err.message; } finally { btn.disabled = false; }
});

// titik jumlah chat privat belum dibaca pada chip Tiket
let dotTimer = null;
function loadTicketDot() {
  if (isPersonal()) return;
  clearTimeout(dotTimer);
  dotTimer = setTimeout(async () => {
    try {
      const data = await api('/api/tickets?status=active&limit=500');
      const n = data.tickets.reduce((a, t) => a + (t.unread || 0), 0);
      const dot = $('#tk-dot');
      dot.textContent = n;
      dot.hidden = n === 0;
    } catch { /* abaikan */ }
  }, 300);
}

// segarkan lencana pada pesan yang sedang tampil setelah tiket berubah
function patchTicketMsgs(d, extraIds = []) {
  if (!d || !state.cur || state.cur.id !== d.chat_id) return;
  const ids = new Set((d.messages || []).map((m) => m.id));
  if (d.end_message_id) ids.add(d.end_message_id);
  extraIds.filter(Boolean).forEach((id) => ids.add(id));
  state.msgs.filter((m) => (m.tickets || []).some((t) => t.id === d.id) || (m.end_tickets || []).some((t) => t.id === d.id))
    .forEach((m) => ids.add(m.id));
  ids.forEach((id) => patchMessage(id));
}

async function ensureChat(d) {
  let chat = state.chats.find((c) => c.id === d.chat_id);
  if (!chat) {
    const data = await api('/api/chats?limit=5&q=' + encodeURIComponent(jidNumber(d.chat_jid)));
    chat = data.chats.find((c) => c.id === d.chat_id);
  }
  if (!chat) { toast('Chat tidak ditemukan'); return false; }
  openChat(chat);
  await loadMessages();
  return true;
}

async function gotoTicketChat(d) {
  try {
    if (!state.cur || state.cur.id !== d.chat_id) { if (!(await ensureChat(d))) return; }
    $('#info').hidden = true;
    if (d.messages[0]) await revealMessage(d.messages[0].id);
  } catch (err) { toast(err.message); }
}

// pastikan pesan tampil di daftar (muat jendela sekitar pesan dari server bila perlu) lalu sorot
async function revealMessage(id) {
  let row = findMsgRow(id);
  if (!row && state.cur) {
    const chat = state.cur;
    const roID = state.roTicket ? state.roTicket.id : 0;
    const p = new URLSearchParams({ around_id: String(id), limit: '100' });
    if (!state.roTicket) rangeParams(p);
    try {
      const data = await api(chatMessagesEndpoint() + p);
      if (!state.cur || state.cur.id !== chat.id || (state.roTicket ? state.roTicket.id : 0) !== roID) return;
      if ((data.messages || []).some((m) => m.id === id)) {
        advanceWAReadID(data.wa_read_id);
        state.msgs = data.messages;
        state.hasMore = !!data.has_more;
        state.hasNewer = !!data.has_newer;
        state.ctxMore = !state.roTicket && !data.has_more;
        renderMessages();
        row = findMsgRow(id);
      }
    } catch (err) { toast(err.message); return; }
  }
  if (!row) { toast('Pesan tidak berada dalam rentang filter atau tidak ditemukan'); return; }
  row.scrollIntoView({ block: 'center' });
  syncBottomPin();
  row.classList.add('flash');
  setTimeout(() => row.classList.remove('flash'), 1700);
}

// ---------- cari pesan dalam chat ----------
function renderMsgSearchResults() {
  const ms = state.msgSearch;
  const ul = $('#msg-search-results');
  const n = ms.hits.length;
  $('#msg-search-prev').disabled = n === 0 || ms.idx <= 0;
  $('#msg-search-next').disabled = n === 0 || ms.idx >= n - 1;
  if (!ms.q) {
    $('#msg-search-count').textContent = '';
    ul.hidden = true;
    ul.replaceChildren();
    return;
  }
  $('#msg-search-count').textContent = n ? `${ms.idx + 1} / ${n}` : '0 hasil';
  if (!n) {
    ul.hidden = false;
    ul.replaceChildren(el('li', { class: 'empty-row' }, 'Pesan tidak ditemukan.'));
    return;
  }
  ul.hidden = false;
  ul.replaceChildren(...[...ms.hits].reverse().map((m, revI) => {
    const idx = n - 1 - revI;
    const who = m.from_me ? (m.agent_name || 'Anda') : (m.sender_name || (m.sender_jid ? '+' + jidNumber(m.sender_jid) : 'Pelanggan'));
    return el('li', { class: idx === ms.idx ? 'active' : '', onclick: () => jumpMsgHit(idx) },
      el('div', { class: 'msr-top' },
        el('span', {}, who),
        el('span', {}, chatTime(m.sent_at))),
      el('div', { class: 'msr-body' }, highlightText(msgSnippet(m, ms.q), ms.q)));
  }));
}

async function jumpMsgHit(idx) {
  const ms = state.msgSearch;
  if (idx < 0 || idx >= ms.hits.length) return;
  ms.idx = idx;
  renderMsgSearchResults();
  await revealMessage(ms.hits[idx].id);
}

async function runMsgSearch() {
  const chat = state.cur;
  if (!chat) return;
  const q = $('#msg-search-input').value.trim();
  const roID = state.roTicket ? state.roTicket.id : 0;
  state.msgSearch.q = q;
  state.msgHighlight = q;
  if (!q) {
    state.msgSearch.hits = [];
    state.msgSearch.idx = -1;
    renderMsgSearchResults();
    renderMessages({ keepScroll: true });
    return;
  }
  $('#msg-search-count').textContent = 'Mencari…';
  try {
    const p = new URLSearchParams({ q, limit: '100' });
    if (!state.roTicket) rangeParams(p);
    const data = await api(chatMessagesEndpoint() + p);
    if (!state.cur || state.cur.id !== chat.id || (state.roTicket ? state.roTicket.id : 0) !== roID) return;
    if ($('#msg-search-input').value.trim() !== q) return;
    state.msgSearch.hits = data.messages || [];
    state.msgSearch.idx = state.msgSearch.hits.length - 1;
    renderMessages({ keepScroll: true });
    renderMsgSearchResults();
    if (state.msgSearch.idx >= 0) await revealMessage(state.msgSearch.hits[state.msgSearch.idx].id);
  } catch (err) { toast(err.message); }
}

function openMsgSearch(prefill = '') {
  if (!state.cur) return;
  state.msgSearch.open = true;
  $('#msg-search-bar').hidden = false;
  $('#msg-search-btn').classList.add('on');
  const inp = $('#msg-search-input');
  if (prefill) inp.value = prefill;
  inp.focus();
  inp.select();
  if (inp.value.trim()) runMsgSearch();
}

function closeMsgSearch(rerender = true) {
  clearTimeout(state.msgSearch.timer);
  state.msgSearch = { open: false, q: '', hits: [], idx: -1, timer: null };
  state.msgHighlight = '';
  $('#msg-search-input').value = '';
  $('#msg-search-count').textContent = '';
  $('#msg-search-results').hidden = true;
  $('#msg-search-results').replaceChildren();
  $('#msg-search-bar').hidden = true;
  $('#msg-search-btn').classList.remove('on');
  if (rerender && state.cur) renderMessages({ keepScroll: true });
}

$('#msg-search-btn').addEventListener('click', () => {
  $('#msg-search-bar').hidden ? openMsgSearch() : closeMsgSearch();
});
$('#msg-search-close').addEventListener('click', () => closeMsgSearch());
$('#msg-search-input').addEventListener('input', () => {
  clearTimeout(state.msgSearch.timer);
  state.msgSearch.timer = setTimeout(runMsgSearch, 300);
});
$('#msg-search-input').addEventListener('keydown', (e) => {
  if (e.key === 'Enter') {
    e.preventDefault();
    if (e.shiftKey) jumpMsgHit(state.msgSearch.idx + 1);
    else jumpMsgHit(state.msgSearch.idx - 1);
  }
});
$('#msg-search-prev').addEventListener('click', () => jumpMsgHit(state.msgSearch.idx - 1));
$('#msg-search-next').addEventListener('click', () => jumpMsgHit(state.msgSearch.idx + 1));

// ---------- lightbox ----------
function toggleLightboxZoom() {
  const zoomed = $('#lightbox').classList.toggle('zoomed');
  $('#lb-zoom').classList.toggle('on', zoomed);
}
function openLightbox(src, fileName = '') {
  const lb = $('#lightbox'), img = $('#lb-img'), pdf = $('#lb-pdf'), dl = $('#lb-dl'), spin = $('#lb-spin');
  lb.classList.remove('zoomed');
  $('#lb-zoom').hidden = false;
  $('#lb-zoom').classList.remove('on');
  pdf.hidden = true;
  pdf.removeAttribute('src');
  img.hidden = false;
  dl.href = src;
  dl.setAttribute('download', fileName || '');
  dl.title = 'Unduh gambar asli';
  spin.hidden = false;
  img.onload = () => { spin.hidden = true; };
  img.onerror = () => { spin.hidden = true; };
  img.src = src;
  lb.hidden = false;
}
function openPDF(src, fileName = '') {
  const lb = $('#lightbox'), img = $('#lb-img'), pdf = $('#lb-pdf'), dl = $('#lb-dl'), spin = $('#lb-spin');
  lb.classList.remove('zoomed');
  $('#lb-zoom').hidden = true;
  img.hidden = true;
  img.removeAttribute('src');
  dl.href = src;
  dl.setAttribute('download', fileName || 'dokumen.pdf');
  dl.title = 'Unduh PDF';
  spin.hidden = false;
  pdf.onload = () => { spin.hidden = true; };
  pdf.onerror = () => { spin.hidden = true; };
  pdf.hidden = false;
  pdf.src = src;
  lb.hidden = false;
}
function closeLightbox() {
  $('#lightbox').hidden = true;
  $('#lightbox').classList.remove('zoomed');
  $('#lb-spin').hidden = true;
  $('#lb-img').removeAttribute('src');
  $('#lb-pdf').hidden = true;
  $('#lb-pdf').removeAttribute('src');
}
$('#lightbox').addEventListener('click', (e) => {
  if (e.target === $('#lightbox')) closeLightbox();
});
$('#lb-close').addEventListener('click', closeLightbox);
$('#lb-zoom').addEventListener('click', toggleLightboxZoom);
$('#lb-img').addEventListener('click', toggleLightboxZoom);
document.addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'f' && state.cur && !$('#chat').hidden) {
    e.preventDefault();
    openMsgSearch();
    return;
  }
  if (e.key !== 'Escape') return;
  if (!$('#lightbox').hidden) { closeLightbox(); return; }
  if (!$('#msg-search-bar').hidden) { closeMsgSearch(); return; }
  if (state.selectMode) { setSelectMode(false); return; }
  if (!$('#info').hidden) {
    $('#info').hidden = true;
    if ($('#info').classList.contains('full')) { $('#app').classList.remove('show-chat'); state.tk = null; markTicketRow(); }
    return;
  }
  if (!$('#cal-panel').hidden) { closeCalendarPanel(); }
});

// ---------- lampiran & kirim ----------
const textarea = $('#text');

function setAttach(file) {
  if (!(state.features && state.features.send)) return;
  if (!file) return;
  if (file.size > MAX_UPLOAD) { toast('Berkas terlalu besar (maks ' + (MAX_UPLOAD >> 20) + ' MB)'); return; }
  if (file.size === 0) { toast('Berkas kosong'); return; }
  clearAttach();
  const isImg = /^image\/(png|jpe?g|gif|webp)$/.test(file.type);
  const url = isImg ? URL.createObjectURL(file) : null;
  state.attach = { file, url };
  const pv = $('#attach-preview');
  pv.replaceChildren(isImg ? el('img', { src: url, alt: '' }) : icon('doc'));
  $('#attach-name').textContent = file.name || 'berkas';
  $('#attach-size').textContent = humanSize(file.size);
  $('#attach-bar').hidden = false;
  textarea.placeholder = 'Tambahkan keterangan';
  textarea.focus();
}

function clearAttach() {
  if (state.attach && state.attach.url) URL.revokeObjectURL(state.attach.url);
  state.attach = null;
  $('#attach-bar').hidden = true;
  $('#file').value = '';
  textarea.placeholder = 'Ketik pesan';
}

$('#attach-btn').addEventListener('click', () => $('#file').click());
$('#file').addEventListener('change', (e) => setAttach(e.target.files[0]));
$('#attach-cancel').addEventListener('click', clearAttach);

textarea.addEventListener('paste', (e) => {
  const f = [...(e.clipboardData ? e.clipboardData.files : [])][0];
  if (f) { e.preventDefault(); setAttach(f); }
});

// seret & lepas
let dragDepth = 0;
const chatEl = $('#chat');
const hasFiles = (e) => !!(state.features && state.features.send) && e.dataTransfer && [...e.dataTransfer.types].includes('Files');
chatEl.addEventListener('dragenter', (e) => { if (hasFiles(e)) { e.preventDefault(); dragDepth++; $('#drop').hidden = false; } });
chatEl.addEventListener('dragover', (e) => { if (hasFiles(e)) e.preventDefault(); });
chatEl.addEventListener('dragleave', () => { dragDepth = Math.max(0, dragDepth - 1); if (!dragDepth) $('#drop').hidden = true; });
chatEl.addEventListener('drop', (e) => {
  if (!hasFiles(e)) return;
  e.preventDefault();
  dragDepth = 0;
  $('#drop').hidden = true;
  setAttach(e.dataTransfer.files[0]);
});

// ---------- balas, menu pesan, reaksi, teruskan, edit, hapus, mention ----------
function setReplyTo(m) {
  if (!m || !(state.features && state.features.send) || state.roTicket) return;
  state.replyTo = m;
  const who = m.from_me
    ? (m.agent_name || 'Anda')
    : (m.sender_name || (m.sender_jid ? '+' + jidNumber(m.sender_jid) : 'Pelanggan'));
  const lbl = TYPE_LABEL[m.type] || (m.type && m.type !== 'text' ? m.type : '');
  const bodyTxt = resolveMentionText((m.body || '').trim(), m.mentions);
  $('#reply-bar-who').textContent = who;
  $('#reply-bar-text').textContent = bodyTxt || (lbl ? `[${lbl}]` : '(pesan)');
  $('#reply-bar').hidden = false;
  textarea.focus();
}

function clearReplyTo() {
  state.replyTo = null;
  $('#reply-bar').hidden = true;
}
$('#reply-cancel').addEventListener('click', clearReplyTo);

async function sendReaction(m, emoji) {
  if (!m || !(state.features && state.features.send)) return;
  try {
    await api(`/api/messages/${m.id}/react`, { method: 'POST', body: { emoji } });
    await patchMessage(m.id);
  } catch (err) { toast(err.message); }
}

let menuTarget = null, menuMsg = null;
function closeMsgMenu() {
  menuTarget = null;
  menuMsg = null;
  $('#msg-menu').hidden = true;
}

function openMsgMenu(x, y, target) {
  if (isNOC() || state.selectMode) return;
  const m = Array.isArray(target) ? target[0] : target;
  if (!m) return;
  closeChatContextMenu();
  menuTarget = target;
  menuMsg = m;
  const menu = $('#msg-menu');
  const canSend = !!(state.features && state.features.send) && !state.roTicket;
  const deleted = !!m.deleted_at;
  const rxBar = menu.querySelector('.rx-bar');
  rxBar.hidden = !canSend || deleted || !m.wa_message_id;
  rxBar.querySelectorAll('button[data-rx]').forEach((b) => {
    const mine = (m.reactions || []).some((r) => r.mine && r.emoji === b.dataset.rx);
    b.classList.toggle('on', mine);
  });
  const setHidden = (act, hide) => {
    const b = menu.querySelector(`button[data-mact="${act}"]`);
    if (b) b.hidden = !!hide;
  };
  setHidden('reply', !canSend || deleted || !m.wa_message_id);
  setHidden('copy', !(m.body || '').trim());
  setHidden('forward', !canSend || deleted || (m.type !== 'text' && (!m.media || m.media.status !== 'ok')));
  setHidden('edit', !canSend || !m.from_me || m.type !== 'text' || deleted || !m.wa_message_id);
  setHidden('delete', !canSend || !m.from_me || deleted || !m.wa_message_id);

  menu.hidden = false;
  const rect = menu.getBoundingClientRect();
  const left = Math.max(8, Math.min(x, window.innerWidth - rect.width - 8));
  const top = Math.max(8, Math.min(y, window.innerHeight - rect.height - 8));
  menu.style.left = left + 'px';
  menu.style.top = top + 'px';
}

$('#msg-menu').addEventListener('click', async (e) => {
  const rxBtn = e.target.closest('button[data-rx]');
  if (rxBtn && menuMsg) {
    const m = menuMsg;
    const em = rxBtn.classList.contains('on') ? '' : rxBtn.dataset.rx;
    closeMsgMenu();
    await sendReaction(m, em);
    return;
  }
  const btn = e.target.closest('button[data-mact]');
  if (!btn || !menuMsg) return;
  const m = menuMsg;
  const target = menuTarget || m;
  const act = btn.dataset.mact;
  closeMsgMenu();
  if (act === 'reply') {
    setReplyTo(m);
  } else if (act === 'copy') {
    const txt = resolveMentionText(m.body || '', m.mentions);
    try {
      await navigator.clipboard.writeText(txt);
      toast('Teks disalin');
    } catch { toast('Gagal menyalin teks'); }
  } else if (act === 'forward') {
    openForwardDialog(m);
  } else if (act === 'ticket') {
    openTicketDialog(target);
  } else if (act === 'edit') {
    openEditDialog(m);
  } else if (act === 'delete') {
    deleteMessageForEveryone(m);
  }
});

document.addEventListener('pointerdown', (e) => {
  if (!$('#msg-menu').hidden && !e.target.closest('#msg-menu')) closeMsgMenu();
});
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && !$('#msg-menu').hidden) closeMsgMenu();
});
$('#messages').addEventListener('scroll', closeMsgMenu, { passive: true });
window.addEventListener('blur', closeMsgMenu);
window.addEventListener('resize', closeMsgMenu);

let editTargetMsg = null;
function openEditDialog(m) {
  editTargetMsg = m;
  $('#edit-text').value = m.body || '';
  $('#edit-error').textContent = '';
  $('#edit-dlg').showModal();
  $('#edit-text').focus();
}
$('#edit-cancel').addEventListener('click', () => $('#edit-dlg').close());
$('#edit-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!editTargetMsg) return;
  const text = $('#edit-text').value.trim();
  if (!text) { $('#edit-error').textContent = 'Teks pesan tidak boleh kosong'; return; }
  const btn = $('#edit-ok');
  btn.disabled = true;
  try {
    await api(`/api/messages/${editTargetMsg.id}/edit`, { method: 'POST', body: { text } });
    await patchMessage(editTargetMsg.id);
    $('#edit-dlg').close();
    toast('Pesan diperbarui');
  } catch (err) {
    $('#edit-error').textContent = err.message;
  } finally {
    btn.disabled = false;
  }
});

async function deleteMessageForEveryone(m) {
  if (!m || !confirm('Hapus pesan ini untuk semua orang di WhatsApp?')) return;
  try {
    await api(`/api/messages/${m.id}/delete`, { method: 'POST' });
    await patchMessage(m.id);
    toast('Pesan dihapus untuk semua');
  } catch (err) { toast(err.message); }
}

let fwdTargetMsg = null, fwdChats = [], fwdSelected = new Set();
function renderForwardList() {
  const q = $('#fwd-search').value.trim().toLowerCase();
  const list = fwdChats.filter((c) => !q || chatTitle(c).toLowerCase().includes(q) || jidNumber(c.jid).includes(q));
  const ul = $('#fwd-list');
  if (!list.length) {
    ul.replaceChildren(el('li', { class: 'empty-row' }, 'Tidak ada chat cocok'));
    return;
  }
  ul.replaceChildren(...list.map((c) => {
    const chk = el('input', {
      type: 'checkbox',
      checked: fwdSelected.has(c.id),
      onchange: (e) => {
        if (e.target.checked) fwdSelected.add(c.id);
        else fwdSelected.delete(c.id);
        $('#fwd-error').textContent = '';
      },
    });
    return el('li', {}, el('label', {},
      chk,
      avatar(c.jid, c.name, c.type, 'sm'),
      el('div', { class: 'fwd-meta' },
        el('div', { class: 'fwd-name' }, chatTitle(c)),
        el('div', { class: 'fwd-sub' }, c.type === 'group' ? 'Grup' : '+' + jidNumber(c.jid))),
    ));
  }));
}

async function openForwardDialog(m) {
  fwdTargetMsg = m;
  fwdSelected = new Set();
  $('#fwd-search').value = '';
  $('#fwd-error').textContent = '';
  fwdChats = [...state.chats];
  renderForwardList();
  $('#fwd-dlg').showModal();
  try {
    const data = await api('/api/chats?limit=200');
    fwdChats = data.chats || fwdChats;
    renderForwardList();
  } catch { /* pakai state.chats */ }
}
$('#fwd-search').addEventListener('input', renderForwardList);
$('#fwd-cancel').addEventListener('click', () => $('#fwd-dlg').close());
$('#fwd-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!fwdTargetMsg) return;
  const ids = [...fwdSelected];
  if (!ids.length || ids.length > 10) {
    $('#fwd-error').textContent = 'Pilih 1 sampai 10 chat tujuan';
    return;
  }
  const btn = $('#fwd-ok');
  btn.disabled = true;
  try {
    const res = await api(`/api/messages/${fwdTargetMsg.id}/forward`, { method: 'POST', body: { chat_ids: ids } });
    $('#fwd-dlg').close();
    toast(`Pesan diteruskan ke ${res.sent || ids.length} chat`);
    refreshChatsSoon();
  } catch (err) {
    $('#fwd-error').textContent = err.message;
  } finally {
    btn.disabled = false;
  }
});

// ---------- mention @anggota di grup ----------
let mentionState = { active: false, start: 0, end: 0, items: [], idx: 0 };
let mentionSeq = 0;

function closeMentionPop() {
  mentionState = { active: false, start: 0, end: 0, items: [], idx: 0 };
  const pop = $('#mention-pop');
  pop.hidden = true;
  pop.replaceChildren();
}

async function loadGroupMembersCached(chatId) {
  if (state.groupMembersCache.has(chatId)) return state.groupMembersCache.get(chatId);
  const data = await api(`/api/chats/${chatId}/members?limit=200`);
  const list = (data && data.members) || [];
  if (list.length) state.groupMembersCache.set(chatId, list);
  return list;
}

function renderMentionPop() {
  const pop = $('#mention-pop');
  if (!mentionState.active || !mentionState.items.length) {
    pop.hidden = true;
    pop.replaceChildren();
    return;
  }
  pop.replaceChildren(...mentionState.items.map((m, i) => el('button', {
    type: 'button',
    role: 'option',
    class: 'mention-item' + (i === mentionState.idx ? ' on' : ''),
    onmousedown: (e) => {
      e.preventDefault();
      insertMention(m);
    },
  },
    avatar(m.jid, m.name, 'personal', 'xs'),
    el('span', {}, memberName(m)),
    m.phone ? el('span', { class: 'm-sub' }, '+' + m.phone) : null,
  )));
  pop.hidden = false;
}

function insertMention(m) {
  const bare = (m.jid || '').split('@')[0].split(':')[0];
  if (!bare) { closeMentionPop(); return; }
  const tok = '@' + bare;
  const val = textarea.value;
  const next = val.slice(0, mentionState.start) + tok + ' ' + val.slice(mentionState.end);
  textarea.value = next;
  const caret = mentionState.start + tok.length + 1;
  textarea.setSelectionRange(caret, caret);
  state.mentions.push({ jid: m.jid, tok });
  closeMentionPop();
  textarea.style.height = 'auto';
  textarea.style.height = Math.min(textarea.scrollHeight, 140) + 'px';
  textarea.focus();
}

textarea.addEventListener('input', async () => {
  textarea.style.height = 'auto';
  textarea.style.height = Math.min(textarea.scrollHeight, 140) + 'px';
  if (!state.cur || state.cur.type !== 'group' || state.roTicket || !(state.features && state.features.send)) {
    if (mentionState.active) closeMentionPop();
    return;
  }
  const cur = textarea.selectionStart;
  const before = textarea.value.slice(0, cur);
  const match = before.match(/(^|\s)@([^\s@]{0,24})$/);
  if (!match) {
    if (mentionState.active) closeMentionPop();
    return;
  }
  const q = match[2].toLowerCase();
  const start = cur - match[2].length - 1;
  const chatId = state.cur.id;
  const seq = ++mentionSeq;
  try {
    const members = await loadGroupMembersCached(chatId);
    if (seq !== mentionSeq || !state.cur || state.cur.id !== chatId) return;
    const filtered = members.filter((m) =>
      !q || memberName(m).toLowerCase().includes(q) || (m.phone || '').includes(q) || (m.jid || '').toLowerCase().includes(q)
    ).slice(0, 8);
    if (!filtered.length) { closeMentionPop(); return; }
    mentionState = { active: true, start, end: cur, items: filtered, idx: 0 };
    renderMentionPop();
  } catch { closeMentionPop(); }
});
textarea.addEventListener('blur', () => {
  setTimeout(closeMentionPop, 150);
});
textarea.addEventListener('keydown', (e) => {
  if (mentionState.active && mentionState.items.length) {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      mentionState.idx = (mentionState.idx + 1) % mentionState.items.length;
      renderMentionPop();
      return;
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      mentionState.idx = (mentionState.idx - 1 + mentionState.items.length) % mentionState.items.length;
      renderMentionPop();
      return;
    }
    if ((e.key === 'Enter' && !e.shiftKey) || e.key === 'Tab') {
      e.preventDefault();
      insertMention(mentionState.items[mentionState.idx]);
      return;
    }
    if (e.key === 'Escape') {
      e.preventDefault();
      closeMentionPop();
      return;
    }
  }
  if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    $('#composer').requestSubmit();
  }
});

let textSendChain = Promise.resolve();
let pendingSeq = 0;

function appendPendingBubble(chatId, text, replyTo) {
  if (!state.cur || state.cur.id !== chatId || state.hasNewer) return null;
  const box = $('#messages');
  if (!box) return null;
  box.querySelectorAll('.none').forEach((n) => n.remove());
  const pid = ++pendingSeq;
  const prevLast = state.msgs[state.msgs.length - 1];
  const first = !prevLast || !prevLast.from_me;
  const whoEl = state.me && state.me.name ? el('div', { class: 'who agent' }, state.me.name) : null;
  const quote = replyTo ? quoteNode({ reply: replyTo }, '') : null;
  const timeEl = el('span', { class: 'time' },
    msgTime(new Date().toISOString()),
    el('span', { class: 'wa-tick pending', title: 'Mengirim…' }, icon('clock')));
  const bubble = el('div', { class: 'msg out' },
    whoEl,
    quote,
    el('span', { class: 'body' }, renderBodyText(text, '', null)),
    timeEl);
  const row = el('div', { class: 'row-msg out pending' + (first ? ' first' : ''), 'data-pending': String(pid), 'data-body': text }, bubble);
  box.append(row);
  scrollToBottom();
  return pid;
}

$('#composer').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!(state.features && state.features.send)) { toast('Fitur kirim pesan sedang dinonaktifkan'); return; }
  if (!state.cur) return;
  const text = textarea.value.trim();
  const att = state.attach;
  if (!text && !att) return;
  const replyTo = state.replyTo;
  const mentioned = [...new Set(state.mentions.filter((x) => text.includes(x.tok)).map((x) => x.jid))];
  const btn = $('#send');
  const chatId = state.cur.id;

  if (!att) {
    clearReplyTo();
    state.mentions = [];
    closeMentionPop();
    textarea.value = '';
    textarea.style.height = 'auto';
    textarea.focus();
    const pid = appendPendingBubble(chatId, text, replyTo);
    const body = { text };
    if (replyTo) body.reply_to_id = replyTo.id;
    if (mentioned.length) body.mentioned = mentioned;

    textSendChain = textSendChain.then(async () => {
      try {
        await api(`/api/chats/${chatId}/send`, { method: 'POST', body });
        const curChat = state.chats.find((x) => x.id === chatId);
        if (curChat) {
          curChat.wa_unread = 0;
          curChat.unread = 0;
          curChat.marked_unread = false;
          renderChats();
        }
        if (state.cur && state.cur.id === chatId) {
          await appendNew({ removePendingId: pid });
          if (pid) $(`#messages .row-msg.pending[data-pending="${pid}"]`)?.remove();
          scrollToBottom();
        } else if (pid) {
          $(`#messages .row-msg.pending[data-pending="${pid}"]`)?.remove();
        }
      } catch (err) {
        if (pid) $(`#messages .row-msg.pending[data-pending="${pid}"]`)?.remove();
        if (state.cur && state.cur.id === chatId && !textarea.value.trim()) {
          textarea.value = text;
          textarea.style.height = 'auto';
          textarea.style.height = Math.min(textarea.scrollHeight, 140) + 'px';
        }
        toast(err.message);
      }
    });
    return;
  }

  btn.disabled = true;
  btn.classList.add('sending');
  $('#attach-status').hidden = false;
  $('#attach-cancel').hidden = true;
  try {
    const fd = new FormData();
    fd.append('caption', text);
    if (replyTo) fd.append('reply_to_id', String(replyTo.id));
    if (mentioned.length) fd.append('mentioned', JSON.stringify(mentioned));
    fd.append('file', att.file, att.file.name || 'berkas');
    await api(`/api/chats/${chatId}/send-media`, { method: 'POST', body: fd, headers: { 'X-Requested-With': 'fetch' } });
    clearAttach();
    clearReplyTo();
    state.mentions = [];
    closeMentionPop();
    textarea.value = '';
    textarea.style.height = 'auto';
    const curChat = state.chats.find((x) => x.id === chatId);
    if (curChat) {
      curChat.wa_unread = 0;
      curChat.unread = 0;
      curChat.marked_unread = false;
      renderChats();
    }
    if (state.cur && state.cur.id === chatId) {
      await appendNew();
      scrollToBottom();
    }
  } catch (err) {
    toast(err.message);
  } finally {
    $('#attach-status').hidden = true;
    $('#attach-cancel').hidden = false;
    btn.disabled = false;
    btn.classList.remove('sending');
    textarea.focus();
  }
});

// ---------- salin untuk AI ----------
$('#export').addEventListener('click', async () => {
  if (!state.cur) return;
  try {
    const text = await api(`/api/chats/${state.cur.id}/export?` + rangeParams());
    try {
      await navigator.clipboard.writeText(text);
      toast('Percakapan disalin (' + text.split('\n').length + ' baris)');
    } catch {
      $('#dlg-text').value = text;
      $('#dlg').showModal();
      $('#dlg-text').select();
    }
  } catch (err) { toast(err.message); }
});
$('#dlg-close').addEventListener('click', () => $('#dlg').close());
$('#dlg-copy').addEventListener('click', () => {
  $('#dlg-text').select();
  document.execCommand('copy');
  toast('Disalin');
});

// ---------- info grup / kontak ----------
function fact(k, v) { return v ? [el('dt', {}, k), el('dd', {}, v)] : []; }

function memberName(m) {
  return m.name || (m.phone ? '+' + m.phone : jidNumber(m.jid));
}

function renderMembers(list, filter) {
  const f = filter.trim().toLowerCase();
  const rows = list.filter((m) => !f || memberName(m).toLowerCase().includes(f) || (m.phone || '').includes(f));
  return rows.map((m) => el('li', {
    class: 'clickable',
    style: 'cursor:pointer',
    onclick: () => openContactDetail(m.jid),
  },
    avatar(m.jid, m.name, 'personal', 'sm'),
    el('div', { class: 'm-main' },
      el('div', { class: 'm-name' }, memberName(m)),
      el('div', { class: 'm-sub' }, m.phone ? '+' + m.phone : (m.name ? jidNumber(m.jid) + ' (ID tersembunyi)' : 'nomor tidak diketahui'))),
    m.role !== 'member' ? el('span', { class: 'role' }, m.role === 'superadmin' ? 'pemilik' : 'admin') : null,
  ));
}

let infoSeq = 0;
async function openInfo(sync = false, targetChat = null) {
  state.tk = null;
  state.ct = null;
  const chat = targetChat || state.cur;
  if (!chat) return;
  const seq = ++infoSeq;
  const panel = $('#info'), body = $('#info-body');
  panel.classList.add('full');
  panel.hidden = false;
  $('#app').classList.add('show-chat');
  $('#info-title').textContent = 'Detail grup';
  body.replaceChildren(el('p', { class: 'hint', style: 'padding:16px' }, sync ? 'Menyinkronkan info grup…' : 'Memuat…'));
  try {
    const d = await api('/api/chats/' + chat.id + (sync ? '?sync=1' : ''));
    if (seq !== infoSeq) return;
    renderGroupDetailPanel(d, seq);
  } catch (err) {
    body.replaceChildren(el('p', { class: 'error', style: 'padding:16px' }, err.message));
  }
}

function renderGroupDetailPanel(d, seq) {
  const body = $('#info-body');
  $('#info-title').textContent = 'Grup · ' + (d.name || jidNumber(d.jid));

  // ---- topbar breadcrumb ----
  const topbar = el('div', { class: 'ct-topbar' },
    el('div', { class: 'ct-crumb' },
      el('span', { class: 'muted' }, 'Grup'),
      el('span', { class: 'muted' }, '›'),
      el('strong', {}, d.name || jidNumber(d.jid))),
    el('div', { class: 'ct-top-act' },
      el('button', { class: 'primary', type: 'button', onclick: () => { openChat({ id: d.id, jid: d.jid, type: 'group', name: d.name }); } }, 'Buka chat')));

  // ---- hero ----
  const hero = el('div', { class: 'ct-hero' },
    avatar(d.jid, d.name, 'group', 'xl'),
    el('div', { class: 'ct-hero-main' },
      el('h3', {}, d.name || jidNumber(d.jid), d.is_left ? el('span', { class: 'badge-left' }, 'Sudah keluar') : null),
      el('div', { class: 'ct-jid' }, jidNumber(d.jid)),
      el('div', { class: 'ct-act' },
        'Dibuat ' + (d.created_at ? fmtRelTime(d.created_at) : '–') +
        (d.owner_name || d.owner_jid ? ' oleh ' + (d.owner_name || '+' + jidNumber(d.owner_jid)) : ''))));

  // ---- info facts ----
  const facts = el('dl', { class: 'facts' },
    ...fact('ID grup', jidNumber(d.jid)),
    ...(d.owner_name || d.owner_jid ? fact('Pemilik', d.owner_name || '+' + jidNumber(d.owner_jid)) : []),
    ...(d.announce ? fact('Kirim pesan', 'hanya admin') : []),
    ...(d.restrict_edit ? fact('Edit info', 'hanya admin') : []),
    ...fact('Disinkron', d.synced_at ? fmtRelTime(d.synced_at) : 'belum'),
    ...(d.wa_created_at ? fact('Dibuat di WA', fmtRelTime(d.wa_created_at)) : []));
  const infoSec = el('div', { class: 'info-sec' }, facts);

  // ---- deskripsi ----
  const leftChildren = [topbar, hero, infoSec];
  if (d.description) {
    leftChildren.push(el('div', { class: 'info-sec' },
      el('div', { class: 'sec-title' }, 'Deskripsi'),
      el('div', { class: 'desc' }, d.description)));
  }

  // ---- panel kanan: tab Anggota / Media ----
  if (!state.grpTab) state.grpTab = 'members';
  const rightBody = el('div', { class: 'ct-tab-body' });

  const totalMembers = d.member_count || (d.members || []).length;
  const mediaCount = (d.media || []).length;

  const tabBtn = (key, label, count = 0) => el('button', {
    type: 'button',
    class: state.grpTab === key ? 'on' : '',
    onclick: () => { state.grpTab = key; renderGroupRight(); },
  }, label, count > 0 ? el('span', { class: 'dot' }, count) : null);

  const tabsBar = el('div', { class: 'tabs' });

  const renderGroupRight = () => {
    tabsBar.replaceChildren(
      tabBtn('members', 'Anggota', totalMembers),
      tabBtn('media', 'Media', mediaCount));

    // ---------- tab Anggota ----------
    if (state.grpTab === 'members') {
      const sec = el('div', { style: 'padding:12px 16px 0' });
      const head = el('div', { style: 'display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:8px' },
        el('div', { class: 'sec-title', style: 'margin:0' }, totalMembers ? totalMembers + ' anggota' : 'Anggota grup'),
        el('button', { class: 'link', type: 'button', style: 'padding:2px 6px;font-size:12.5px', onclick: () => openInfo(true, { id: d.id, jid: d.jid, type: 'group', name: d.name }) }, 'Sinkron'));
      sec.append(head);

      let loaded = (d.members || []).slice();
      if (!loaded.length) {
        sec.append(el('p', { class: 'hint' }, 'Daftar anggota belum ada. Tekan "Sinkron".'));
        rightBody.replaceChildren(sec);
        return;
      }

      const serverSearch = totalMembers > loaded.length || totalMembers > 50;
      const ul = el('ul', { class: 'members' }, ...renderMembers(loaded, ''));
      const moreBtn = el('button', {
        class: 'link', type: 'button', hidden: loaded.length >= totalMembers,
        style: 'margin:6px 0;padding:4px 0;font-size:12.5px',
        onclick: async () => {
          try {
            const res = await api(`/api/chats/${d.id}/members?limit=200&offset=${loaded.length}`);
            if (seq !== undefined && seq !== infoSeq) return;
            const next = res.members || [];
            loaded = loaded.concat(next);
            ul.replaceChildren(...renderMembers(loaded, memSearch.value));
            moreBtn.hidden = !next.length || loaded.length >= totalMembers;
          } catch (err) { toast(err.message); }
        },
      }, 'Muat anggota berikutnya…');

      let memTimer = null;
      const memSearch = el('input', {
        type: 'search', placeholder: 'Cari anggota…', 'aria-label': 'Cari anggota',
        style: 'width:100%;background:var(--panel-head);border:0;border-radius:8px;padding:7px 12px;outline:none;font-size:13px;margin-bottom:4px',
        oninput: (e) => {
          const qv = e.target.value;
          if (!serverSearch) { ul.replaceChildren(...renderMembers(loaded, qv)); return; }
          clearTimeout(memTimer);
          const trimmed = qv.trim();
          if (!trimmed) { ul.replaceChildren(...renderMembers(loaded, '')); moreBtn.hidden = loaded.length >= totalMembers; return; }
          memTimer = setTimeout(async () => {
            try {
              const res = await api(`/api/chats/${d.id}/members?limit=200&q=${encodeURIComponent(trimmed)}`);
              if (seq !== undefined && seq !== infoSeq) return;
              ul.replaceChildren(...renderMembers(res.members || [], ''));
              moreBtn.hidden = true;
            } catch (err) { toast(err.message); }
          }, 200);
        },
      });

      sec.append(memSearch, ul, moreBtn);
      const hidden = loaded.filter((m) => !m.phone).length;
      if (hidden) sec.append(el('p', { class: 'hint', style: 'font-size:12px;padding:4px 0' }, hidden + ' anggota tidak menampilkan nomor telepon (ID tersembunyi oleh WhatsApp).'));
      rightBody.replaceChildren(sec);
      return;
    }

    // ---------- tab Media ----------
    if (state.grpTab === 'media') {
      const items = d.media || [];
      if (!items.length) {
        rightBody.replaceChildren(el('p', { class: 'hint ct-empty' }, 'Belum ada media di grup ini.'));
        return;
      }
      if (!state.mediaSubTab) state.mediaSubTab = 'all';
      const mediaSubTabs = ['all', 'image', 'video', 'doc'];
      const mediaSubLabels = { all: 'Semua', image: 'Gambar', video: 'Video', doc: 'Dokumen' };
      const subTabBar = el('div', { class: 'ct-media-subtabs' });
      const timelineEl = el('div', { class: 'ct-media-timeline' });

      const renderGrpMedia = () => {
        subTabBar.replaceChildren(...mediaSubTabs.map((k) => el('button', {
          type: 'button', class: 'ct-media-stab' + (state.mediaSubTab === k ? ' on' : ''),
          onclick: () => { state.mediaSubTab = k; renderGrpMedia(); },
        }, mediaSubLabels[k])));

        const filter = state.mediaSubTab;
        const nonStickers = items.filter((m) => m.kind !== 'sticker');
        let filtered = nonStickers;
        if (filter === 'image') filtered = nonStickers.filter((m) => m.kind === 'image');
        else if (filter === 'video') filtered = nonStickers.filter((m) => m.kind === 'video');
        else if (filter === 'doc') filtered = nonStickers.filter((m) => m.kind !== 'image' && m.kind !== 'video');

        if (!filtered.length) {
          timelineEl.replaceChildren(el('p', { class: 'hint ct-empty' }, 'Tidak ada item di kategori ini.'));
          return;
        }
        const fmtGroup = (iso) => {
          if (!iso) return 'Tanggal tidak diketahui';
          const dt = new Date(iso); const now = new Date();
          return dt.getFullYear() === now.getFullYear()
            ? dt.toLocaleDateString('id-ID', { month: 'long', day: 'numeric' })
            : dt.toLocaleDateString('id-ID', { year: 'numeric', month: 'long', day: 'numeric' });
        };
        const groups = new Map();
        for (const m of filtered) { const k = fmtGroup(m.sent_at); if (!groups.has(k)) groups.set(k, []); groups.get(k).push(m); }
        timelineEl.replaceChildren(...[...groups.entries()].map(([dateLabel, gItems]) => {
          const isGrid = gItems.some((m) => m.kind === 'image' || m.kind === 'sticker' || m.kind === 'video');
          const grid = el('div', { class: isGrid ? 'ct-media-grid' : 'ct-media-docs' }, ...gItems.map((m) => {
            const src = `/api/media/${m.id}`;
            if (m.kind === 'image' || m.kind === 'sticker') return el('button', { type: 'button', class: 'ct-media-tile', title: m.file_name || fmtRelTime(m.sent_at), onclick: () => openLightbox(src, m.file_name || '') }, el('img', { src: `/api/media/${m.id}?thumb=1`, loading: 'lazy', alt: m.file_name || 'gambar' }));
            if (m.kind === 'video') return el('button', { type: 'button', class: 'ct-media-tile ct-media-doc', title: m.file_name || 'Video', onclick: () => window.open(src, '_blank', 'noopener') }, el('span', { class: 'ct-m-kind' }, 'VIDEO'), el('span', { class: 'ct-m-name' }, m.file_name || fmtRelTime(m.sent_at)));
            return el('a', { class: 'ct-media-tile ct-media-doc', href: src + (m.mime === 'application/pdf' ? '' : '?download=1'), onclick: m.mime === 'application/pdf' ? (e) => { e.preventDefault(); openPDF(src, m.file_name || 'dokumen.pdf'); } : undefined }, el('span', { class: 'ct-m-kind' }, (m.kind || 'DOC').toUpperCase()), el('span', { class: 'ct-m-name' }, m.file_name || fmtRelTime(m.sent_at)));
          }));
          return el('div', { class: 'ct-media-group' }, el('div', { class: 'ct-media-date' }, dateLabel), grid);
        }));
      };
      renderGrpMedia();
      rightBody.replaceChildren(subTabBar, timelineEl);
    }
  };

  renderGroupRight();
  body.replaceChildren(el('div', { class: 'ct-layout' },
    el('div', { class: 'ct-left' }, ...leftChildren),
    el('div', { class: 'ct-right' }, tabsBar, rightBody)));
}
$('#info-close').addEventListener('click', () => {
  $('#info').hidden = true;
  if ($('#info').classList.contains('full')) {
    $('#info').classList.remove('full');
    state.tk = null;
    state.ct = null;
    markTicketRow();
  }
  if (!state.cur) $('#app').classList.remove('show-chat');
});

// ---------- sinkron ----------
$('#sync').addEventListener('click', async () => {
  const btn = $('#sync');
  btn.disabled = true;
  try {
    await api('/api/sync', { method: 'POST', body: {} });
    toast('Sinkronisasi dimulai…');
    for (let i = 0; i < 90; i++) {
      await sleep(2000);
      const st = await api('/api/sync');
      if (st.running) continue;
      picStatus.clear();
      await loadChats();
      if (state.cur) await appendNew();
      if (state.tab === 'contacts') await loadContacts();
      if (!$('#info').hidden && !state.tk) openInfo();
      toast(st.last_error
        ? `Sinkron selesai dengan galat (${st.messages || 0} pesan baru): ` + st.last_error.slice(0, 140)
        : `Sinkron selesai: ${st.messages || 0} pesan baru, ${st.groups} grup, ${st.members} anggota, ${st.contacts} kontak, ${st.pictures} foto`);
      return;
    }
    toast('Sinkronisasi masih berjalan, cek lagi sebentar.');
  } catch (err) { toast(err.message); } finally { btn.disabled = false; }
});

// ---------- Fase 5: layanan pelanggan ----------
const svcLabel = (s) => s.customer + ' · ' + s.code;
function svcSummary(list) {
  const first = svcLabel(list[0]);
  return list.length > 1 ? first + ' +' + (list.length - 1) : first;
}

function svcCard(s, onRemove) {
  const mpText = (s.devices || []).map((d) => `${d.device || d.host} (${d.host})${d.status === 'down' ? ' [DOWN]' : ''}`).join(', ');
  const rows = [['Pelanggan', s.customer], ['Jenis', s.kind], ['Bandwidth', s.bandwidth], ['Lokasi', s.location],
    ['IP', s.ip_address], ['Perangkat', s.device], ['MultiPing', mpText],
    ['PIC', [s.pic_name, s.pic_phone].filter(Boolean).join(' · ')], ['Catatan', s.notes]];
  return el('div', { class: 'svc-card' + (s.is_down ? ' down' : '') },
    el('div', { class: 'svc-head' }, el('span', { class: 'svc-code' }, s.code),
      s.is_down ? el('span', { class: 'svc-badge down' }, 'DOWN') : null,
      s.active ? null : el('span', { class: 'badge' }, 'nonaktif'),
      onRemove ? el('button', { type: 'button', 'aria-label': 'Lepas ' + s.code, onclick: onRemove }, '×') : null),
    el('dl', {}, ...rows.flatMap(([k, v]) => fact(k, v))));
}

// header chat: layanan yang tertaut + tombol tautkan
function renderSvcBar() {
  const bar = $('#svc-bar');
  if (!state.cur || isNOC()) { bar.hidden = true; return; }
  bar.hidden = false;
  const list = state.cur.services || [];
  $('#svc-chips').replaceChildren(...(list.length ? list.map((s) =>
    el('span', { class: 'svc-chip' + (s.is_down ? ' down' : ''), title: 'Buka di halaman Layanan', onclick: () => openServicePage(s) },
      el('b', {}, s.customer), ' · ' + s.code,
      s.is_down ? el('span', { class: 'svc-badge down' }, 'DOWN') : null,
      el('button', { type: 'button', 'aria-label': 'Lepas ' + s.code, title: 'Lepas dari chat ini',
        onclick: async (e) => { e.stopPropagation(); await chatSvcCall('DELETE', '/' + s.id); } }, '×')))
    : [el('span', { class: 'hint' }, 'Belum ada layanan tertaut')]));
  $('#svc-link').textContent = list.length ? '+ Tautkan layanan' : 'Tautkan layanan';
}

async function chatSvcCall(method, path, body) {
  const chat = state.cur;
  if (!chat) return false;
  try {
    const r = await api(`/api/chats/${chat.id}/services${path}`, { method, body });
    chat.services = r.services;
    if (state.cur && state.cur.id === chat.id) renderSvcBar();
    renderChats();
    return true;
  } catch (err) { toast(err.message); return false; }
}
$('#svc-link').addEventListener('click', () => openLinker({
  title: 'Tautkan layanan ke chat ini',
  chosen: () => new Set((state.cur.services || []).map((x) => x.id)),
  pick: (x) => chatSvcCall('POST', '', { service_id: x.id }),
}));

// pemilih layanan (dipakai chat dan tiket)
const linker = { opts: null, timer: null };
async function renderLinker() {
  const q = $('#l-search').value.trim();
  try {
    const data = await api('/api/services?limit=50&q=' + encodeURIComponent(q));
    const chosen = linker.opts.chosen();
    const ul = $('#l-list');
    ul.replaceChildren(...data.services.map((s) => {
      const on = chosen.has(s.id);
      return el('li', { class: on ? 'off' : '', onclick: async () => {
        if (chosen.has(s.id)) return;
        if (await linker.opts.pick(s)) renderLinker();
      } },
        el('div', { class: 'row-body' },
          el('div', { class: 'ci-name' }, el('span', { class: 'svc-code' }, s.code), s.customer, on ? ' ✓' : ''),
          el('div', { class: 'ci-prev' }, [s.kind, s.bandwidth, s.location].filter(Boolean).join(' · '))));
    }));
    if (!data.services.length) ul.append(el('li', { class: 'empty-row' }, 'Tidak ada layanan. Tambahkan lewat menu Layanan.'));
  } catch (err) { toast(err.message); }
}
function openLinker(opts) {
  linker.opts = opts;
  $('#ldlg-title').textContent = opts.title;
  $('#l-search').value = '';
  renderLinker();
  $('#ldlg').showModal();
  $('#l-search').focus();
}
$('#l-search').addEventListener('input', () => { clearTimeout(linker.timer); linker.timer = setTimeout(renderLinker, 250); });
$('#l-close').addEventListener('click', () => $('#ldlg').close());

// halaman Layanan
let servicesTimer = null;
let svcItems = [];
const sf = { id: 0, mode: 'list', returnChat: null, returnTab: '' }; // list | form | import

function setServicePageMode(mode, label) {
  sf.mode = mode;
  if (mode !== 'form') sf.id = 0;
  $('#svc-overview').hidden = mode !== 'list';
  $('#svc-form-wrap').hidden = mode !== 'form';
  $('#svc-import-wrap').hidden = mode !== 'import';
  $('#svc-page-title').textContent = mode === 'form'
    ? (label ? 'Ubah layanan ' + label : 'Layanan baru')
    : mode === 'import' ? 'Impor CSV' : 'Layanan';
  renderServiceSidebar();
}

function renderServiceSidebar() {
  const ul = $('#service-list');
  ul.replaceChildren(...svcItems.map((s) =>
    el('li', {
      class: [s.active ? '' : 'off', sf.mode === 'form' && sf.id === s.id ? 'on' : ''].filter(Boolean).join(' '),
      onclick: () => openServiceForm(s),
    },
      avatar(null, s.customer, 'personal'),
      el('div', { class: 'row-body' },
        el('div', { class: 'ci-name' }, el('span', { class: 'svc-code' }, s.code), s.customer,
          s.is_down ? el('span', { class: 'svc-badge down' }, 'DOWN') : null),
        el('div', { class: 'ci-prev' }, [s.kind, s.bandwidth, s.location].filter(Boolean).join(' · ') || '—')))));
  if (!svcItems.length) ul.append(el('li', { class: 'empty-row' }, 'Belum ada layanan. Tambah manual atau impor CSV.'));
}

function renderServicesOverview() {
  const activeCount = svcItems.filter((s) => s.active).length;
  const inactiveCount = svcItems.length - activeCount;
  const downCount = svcItems.filter((s) => s.is_down).length;
  const tiles = el('div', { class: 'rp-tiles' },
    rpTile('Layanan tampil', svcItems.length),
    rpTile('Aktif', activeCount),
    rpTile('Nonaktif', inactiveCount),
    rpTile('DOWN', downCount));
  if (!svcItems.length) {
    $('#svc-overview').replaceChildren(tiles,
      el('div', { class: 'svc-empty-card' },
        el('p', {}, 'Belum ada layanan yang cocok. Tambah layanan baru atau impor dari berkas CSV.'),
        el('div', { class: 'svc-empty-actions' },
          el('button', { type: 'button', class: 'primary', onclick: () => openServiceForm(null) }, '+ Tambah layanan'),
          el('button', { type: 'button', onclick: openServiceImport }, 'Impor CSV'))));
    return;
  }
  const table = el('div', { class: 'rp-card svc-table-wrap' },
    el('table', { class: 'rp-table svc-table' },
      el('thead', {}, el('tr', {}, ...['ID Layanan', 'Pelanggan', 'Jenis', 'Bandwidth', 'Lokasi', 'PIC', 'Status'].map((h) => el('th', {}, h)))),
      el('tbody', {}, ...svcItems.map((s) =>
        el('tr', { onclick: () => openServiceForm(s) },
          el('td', {}, el('span', { class: 'svc-code' }, s.code)),
          el('td', {}, s.customer),
          el('td', {}, s.kind || '–'),
          el('td', {}, s.bandwidth || '–'),
          el('td', {}, s.location || '–'),
          el('td', {}, [s.pic_name, s.pic_phone].filter(Boolean).join(' · ') || '–'),
          el('td', {}, el('span', { class: 'svc-badge ' + (s.active ? 'on' : 'off') }, s.active ? 'Aktif' : 'Nonaktif'),
            s.is_down ? el('span', { class: 'svc-badge down' }, 'DOWN') : null))))));
  $('#svc-overview').replaceChildren(tiles, table);
}

function loadServicesSoon() { clearTimeout(servicesTimer); servicesTimer = setTimeout(loadServices, 250); }
async function loadServices() {
  const p = new URLSearchParams({ q: $('#search').value.trim(), limit: '300' });
  if ($('#svc-inactive').checked) p.set('inactive', '1');
  const ul = $('#service-list');
  if (!ul.children.length) ul.replaceChildren(el('li', { class: 'empty-row' }, 'Memuat…'));
  try {
    const data = await api('/api/services?' + p);
    svcItems = data.services || [];
    renderServiceSidebar();
    renderServicesOverview();
  } catch (err) { toast(err.message); }
}
$('#svc-inactive').addEventListener('change', loadServices);

function openServicePage(s) {
  setTab('services', { service: s, returnChat: state.cur, returnTab: state.tab });
}
$('#svc-return-chat').addEventListener('click', () => {
  const chat = sf.returnChat;
  const tab = sf.returnTab || state.lastChatTab || 'all';
  sf.returnChat = null;
  sf.returnTab = '';
  setTab(tab);
  if (chat) {
    const fresh = state.chats.find((x) => x.id === chat.id) || chat;
    openChat(fresh);
  }
});

let mpDevices = [];
function renderServiceDevicePicker() {
  const sel = $('#s-mp-select');
  const chosen = new Set(sf.deviceHosts || []);
  const byHost = new Map(mpDevices.map((d) => [d.host, d]));
  const avail = mpDevices.filter((d) => !chosen.has(d.host));
  const placeholder = mpDevices.length ? '— Pilih perangkat MultiPing —' : '— Belum ada perangkat dari MultiPing —';
  sel.replaceChildren(
    el('option', { value: '' }, placeholder),
    ...avail.map((d) => el('option', { value: d.host },
      `${d.device || d.host} (${d.host})${d.status === 'down' ? ' [DOWN]' : ''}`)));
  sel.value = '';
  $('#s-mp-chips').replaceChildren(...(sf.deviceHosts || []).map((host) => {
    const d = byHost.get(host) || { host, device: host, status: 'up' };
    const isDown = d.status === 'down';
    return el('span', { class: 'mp-chip' + (isDown ? ' down' : '') },
      el('span', {}, `${d.device || d.host} (${d.host})`),
      isDown ? el('span', { class: 'svc-badge down' }, 'DOWN') : null,
      el('button', { type: 'button', 'aria-label': 'Hapus ' + host, onclick: () => {
        sf.deviceHosts = (sf.deviceHosts || []).filter((x) => x !== host);
        renderServiceDevicePicker();
      } }, '×'));
  }));
}
$('#s-mp-select').addEventListener('change', (e) => {
  const host = e.target.value;
  if (!host) return;
  sf.deviceHosts = sf.deviceHosts || [];
  if (!sf.deviceHosts.includes(host)) sf.deviceHosts.push(host);
  renderServiceDevicePicker();
});

// form layanan (baru / ubah) di dalam halaman Layanan
async function openServiceForm(s) {
  if (state.tab !== 'services') { setTab('services', { service: s }); return; }
  sf.id = s ? s.id : 0;
  sf.deviceHosts = s && s.devices ? s.devices.map((d) => d.host) : [];
  $('#sdlg-title').textContent = s ? 'Ubah layanan ' + s.code : 'Layanan baru';
  const v = (id, val) => { $(id).value = val || ''; };
  v('#s-customer', s && s.customer); v('#s-code', s && s.code); v('#s-kind', s && s.kind); v('#s-bw', s && s.bandwidth);
  v('#s-loc', s && s.location); v('#s-ip', s && s.ip_address); v('#s-dev', s && s.device);
  v('#s-pic', s && s.pic_name); v('#s-picphone', s && s.pic_phone); v('#s-notes', s && s.notes);
  $('#s-active').checked = s ? s.active : true;
  $('#s-error').textContent = '';
  renderServiceDevicePicker();
  setServicePageMode('form', s && s.code);
  $('#app').classList.add('show-chat');
  try {
    const [custData, mpData] = await Promise.all([
      api('/api/customers'),
      api('/api/multiping/devices').catch(() => ({ devices: [] })),
    ]);
    $('#s-customers').replaceChildren(...custData.customers.map((c) => el('option', { value: c.name })));
    mpDevices = mpData.devices || [];
    renderServiceDevicePicker();
  } catch { /* datalist hanya bantuan */ }
  $((s ? '#s-kind' : '#s-customer')).focus();
}
function openServiceImport() {
  if (state.tab !== 'services') setTab('services');
  $('#i-file').value = '';
  $('#i-result').replaceChildren();
  $('#i-run').disabled = true;
  setServicePageMode('import');
  $('#app').classList.add('show-chat');
}
$('#svc-new').addEventListener('click', () => openServiceForm(null));
$('#svc-page-new').addEventListener('click', () => openServiceForm(null));
$('#s-cancel').addEventListener('click', () => setServicePageMode('list'));
$('#s-back-list').addEventListener('click', () => setServicePageMode('list'));
$('#svc-page-back').addEventListener('click', () => $('#app').classList.remove('show-chat'));
$('#sform').addEventListener('submit', async (e) => {
  e.preventDefault();
  const btn = $('#s-ok');
  btn.disabled = true;
  $('#s-error').textContent = '';
  const body = { customer: $('#s-customer').value, code: $('#s-code').value, kind: $('#s-kind').value, bandwidth: $('#s-bw').value,
    location: $('#s-loc').value, ip_address: $('#s-ip').value, device: $('#s-dev').value, pic_name: $('#s-pic').value,
    pic_phone: $('#s-picphone').value, notes: $('#s-notes').value, active: $('#s-active').checked,
    device_hosts: sf.deviceHosts || [] };
  try {
    await api(sf.id ? '/api/services/' + sf.id : '/api/services', { method: sf.id ? 'PUT' : 'POST', body });
    toast('Layanan disimpan');
    setServicePageMode('list');
    if (state.tab === 'services') loadServices();
    loadChats().catch(() => {});
    if (state.tk) refreshTicket();
  } catch (err) { $('#s-error').textContent = err.message; } finally { btn.disabled = false; }
});

// impor CSV: periksa dulu (dry-run), baru impor
function importResult(r) {
  const box = $('#i-result');
  box.replaceChildren(...[
    el('div', {}, (r.dry_run ? 'Hasil pemeriksaan: ' : 'Selesai: ') + r.created + ' baru, ' + r.updated + ' diperbarui, ' + r.errors.length + ' baris ditolak.'),
    r.errors.length ? el('ul', {}, ...r.errors.slice(0, 50).map((x) => el('li', { class: 'bad' }, 'Baris ' + x.line + ': ' + x.msg))) : null,
    r.errors.length > 50 ? el('div', { class: 'hint' }, '…dan ' + (r.errors.length - 50) + ' lainnya') : null].filter(Boolean));
}
async function runImport(dry) {
  const f = $('#i-file').files[0];
  if (!f) { toast('Pilih berkas CSV dulu'); return; }
  const fd = new FormData();
  fd.append('file', f);
  $('#i-check').disabled = $('#i-run').disabled = true;
  try {
    const res = await fetch('/api/services/import' + (dry ? '?dry_run=1' : ''), { method: 'POST', body: fd, headers: { 'X-Requested-With': 'fetch' } });
    const r = await res.json();
    if (!res.ok) throw new Error(r.error || 'Impor gagal');
    importResult(r);
    $('#i-run').disabled = !(dry && (r.created + r.updated) > 0);
    if (!dry) { loadServices(); loadChats().catch(() => {}); }
  } catch (err) { $('#i-result').replaceChildren(el('div', { class: 'bad' }, err.message)); $('#i-run').disabled = true; }
  finally { $('#i-check').disabled = false; }
}
$('#svc-import').addEventListener('click', openServiceImport);
$('#svc-page-import').addEventListener('click', openServiceImport);
$('#i-file').addEventListener('change', () => { $('#i-run').disabled = true; $('#i-result').replaceChildren(); });
$('#i-check').addEventListener('click', () => runImport(true));
$('#i-run').addEventListener('click', () => runImport(false));
$('#i-close').addEventListener('click', () => setServicePageMode('list'));
$('#i-back-list').addEventListener('click', () => setServicePageMode('list'));

// ---------- Fase 6: laporan ----------
const rp = { from: '', to: '' };

function setRange(p) {
  const t = todayStr();
  if (p === 'today') { rp.from = t; rp.to = t; }
  else if (p === 'month') { rp.from = t.slice(0, 8) + '01'; rp.to = t; }
  else { rp.to = t; rp.from = addDays(t, -(Number(p) - 1)); }
  $('#rp-from').value = rp.from; $('#rp-to').value = rp.to;
  document.querySelectorAll('#rp-presets button').forEach((b) => b.classList.toggle('on', b.dataset.p === p));
}
document.querySelectorAll('#rp-presets button').forEach((b) => b.addEventListener('click', () => { setRange(b.dataset.p); loadReport(); }));
['#rp-from', '#rp-to'].forEach((id) => $(id).addEventListener('change', () => {
  rp.from = $('#rp-from').value; rp.to = $('#rp-to').value;
  document.querySelectorAll('#rp-presets button').forEach((b) => b.classList.remove('on'));
  if (rp.from && rp.to) loadReport();
}));
$('#rp-back').addEventListener('click', () => {
  $('#app').classList.remove('show-chat');
  setTab(state.lastChatTab || 'all');
});
$('#rp-csv').addEventListener('click', () => {
  if (!rp.from || !rp.to) return;
  location.href = '/api/reports/tickets.csv?' + new URLSearchParams({ from: rp.from, to: rp.to });
});

function fmtDur(sec) {
  if (!sec) return '–';
  const m = Math.round(sec / 60);
  if (m < 60) return m + ' mnt';
  const h = Math.floor(m / 60);
  if (h < 24) return h + ' j ' + (m % 60) + ' mnt';
  return Math.floor(h / 24) + ' hr ' + (h % 24) + ' j';
}
const RP_LABEL = { ...STATUS_LABEL, low: 'Rendah', normal: 'Normal', high: 'Tinggi', urgent: 'Mendesak' };

function rpTile(label, value, sub) {
  return el('div', { class: 'rp-tile' }, el('div', { class: 'rp-val' }, String(value)), el('div', { class: 'rp-lbl' }, label), sub ? el('div', { class: 'hint' }, sub) : null);
}
function rpBars(title, rows, labelMap) {
  const max = Math.max(1, ...rows.map((r) => r.count));
  return el('div', { class: 'rp-card' }, el('div', { class: 'sec-title' }, title),
    ...(rows.length ? rows.map((r) => el('div', { class: 'rp-row' },
      el('span', { class: 'rp-key', title: labelMap ? (labelMap[r.key] || r.key) : r.key }, labelMap ? (labelMap[r.key] || r.key) : r.key),
      el('span', { class: 'rp-bar' }, el('i', { style: 'width:' + Math.max(2, (r.count / max) * 100) + '%' })),
      el('span', { class: 'rp-n' }, r.count))) : [el('div', { class: 'hint' }, 'Tidak ada data')]));
}

let rpSeq = 0;
async function loadReport() {
  if (!rp.from) setRange('30');
  const seq = ++rpSeq, body = $('#rp-body');
  body.replaceChildren(el('p', { class: 'hint', style: 'padding:16px' }, 'Memuat…'));
  try {
    const d = await api('/api/reports/summary?' + new URLSearchParams({ from: rp.from, to: rp.to }));
    if (seq !== rpSeq) return;
    const fr = d.first_response, rs = d.resolution;
    const perDay = el('div', { class: 'rp-card rp-wide' }, el('div', { class: 'sec-title' }, 'Tiket dibuat per hari'),
      d.per_day.length ? el('div', { class: 'rp-days' }, ...d.per_day.map((r) => {
        const max = Math.max(1, ...d.per_day.map((x) => x.count));
        return el('div', { class: 'rp-day', title: r.key + ': ' + r.count }, el('i', { style: 'height:' + Math.max(4, (r.count / max) * 100) + '%' }), el('span', {}, r.key.slice(8)));
      })) : el('div', { class: 'hint' }, 'Tidak ada data'));
    const agents = el('div', { class: 'rp-card rp-wide' }, el('div', { class: 'sec-title' }, 'Beban agen & NOC'),
      d.agents.length ? el('table', { class: 'rp-table' },
        el('thead', {}, el('tr', {}, ...['Nama', 'Peran', 'Dibuat', 'Ditangani', 'Diselesaikan', 'Eskalasi', 'Chat privat'].map((h) => el('th', {}, h)))),
        el('tbody', {}, ...d.agents.map((a) => el('tr', {}, el('td', {}, a.name), el('td', {}, a.role === 'noc' ? 'NOC' : a.role === 'admin' ? 'Admin' : 'Helpdesk'),
          ...[a.created, a.assigned, a.resolved, a.escalated, a.thread].map((n) => el('td', { class: 'num' }, n)))))) : el('div', { class: 'hint' }, 'Tidak ada aktivitas'));
    body.replaceChildren(
      el('div', { class: 'rp-tiles' },
        rpTile('Tiket dibuat', d.created), rpTile('Masih aktif', d.still_active), rpTile('Pernah dieskalasi', d.escalated),
        rpTile('Respons pertama (median)', fmtDur(fr.p50_sec), fr.n ? `rata-rata ${fmtDur(fr.avg_sec)} · P90 ${fmtDur(fr.p90_sec)} · ${fr.n} tiket` : 'belum ada'),
        rpTile('Waktu selesai (median)', fmtDur(rs.p50_sec), rs.n ? `rata-rata ${fmtDur(rs.avg_sec)} · P90 ${fmtDur(rs.p90_sec)} · ${rs.n} tiket` : 'belum ada')),
      el('p', { class: 'hint rp-note' }, 'Tiket yang dibuat pada periode ini. Respons pertama = sampai tiket mulai ditangani/dieskalasi; waktu selesai = sampai pertama kali ditandai selesai/ditutup.'),
      perDay,
      el('div', { class: 'rp-grid' }, rpBars('Per status', d.by_status, RP_LABEL), rpBars('Per prioritas', d.by_priority, RP_LABEL),
        rpBars('Per kategori', d.by_category), rpBars('Per pelanggan', d.by_customer), rpBars('Per layanan', d.by_service)),
      agents);
  } catch (err) { if (seq === rpSeq) body.replaceChildren(el('p', { class: 'hint', style: 'padding:16px' }, err.message)); }
}

// ---------- Fase 7: Analisa AI ----------
async function loadFeatures() {
  if (isNOC()) return;
  try { state.features = await api('/api/features'); } catch { state.features = {}; }
  $('#analyze').hidden = !(state.features && state.features.ai);
  $('#app').classList.toggle('send-disabled', !(state.features && state.features.send));
  $('#app').classList.toggle('mode-personal', isPersonal());
  if (isPersonal() && ['tickets', 'services', 'reports'].includes(state.tab)) setTab('all');
}
$('#analyze').addEventListener('click', () => {
  if (!state.cur) return;
  const f = state.cal.from, t = state.cal.to;
  $('#a-scope').textContent = (state.cur.name || jidNumber(state.cur.jid)) + ' · ' + (f || t ? (f || '…') + ' s/d ' + (t || '…') : 'semua pesan (maks 5000 terlama)');
  $('#a-result').hidden = true; $('#a-result').textContent = '';
  $('#a-copy').hidden = true; $('#a-error').textContent = '';
  $('#adlg').showModal();
  $('#a-focus').focus();
});
$('#a-run').addEventListener('click', async () => {
  if (!state.cur) return;
  const btn = $('#a-run'), chat = state.cur;
  btn.disabled = true; btn.textContent = 'Menganalisa…';
  $('#a-error').textContent = ''; $('#a-result').hidden = true; $('#a-copy').hidden = true;
  try {
    const r = await api(`/api/chats/${chat.id}/analyze?` + rangeParams(), { method: 'POST', body: { focus: $('#a-focus').value.trim() } });
    $('#a-result').textContent = r.analysis;
    $('#a-result').hidden = false; $('#a-copy').hidden = false;
    if (r.truncated) $('#a-error').textContent = 'Percakapan terlalu panjang; hanya sebagian yang dianalisa. Persempit rentang tanggal.';
  } catch (err) { $('#a-error').textContent = err.message; }
  finally { btn.disabled = false; btn.textContent = 'Analisa'; }
});
$('#a-copy').addEventListener('click', async () => {
  try { await navigator.clipboard.writeText($('#a-result').textContent); toast('Hasil disalin'); } catch { toast('Salin manual dari kotak hasil'); }
});
$('#a-close').addEventListener('click', () => $('#adlg').close());

// ---------- realtime (WebSocket) ----------
// ---------- notifikasi pesan masuk (suara, desktop, badge judul tab) ----------
// Seperti WA Web: berjalan selama tab WATI terbuka (boleh di latar belakang).
var BASE_TITLE = document.title; // var: dipakai showLogin yang bisa terpanggil sebelum baris ini dieksekusi
const notifyPref = {
  get sound() { try { return localStorage.getItem('wa_pref_sound') !== '0'; } catch { return true; } },
  set sound(v) { try { localStorage.setItem('wa_pref_sound', v ? '1' : '0'); } catch { /* abaikan */ } },
  get soundLoop() { try { return localStorage.getItem('wa_pref_sound_loop') === '1'; } catch { return false; } },
  set soundLoop(v) { try { localStorage.setItem('wa_pref_sound_loop', v ? '1' : '0'); } catch { /* abaikan */ } },
  get ringtone() { try { return localStorage.getItem('wa_pref_ringtone') || 'ding'; } catch { return 'ding'; } },
  set ringtone(v) { try { localStorage.setItem('wa_pref_ringtone', v || 'ding'); } catch { /* abaikan */ } },
  get desktop() { try { return localStorage.getItem('wa_pref_desktop') === '1'; } catch { return false; } },
  set desktop(v) { try { localStorage.setItem('wa_pref_desktop', v ? '1' : '0'); } catch { /* abaikan */ } },
};
var notifySnap = null; // Map chat.id -> last_message_at; null = belum ada baseline (tanpa notifikasi)
let notifyTimer = null;
let audioCtx = null;

function ensureAudioCtx() {
  audioCtx = audioCtx || new (window.AudioContext || window.webkitAudioContext)();
  if (audioCtx.state === 'suspended') audioCtx.resume().catch(() => {});
  return audioCtx;
}

// ---- IndexedDB untuk menyimpan file ringtone kustom (audio / MIDI) ----
const ringtoneDB = (() => {
  const DB_NAME = 'wa_ringtone_db', STORE = 'tones', KEY = 'custom';
  function open() {
    return new Promise((resolve, reject) => {
      if (!window.indexedDB) return reject(new Error('IndexedDB tidak didukung'));
      const req = indexedDB.open(DB_NAME, 1);
      req.onupgradeneeded = () => {
        if (!req.result.objectStoreNames.contains(STORE)) req.result.createObjectStore(STORE);
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error || new Error('Gagal membuka IndexedDB'));
    });
  }
  return {
    async save(name, mime, buffer) {
      const db = await open();
      return new Promise((resolve, reject) => {
        const tx = db.transaction(STORE, 'readwrite');
        tx.objectStore(STORE).put({ name, mime, buffer }, KEY);
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error);
      });
    },
    async load() {
      const db = await open();
      return new Promise((resolve, reject) => {
        const tx = db.transaction(STORE, 'readonly');
        const req = tx.objectStore(STORE).get(KEY);
        req.onsuccess = () => resolve(req.result || null);
        req.onerror = () => reject(req.error);
      });
    },
  };
})();

let customToneCache = null; // { name, mime, buffer, isMidi, url }
async function getCustomTone() {
  if (customToneCache) return customToneCache;
  try {
    const rec = await ringtoneDB.load();
    if (!rec || !rec.buffer) return null;
    const isMidi = /\.midi?$/i.test(rec.name || '') || /midi/i.test(rec.mime || '');
    customToneCache = {
      name: rec.name || 'Audio kustom',
      mime: rec.mime || 'audio/mpeg',
      buffer: rec.buffer,
      isMidi,
      url: isMidi ? '' : URL.createObjectURL(new Blob([rec.buffer], { type: rec.mime || 'audio/mpeg' })),
    };
    return customToneCache;
  } catch {
    return null;
  }
}

// ---- Parser & player MIDI sederhana (SMF Type 0/1) via Web Audio ----
function parseMidiNotes(buf) {
  const dv = new DataView(buf);
  const u8 = new Uint8Array(buf);
  let pos = 0;
  const readStr = (n) => {
    let s = '';
    for (let i = 0; i < n && pos + i < u8.length; i++) s += String.fromCharCode(u8[pos + i]);
    pos += n;
    return s;
  };
  const readVLQ = (end) => {
    let val = 0;
    while (pos < end) {
      const b = u8[pos++];
      val = (val << 7) | (b & 0x7f);
      if ((b & 0x80) === 0) break;
    }
    return val;
  };
  if (readStr(4) !== 'MThd') throw new Error('Header MIDI tidak valid');
  const hdrLen = dv.getUint32(pos); pos += 4;
  pos += 2; // format
  const nTracks = dv.getUint16(pos); pos += 2;
  const division = dv.getUint16(pos); pos += 2;
  if (hdrLen > 6) pos += hdrLen - 6;
  const tpq = (division & 0x8000) ? 480 : (division || 480);

  const tempos = [{ tick: 0, usPerQ: 500000 }];
  const rawNotes = [];
  for (let tr = 0; tr < nTracks && pos + 8 <= u8.length; tr++) {
    if (readStr(4) !== 'MTrk') break;
    const trLen = dv.getUint32(pos); pos += 4;
    const trEnd = Math.min(u8.length, pos + trLen);
    let tick = 0, runStatus = 0;
    const active = new Map();
    while (pos < trEnd) {
      tick += readVLQ(trEnd);
      let st = u8[pos];
      if (st < 0x80) {
        st = runStatus;
      } else {
        pos++;
        if (st < 0xf0) runStatus = st;
      }
      if (st === 0xff) {
        const metaType = u8[pos++];
        const len = readVLQ(trEnd);
        if (metaType === 0x51 && len === 3 && pos + 3 <= trEnd) {
          const us = (u8[pos] << 16) | (u8[pos + 1] << 8) | u8[pos + 2];
          tempos.push({ tick, usPerQ: us });
        }
        pos += len;
      } else if (st === 0xf0 || st === 0xf7) {
        const len = readVLQ(trEnd);
        pos += len;
      } else {
        const cmd = st & 0xf0, ch = st & 0x0f;
        if (cmd === 0xc0 || cmd === 0xd0) {
          pos += 1;
        } else {
          const d1 = u8[pos++], d2 = u8[pos++];
          if (cmd === 0x90 && d2 > 0) {
            if (ch !== 9) active.set(ch + ':' + d1, { tick, note: d1, vel: d2 });
          } else if (cmd === 0x80 || (cmd === 0x90 && d2 === 0)) {
            const key = ch + ':' + d1;
            const on = active.get(key);
            if (on) {
              active.delete(key);
              rawNotes.push({ startTick: on.tick, endTick: Math.max(on.tick + 1, tick), note: on.note, vel: on.vel });
            }
          }
        }
      }
    }
    pos = trEnd;
  }

  tempos.sort((a, b) => a.tick - b.tick);
  const tickToSec = (t) => {
    let sec = 0, lastTick = 0, us = 500000;
    for (const tm of tempos) {
      if (tm.tick >= t) break;
      sec += ((tm.tick - lastTick) / tpq) * (us / 1e6);
      lastTick = tm.tick;
      us = tm.usPerQ;
    }
    return sec + ((t - lastTick) / tpq) * (us / 1e6);
  };
  return rawNotes.map((n) => {
    const start = tickToSec(n.startTick);
    const dur = Math.max(0.05, Math.min(4, tickToSec(n.endTick) - start));
    return { start, dur, note: n.note, vel: n.vel };
  }).filter((n) => n.start < 60);
}

const ringtoneCtl = {
  playing: false,
  hasUnread: false,
  loopTimer: null,
  endTimer: null,
  activeStop: null,
};

function stopRingtone(clearLoop = true) {
  if (clearLoop) {
    clearTimeout(ringtoneCtl.loopTimer);
    ringtoneCtl.loopTimer = null;
  }
  clearTimeout(ringtoneCtl.endTimer);
  ringtoneCtl.endTimer = null;
  if (ringtoneCtl.activeStop) {
    try { ringtoneCtl.activeStop(); } catch { /* abaikan */ }
    ringtoneCtl.activeStop = null;
  }
  ringtoneCtl.playing = false;
}

function playSynthTone(kind, onDone) {
  const ctx = ensureAudioCtx();
  const t0 = ctx.currentTime;
  const nodes = [];
  let totalDur = 0.4;

  const scheduleTone = (freq, startOff, dur, type = 'sine', peak = 0.18, endFreq = null) => {
    const o = ctx.createOscillator(), g = ctx.createGain();
    o.type = type;
    o.frequency.setValueAtTime(freq, t0 + startOff);
    if (endFreq) o.frequency.linearRampToValueAtTime(endFreq, t0 + startOff + dur);
    g.gain.setValueAtTime(0.0001, t0 + startOff);
    g.gain.exponentialRampToValueAtTime(peak, t0 + startOff + Math.min(0.03, dur * 0.2));
    g.gain.exponentialRampToValueAtTime(0.0001, t0 + startOff + dur);
    o.connect(g).connect(ctx.destination);
    o.start(t0 + startOff);
    o.stop(t0 + startOff + dur + 0.02);
    nodes.push(o);
    totalDur = Math.max(totalDur, startOff + dur + 0.05);
  };

  if (kind === 'siren') {
    for (let i = 0; i < 2; i++) {
      scheduleTone(620, i * 0.8, 0.4, 'sawtooth', 0.12, 1180);
      scheduleTone(1180, i * 0.8 + 0.4, 0.4, 'sawtooth', 0.12, 620);
    }
  } else if (kind === 'bell') {
    [[523.25, 0], [659.25, 0.11], [783.99, 0.22], [1046.5, 0.34]].forEach(([f, d]) => {
      scheduleTone(f, d, 0.35, 'triangle', 0.2);
    });
  } else if (kind === 'alarm') {
    for (let i = 0; i < 4; i++) {
      scheduleTone(980, i * 0.18, 0.11, 'square', 0.1);
    }
  } else if (kind === 'nokia') {
    const seq = [
      [1318.5, 0, 0.12], [1174.7, 0.13, 0.12], [740, 0.26, 0.22], [830.6, 0.5, 0.22],
      [1108.7, 0.74, 0.12], [987.8, 0.87, 0.12], [587.3, 1.0, 0.22], [659.3, 1.24, 0.22],
      [987.8, 1.48, 0.12], [880, 1.61, 0.12], [554.4, 1.74, 0.22], [659.3, 1.98, 0.22], [880, 2.22, 0.4],
    ];
    seq.forEach(([f, d, len]) => scheduleTone(f, d, len, 'triangle', 0.16));
  } else {
    [[880, 0], [1175, 0.12]].forEach(([f, d]) => scheduleTone(f, d, 0.2, 'sine', 0.18));
  }

  ringtoneCtl.activeStop = () => nodes.forEach((n) => { try { n.stop(); } catch { /* abaikan */ } });
  ringtoneCtl.endTimer = setTimeout(onDone, Math.ceil(totalDur * 1000));
}

async function playRingtone(forceTest = false) {
  if (ringtoneCtl.playing) {
    if (!forceTest) return; // hindari 2 ringtone berbunyi bersamaan saat ada >1 pesan masuk
    stopRingtone(true);
  }
  ringtoneCtl.playing = true;
  clearTimeout(ringtoneCtl.loopTimer);

  const finish = () => {
    ringtoneCtl.playing = false;
    ringtoneCtl.activeStop = null;
    if (!forceTest && notifyPref.sound && notifyPref.soundLoop && ringtoneCtl.hasUnread) {
      ringtoneCtl.loopTimer = setTimeout(() => {
        if (notifyPref.sound && notifyPref.soundLoop && ringtoneCtl.hasUnread) playRingtone(false);
      }, 650);
    }
  };

  try {
    const kind = notifyPref.ringtone;
    if (kind === 'custom') {
      const ct = await getCustomTone();
      if (ct && ct.isMidi) {
        const notes = parseMidiNotes(ct.buffer);
        if (!notes.length) throw new Error('File MIDI tidak memiliki nada');
        const ctx = ensureAudioCtx();
        const t0 = ctx.currentTime;
        const nodes = [];
        let maxEnd = 0.5;
        for (const n of notes) {
          const o = ctx.createOscillator(), g = ctx.createGain();
          o.type = 'triangle';
          o.frequency.value = 440 * Math.pow(2, (n.note - 69) / 12);
          const peak = Math.max(0.04, Math.min(0.18, (n.vel / 127) * 0.18));
          g.gain.setValueAtTime(0.0001, t0 + n.start);
          g.gain.exponentialRampToValueAtTime(peak, t0 + n.start + 0.015);
          g.gain.exponentialRampToValueAtTime(0.0001, t0 + n.start + n.dur);
          o.connect(g).connect(ctx.destination);
          o.start(t0 + n.start);
          o.stop(t0 + n.start + n.dur + 0.02);
          nodes.push(o);
          maxEnd = Math.max(maxEnd, n.start + n.dur + 0.05);
        }
        ringtoneCtl.activeStop = () => nodes.forEach((n) => { try { n.stop(); } catch { /* abaikan */ } });
        ringtoneCtl.endTimer = setTimeout(finish, Math.ceil(maxEnd * 1000));
        return;
      }
      if (ct && ct.url) {
        const aud = new Audio(ct.url);
        aud.onended = finish;
        aud.onerror = finish;
        ringtoneCtl.activeStop = () => { aud.pause(); aud.currentTime = 0; };
        await aud.play();
        return;
      }
    }
    playSynthTone(kind, finish);
  } catch {
    playSynthTone('ding', finish);
  }
}

function syncUnreadRingtoneState(chats) {
  const anyUnread = (chats || []).some((c) => !c.is_muted && !c.is_archived && ((c.unread || 0) > 0 || !!c.marked_unread));
  ringtoneCtl.hasUnread = anyUnread;
  if (!anyUnread || !notifyPref.sound) {
    stopRingtone(true);
  } else if (notifyPref.sound && notifyPref.soundLoop && !ringtoneCtl.playing && !ringtoneCtl.loopTimer) {
    playRingtone(false);
  }
}

// Browser baru mengizinkan suara setelah ada interaksi pengguna.
document.addEventListener('click', () => {
  try { ensureAudioCtx(); } catch { /* abaikan */ }
}, { once: true });

function updateTitleBadge(chats) {
  const n = chats.filter((c) => !c.is_muted && !c.is_archived).reduce((a, c) => a + (c.wa_unread || 0), 0);
  document.title = n > 0 ? `(${n > 99 ? '99+' : n}) ${BASE_TITLE}` : BASE_TITLE;
}

async function checkIncomingNotify() {
  if (isNOC()) return;
  let data;
  try { data = await api('/api/chats?limit=50'); } catch { return; }
  const chats = data.chats || [];
  updateTitleBadge(chats);
  syncUnreadRingtoneState(chats);
  const prev = notifySnap;
  notifySnap = new Map(chats.map((c) => [c.id, c.last_message_at || '']));
  if (!prev) return; // pemuatan pertama = baseline

  const fresh = chats.filter((c) => {
    const before = prev.get(c.id);
    const isNew = before === undefined ? !!c.last_message_at : (c.last_message_at || '') > before;
    return isNew && !c.last_from_me && !c.is_muted && !c.is_archived;
  });
  if (!fresh.length) return;
  const focused = document.hasFocus() && !document.hidden;
  const relevant = fresh.filter((c) => !(focused && state.cur && state.cur.id === c.id));
  if (!relevant.length) return;

  if (notifyPref.sound) playRingtone(false);
  if (notifyPref.desktop && !focused && 'Notification' in window && Notification.permission === 'granted') {
    relevant.slice(0, 3).forEach((c) => {
      try {
        const n = new Notification(chatTitle(c), { body: previewText(c) || 'Pesan baru', tag: 'chat-' + c.id, icon: '/favicon.svg' });
        n.onclick = () => { window.focus(); openChat(c); n.close(); };
      } catch { /* abaikan */ }
    });
  }
}
function scheduleIncomingNotify() {
  clearTimeout(notifyTimer);
  notifyTimer = setTimeout(checkIncomingNotify, 500);
}
// Pengaturan di Settings -> Notifications
(function initNotifyPrefs() {
  const snd = $('#pref-sound'), sndLoop = $('#pref-sound-loop'), dsk = $('#pref-desktop');
  const selTone = $('#pref-ringtone'), fileTone = $('#pref-ringtone-file');
  const btnUp = $('#pref-ringtone-upload'), btnTest = $('#pref-ringtone-test'), btnStop = $('#pref-ringtone-stop');
  const lblTone = $('#pref-ringtone-name');

  if (snd) {
    snd.checked = notifyPref.sound;
    snd.addEventListener('change', () => {
      notifyPref.sound = snd.checked;
      if (snd.checked) playRingtone(true);
      else stopRingtone(true);
    });
  }
  if (sndLoop) {
    sndLoop.checked = notifyPref.soundLoop;
    sndLoop.addEventListener('change', () => {
      notifyPref.soundLoop = sndLoop.checked;
      syncUnreadRingtoneState(state.chats);
    });
  }
  if (selTone) {
    selTone.value = notifyPref.ringtone;
    selTone.addEventListener('change', () => {
      notifyPref.ringtone = selTone.value;
      playRingtone(true);
    });
  }
  getCustomTone().then((ct) => {
    if (lblTone && ct) lblTone.textContent = ct.name;
  });
  if (btnUp && fileTone) {
    btnUp.addEventListener('click', () => fileTone.click());
    fileTone.addEventListener('change', async (e) => {
      const f = e.target.files && e.target.files[0];
      e.target.value = '';
      if (!f) return;
      if (f.size > 10 * 1024 * 1024) { toast('Ukuran audio maks 10MB'); return; }
      try {
        const buf = await f.arrayBuffer();
        await ringtoneDB.save(f.name, f.type || 'audio/mpeg', buf);
        if (customToneCache && customToneCache.url) URL.revokeObjectURL(customToneCache.url);
        customToneCache = null;
        notifyPref.ringtone = 'custom';
        if (selTone) selTone.value = 'custom';
        if (lblTone) lblTone.textContent = f.name;
        toast('Nada dering disimpan: ' + f.name);
        playRingtone(true);
      } catch (err) {
        toast(err.message || 'Gagal menyimpan nada dering');
      }
    });
  }
  if (btnTest) btnTest.addEventListener('click', () => playRingtone(true));
  if (btnStop) btnStop.addEventListener('click', () => stopRingtone(true));

  if (dsk) {
    dsk.checked = notifyPref.desktop && 'Notification' in window && Notification.permission === 'granted';
    dsk.addEventListener('change', async () => {
      if (!dsk.checked) { notifyPref.desktop = false; return; }
      if (!('Notification' in window)) { dsk.checked = false; toast('Browser ini tidak mendukung notifikasi'); return; }
      let perm = Notification.permission;
      if (perm === 'default') perm = await Notification.requestPermission();
      if (perm !== 'granted') { dsk.checked = false; notifyPref.desktop = false; toast('Izin notifikasi ditolak di browser'); return; }
      notifyPref.desktop = true;
    });
  }
  window.addEventListener('focus', () => { if (notifySnap) scheduleIncomingNotify(); });
})();

function handleRealtimeEvent(ev) {
  if (ev.type === 'message' || ev.type === 'chats' || ev.type === 'updated') refreshChatsSoon();
  if (ev.type === 'message') scheduleIncomingNotify();
  if ((ev.type === 'chats' || ev.type === 'updated') && state.cur && ev.chat_id === state.cur.id) syncWAReadState();
  if (ev.type === 'message' && state.cur && ev.chat_id === state.cur.id) appendNew();
  if (ev.type === 'media' && state.cur && ev.chat_id === state.cur.id) patchMessage(ev.message_id);
  if (ev.type === 'updated' && state.cur && ev.chat_id === state.cur.id) {
    if (ev.message_id) patchMessage(ev.message_id);
    else if (ev.ticket_id) {
      state.msgs.filter((m) => (m.tickets || []).some((t) => t.id === ev.ticket_id) || (m.end_tickets || []).some((t) => t.id === ev.ticket_id)).forEach((m) => patchMessage(m.id));
    }
  }
  if (ev.type === 'services') {
    if (state.tab === 'services') loadServicesSoon();
    if (state.tk && !$('#info').hidden) refreshTicket();
  }
  if (ev.type === 'tickets') {
    if (state.tab === 'tickets') loadTicketsSoon();
    loadTicketDot();
    if (state.tk && ev.ticket_id === state.tk.id && !$('#info').hidden) refreshTicket();
  }
  if (ev.type === 'thread') {
    loadTicketDot();
    if (state.tab === 'tickets') loadTicketsSoon();
    if (state.tk && ev.ticket_id === state.tk.id && !$('#info').hidden) {
      if (state.tkTab === 'thread') appendThread(); else refreshTicket();
    }
  }
}

function scheduleWSReconnect(immediate = false) {
  if (!state.me) return;
  clearTimeout(state.wsTimer);
  const delay = immediate ? 50 : (state.wsDelay || 1000);
  if (!immediate) state.wsDelay = Math.min(delay * 2, 10000);
  else state.wsDelay = 1000;
  state.wsTimer = setTimeout(connectEvents, delay);
  scheduleWSProbe();
}

function scheduleWSProbe() {
  if (state.wsProbeTimer || !state.me) return;
  state.wsProbeTimer = setTimeout(async () => {
    state.wsProbeTimer = null;
    if (!state.me || (state.ws && state.ws.readyState === WebSocket.OPEN)) return;
    try {
      const res = await fetch('/api/me', { credentials: 'same-origin', cache: 'no-store' });
      if (res.status === 401) { showLogin(); return; }
      if (res.ok) {
        state.wsDelay = 1000;
        connectEvents();
        return;
      }
    } catch { /* server masih mati/restart */ }
    scheduleWSProbe();
  }, 3000);
}

function connectEvents() {
  if (isUnloading) return;
  clearWSTimers();
  if (state.ws) { const old = state.ws; state.ws = null; try { old.close(); } catch {} }
  if (!state.me) return;

  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  let ws;
  try {
    ws = new WebSocket(`${proto}//${location.host}/api/ws`);
  } catch {
    showWSStatusSoon(1500);
    scheduleWSReconnect(false);
    return;
  }
  state.ws = ws;

  // Batasi fase CONNECTING maksimal 8 detik agar koneksi macet segera diulang.
  state.wsConnectTimer = setTimeout(() => {
    if (state.ws !== ws || ws.readyState !== WebSocket.CONNECTING) return;
    state.ws = null;
    try { ws.close(); } catch {}
    showWSStatusSoon(0);
    scheduleWSReconnect(false);
  }, 8000);

  ws.onopen = () => {
    if (state.ws !== ws) return;
    clearWSTimers();
    state.wsDelay = 1000;
    hideWSStatus();
    if (!isNOC()) loadChats().catch(() => {});
    checkIncomingNotify(); // baseline pertama; saat tersambung ulang, menotifikasi pesan yang terlewat
    if (state.tab === 'tickets') loadTickets();
    if (state.cur) appendNew();
    if (state.tk && !$('#info').hidden) refreshTicket();
    loadTicketDot();
  };
  ws.onmessage = (e) => {
    if (state.ws !== ws) return;
    let ev;
    try { ev = JSON.parse(e.data); } catch { return; }
    handleRealtimeEvent(ev);
  };
  ws.onerror = () => {
    if (state.ws !== ws) return;
    try { ws.close(); } catch {}
  };
  ws.onclose = () => {
    if (state.ws !== ws) return;
    clearTimeout(state.wsConnectTimer);
    state.wsConnectTimer = null;
    state.ws = null;
    if (!state.me || isUnloading) return;
    showWSStatusSoon(2000);
    scheduleWSReconnect(false);
  };
}

$('#ws-retry').addEventListener('click', () => {
  if (!state.me) return;
  state.wsDelay = 1000;
  hideWSStatus();
  connectEvents();
});
window.addEventListener('online', () => {
  if (state.me && (!state.ws || state.ws.readyState !== WebSocket.OPEN)) {
    state.wsDelay = 1000;
    connectEvents();
  }
});
document.addEventListener('visibilitychange', () => {
  if (document.hidden) return;
  if (state.me && (!state.ws || state.ws.readyState !== WebSocket.OPEN)) {
    state.wsDelay = 1000;
    connectEvents();
  }
  if (state.tab === 'settings' && !state.currentSettingsStage && isAdmin()) {
    loadSystemStatus(true);
  }
});

// ---------- pengaturan sistem (admin) ----------
const DEFAULT_NAV_LOGO = '/favicon.svg';

function applyNavLogo(url) {
  const img = $('#nav-logo-img');
  if (!img) return;
  const val = String(url || '').trim() || DEFAULT_NAV_LOGO;
  img.onerror = () => {
    if (img.getAttribute('src') !== DEFAULT_NAV_LOGO) img.src = DEFAULT_NAV_LOGO;
  };
  img.src = val;
}

function setLogoPreview(url) {
  const prev = $('#set-logo-preview');
  if (!prev) return;
  const val = String(url || '').trim() || DEFAULT_NAV_LOGO;
  prev.onerror = () => {
    if (prev.getAttribute('src') !== DEFAULT_NAV_LOGO) prev.src = DEFAULT_NAV_LOGO;
  };
  prev.src = val;
}

function readLogoFileAsDataURL(file) {
  return new Promise((resolve, reject) => {
    if (file.type === 'image/svg+xml' || file.size <= 150 * 1024) {
      const fr = new FileReader();
      fr.onload = () => resolve(String(fr.result || ''));
      fr.onerror = () => reject(new Error('Gagal membaca gambar'));
      fr.readAsDataURL(file);
      return;
    }
    const objUrl = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(objUrl);
      const maxDim = 256;
      const scale = Math.min(1, maxDim / Math.max(img.width || 1, img.height || 1));
      const w = Math.max(1, Math.round((img.width || maxDim) * scale));
      const h = Math.max(1, Math.round((img.height || maxDim) * scale));
      const canvas = document.createElement('canvas');
      canvas.width = w;
      canvas.height = h;
      canvas.getContext('2d').drawImage(img, 0, 0, w, h);
      resolve(canvas.toDataURL('image/png'));
    };
    img.onerror = () => {
      URL.revokeObjectURL(objUrl);
      reject(new Error('File bukan gambar yang valid'));
    };
    img.src = objUrl;
  });
}

$('#set-logo').addEventListener('input', (e) => setLogoPreview(e.target.value));
$('#set-logo-pick').addEventListener('click', () => $('#set-logo-file').click());
$('#set-logo-reset').addEventListener('click', () => {
  $('#set-logo').value = '';
  setLogoPreview('');
});
$('#set-logo-file').addEventListener('change', async (e) => {
  const file = e.target.files && e.target.files[0];
  e.target.value = '';
  if (!file) return;
  try {
    const dataUrl = await readLogoFileAsDataURL(file);
    $('#set-logo').value = dataUrl;
    setLogoPreview(dataUrl);
  } catch (err) {
    $('#set-error').textContent = err.message || 'Gagal memuat gambar';
  }
});

$('#settings-btn').addEventListener('click', async () => {
  $('#set-error').textContent = '';
  $('#set-send-note').hidden = !!(state.features && state.features.send);
  $('#setdlg').showModal();
  try {
    const st = await api('/api/settings');
    $('#set-unread').value = st.unread_mode || 'shared';
    $('#set-receipt').value = st.read_receipt_mode || 'on_reply';
    $('#set-logo').value = st.nav_logo || '';
    setLogoPreview(st.nav_logo || '');
  } catch (err) { $('#set-error').textContent = err.message; }
});
$('#set-cancel').addEventListener('click', () => $('#setdlg').close());
$('#setform').addEventListener('submit', async (e) => {
  e.preventDefault();
  const btn = $('#set-ok');
  btn.disabled = true;
  $('#set-error').textContent = '';
  try {
    const saved = await api('/api/settings', {
      method: 'PUT',
      body: {
        unread_mode: $('#set-unread').value,
        read_receipt_mode: $('#set-receipt').value,
        nav_logo: $('#set-logo').value.trim(),
      },
    });
    applyNavLogo(saved && saved.nav_logo);
    $('#setdlg').close();
    toast('Pengaturan disimpan');
    loadChats().catch(() => {});
  } catch (err) { $('#set-error').textContent = err.message; }
  finally { btn.disabled = false; }
});

// ---------- impor riwayat WhatsApp ZIP (admin) ----------
let importPollTimer = null;

function renderImportStatus(st) {
  if (!st || st.status === 'idle') {
    $('#import-form-body').hidden = false;
    $('#import-progress-area').hidden = true;
    $('#import-submit-btn').hidden = false;
    $('#import-submit-btn').disabled = false;
    $('#import-submit-btn').textContent = 'Mulai Impor';
    $('#import-cancel-btn').textContent = 'Batal';
    return;
  }

  $('#import-form-body').hidden = true;
  $('#import-progress-area').hidden = false;
  $('#import-stage-badge').textContent = st.stage || st.status;
  $('#import-status-msg').textContent = st.message || 'Memproses...';
  $('#import-progress-bar').style.width = Math.min(100, Math.max(0, st.progress || 0)) + '%';
  $('#stat-proc').textContent = (st.processed || 0).toLocaleString();
  $('#stat-ins').textContent = (st.inserted || 0).toLocaleString();
  $('#stat-dup').textContent = (st.duplicates || 0).toLocaleString();
  $('#stat-media').textContent = (st.media_attached || 0).toLocaleString();

  if (st.status === 'completed') {
    $('#import-submit-btn').hidden = true;
    $('#import-cancel-btn').textContent = 'Selesai';
    stopImportPoll();
    loadChats().catch(() => {});
  } else if (st.status === 'failed' || st.status === 'cancelled') {
    $('#import-error').textContent = st.error || st.message || 'Proses gagal';
    $('#import-submit-btn').hidden = false;
    $('#import-submit-btn').disabled = false;
    $('#import-submit-btn').textContent = 'Coba Lagi';
    $('#import-cancel-btn').textContent = 'Tutup';
    stopImportPoll();
  } else {
    // running
    $('#import-submit-btn').hidden = true;
    $('#import-cancel-btn').textContent = 'Batal / Hentikan';
  }
}

async function pollImportStatus() {
  try {
    const st = await api('/api/admin/import-wa/status');
    renderImportStatus(st);
    if (st && st.status === 'running') {
      importPollTimer = setTimeout(pollImportStatus, 1000);
    }
  } catch (err) {
    console.error('poll import error', err);
  }
}

function stopImportPoll() {
  if (importPollTimer) {
    clearTimeout(importPollTimer);
    importPollTimer = null;
  }
}

$('#import-btn').addEventListener('click', async () => {
  $('#import-error').textContent = '';
  $('#import-dlg').showModal();
  stopImportPoll();
  await pollImportStatus();
});

$('#import-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const zipPath = $('#import-path').value.trim();
  const keyHex = $('#import-key').value.trim();
  const since = $('#import-since').value;
  const until = $('#import-until').value;

  if (!zipPath || !keyHex) {
    $('#import-error').textContent = 'Path file ZIP dan Kunci 64-Hex wajib diisi.';
    return;
  }

  $('#import-error').textContent = '';
  $('#import-submit-btn').disabled = true;

  try {
    const res = await api('/api/admin/import-wa', {
      method: 'POST',
      body: { zip_path: zipPath, key_hex: keyHex, since, until },
    });
    renderImportStatus(res);
    stopImportPoll();
    pollImportStatus();
  } catch (err) {
    $('#import-error').textContent = err.message || 'Gagal memulai import';
    $('#import-submit-btn').disabled = false;
  }
});

$('#import-cancel-btn').addEventListener('click', async () => {
  const btnTxt = $('#import-cancel-btn').textContent;
  if (btnTxt === 'Batal / Hentikan') {
    if (confirm('Yakin ingin membatalkan proses import ini?')) {
      try {
        await api('/api/admin/import-wa/cancel', { method: 'POST' });
        stopImportPoll();
        pollImportStatus();
      } catch (err) {
        alert(err.message || 'Gagal membatalkan');
      }
    }
    return;
  }
  stopImportPoll();
  $('#import-dlg').close();
});

// ---------- dashboard status sistem (admin di #settings-stage-empty) ----------
const sysStatus = { date: '', month: '', timer: null, loading: false, data: null, logs: [], logLevel: '', logQuery: '' };

function fmtBytes(n) {
  const b = Number(n || 0);
  if (b < 1024) return b + ' B';
  if (b < 1024 * 1024) return (b / 1024).toFixed(1) + ' KB';
  if (b < 1024 * 1024 * 1024) return (b / (1024 * 1024)).toFixed(1) + ' MB';
  return (b / (1024 * 1024 * 1024)).toFixed(2) + ' GB';
}

function fmtDuration(sec) {
  const s = Math.max(0, Math.floor(Number(sec || 0)));
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (d > 0) return `${d}h ${h}j ${m}m`;
  if (h > 0) return `${h}j ${m}m`;
  if (m > 0) return `${m}m ${s % 60}d`;
  return `${s}d`;
}

function fmtAgo(iso) {
  if (!iso) return 'Belum ada';
  const diff = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000));
  if (diff < 60) return diff + ' detik lalu';
  if (diff < 3600) return Math.floor(diff / 60) + ' menit lalu';
  if (diff < 86400) return Math.floor(diff / 3600) + ' jam lalu';
  return state.fmt.short.format(new Date(iso)) + ' ' + clock(iso);
}

function sysKV(k, v) {
  return el('div', { class: 'sys-kv' }, el('span', { class: 'sys-k' }, k), el('span', { class: 'sys-v' }, v));
}

function sysKPI(val, lbl) {
  return el('div', { class: 'sys-kpi' },
    el('span', { class: 'sys-kpi-val' }, String(val ?? 0)),
    el('span', { class: 'sys-kpi-lbl' }, lbl));
}

function renderSystemCalendar(days, selectedDate) {
  const map = new Map();
  let max = 0;
  (days || []).forEach((d) => {
    map.set(d.key, d.count);
    if (d.count > max) max = d.count;
  });
  const today = todayStr();
  const ym = sysStatus.month || (selectedDate ? selectedDate.slice(0, 7) : today.slice(0, 7));
  sysStatus.month = ym;
  const [y, m] = ym.split('-').map(Number);
  const title = state.fmt.utcMonth.format(new Date(Date.UTC(y, m - 1, 1)));
  const firstDow = (new Date(Date.UTC(y, m - 1, 1)).getUTCDay() + 6) % 7;
  const daysInMonth = new Date(Date.UTC(y, m, 0)).getUTCDate();

  const shiftMonth = (delta) => {
    const dt = new Date(Date.UTC(y, m - 1 + delta, 1));
    sysStatus.month = `${dt.getUTCFullYear()}-${String(dt.getUTCMonth() + 1).padStart(2, '0')}`;
    if (sysStatus.data) renderSystemStatus(sysStatus.data);
  };

  const cells = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min'].map((wd) => el('div', { class: 'cal-wd' }, wd));
  for (let i = 0; i < firstDow; i++) cells.push(el('div', {}));
  for (let day = 1; day <= daysInMonth; day++) {
    const dateStr = `${y}-${String(m).padStart(2, '0')}-${String(day).padStart(2, '0')}`;
    const cnt = map.get(dateStr) || 0;
    const lvl = heatLevel(cnt, max);
    const cls = 'cal-day' + (lvl ? ' lvl-' + lvl : '') + (dateStr === selectedDate ? ' sel-day' : '') + (dateStr === today ? ' today' : '');
    cells.push(el('button', {
      type: 'button',
      class: cls,
      title: `${fmtYMDLabel(dateStr)}: ${cnt ? cnt + ' pesan' : 'tidak ada pesan'}`,
      onclick: () => {
        sysStatus.date = dateStr;
        loadSystemStatus(false);
      },
    }, day));
  }

  return el('div', { class: 'sys-cal-box' },
    el('div', { class: 'cal-head' },
      el('button', { type: 'button', title: 'Bulan sebelumnya', onclick: () => shiftMonth(-1) }, '‹'),
      el('strong', {}, title),
      el('button', { type: 'button', title: 'Bulan berikutnya', onclick: () => shiftMonth(1) }, '›'),
      el('button', {
        type: 'button',
        title: 'Pilih hari ini',
        onclick: () => {
          sysStatus.date = today;
          sysStatus.month = today.slice(0, 7);
          loadSystemStatus(false);
        },
      }, 'Hari ini')),
    el('div', { class: 'cal-grid' }, ...cells),
    el('div', { class: 'cal-legend' },
      el('span', {}, 'Kosong'), el('span', { class: 'cal-swatch', title: '0 pesan' }),
      el('span', {}, 'Sedikit'), el('span', { class: 'cal-swatch lvl-1' }), el('span', { class: 'cal-swatch lvl-2' }),
      el('span', { class: 'cal-swatch lvl-3' }), el('span', { class: 'cal-swatch lvl-4' }), el('span', {}, 'Banyak')),
  );
}

function renderSystemStatus(d) {
  const dash = $('#sys-status-dash');
  if (!dash) return;
  sysStatus.data = d;
  const evo = d.evolution || {};
  const wh = d.webhook || {};
  const sy = d.sync || {};
  const db = d.database || {};
  const md = d.media || {};
  const st = d.stats || {};
  const evoOk = evo.state === 'open';
  const evoCls = evoOk ? 'ok' : (evo.state === 'connecting' ? 'warn' : 'err');
  const evoLabel = !evo.configured ? 'Tidak dikonfigurasi' : (evo.state || 'unknown');

  const syncBadge = sy.running
    ? el('span', { class: 'sys-badge warn' }, 'Berjalan')
    : el('span', { class: 'sys-badge ok' }, 'Idle');

  const readLabel = { on_reply: 'Saat balas', on_open: 'Saat buka', off: 'Mati' }[d.read_receipt_mode] || d.read_receipt_mode || '-';
  const unreadLabel = d.unread_mode === 'per_agent' ? 'Per agen' : 'Bersama (shared)';

  const kpis = [
    sysKPI(st.total, 'Total Pesan'),
    sysKPI(st.incoming, 'Pesan Masuk'),
    sysKPI(st.outgoing_wati, 'Keluar (WATI)'),
    sysKPI(st.outgoing_app, 'Keluar (App WA)'),
    sysKPI(st.media, 'Pesan Media'),
    sysKPI(st.active_chats, 'Chat Aktif'),
    sysKPI(st.active_groups, 'Grup Aktif'),
    sysKPI(st.edited, 'Diedit'),
    sysKPI(st.deleted, 'Dihapus'),
  ];
  if (d.mode === 'business') {
    kpis.push(sysKPI(st.tickets_opened, 'Tiket Dibuka'));
    kpis.push(sysKPI(st.tickets_closed, 'Tiket Ditutup'));
  }

  const isWM = (d.gateway || evo.gateway) === 'whatsmeow';
  const ownerNum = evo.owner_jid ? '+' + jidNumber(evo.owner_jid) : '';

  dash.replaceChildren(
    el('div', { class: 'sys-head' },
      el('div', { class: 'sys-title-wrap' },
        el('span', { class: 'sys-live-dot' + (evoOk ? '' : ' err'), title: 'Auto-refresh tiap 15 detik' }),
        el('h2', {}, 'System Status')),
      el('div', { class: 'sys-head-actions' },
        el('span', { class: 'sys-updated' }, 'Diperbarui ' + clock(d.server_time)),
        el('button', { type: 'button', class: 'secondary', onclick: () => loadSystemStatus(false) }, 'Refresh'),
        el('button', {
          type: 'button',
          class: 'primary',
          onclick: async (e) => {
            const btn = e.currentTarget;
            btn.disabled = true;
            try {
              const res = await api('/api/sync', { method: 'POST', body: {} });
              toast(res.started ? 'Sinkronisasi dimulai' : 'Sinkronisasi sedang berjalan');
              loadSystemStatus(true);
            } catch (err) { toast(err.message); }
            finally { btn.disabled = false; }
          },
        }, 'Sync Sekarang'))),

    el('div', { class: 'sys-grid' },
      el('div', { class: 'sys-card' },
        el('div', { class: 'sys-card-head' },
          el('span', { class: 'sys-card-title' }, 'Koneksi & Heartbeat'),
          el('span', { class: 'sys-badge ' + evoCls }, evoLabel)),
        el('div', { class: 'sys-kv-list' },
          sysKV('Gateway', isWM ? 'whatsmeow (Native)' : 'Evolution API'),
          sysKV('Instance', evo.instance || '-'),
          isWM && ownerNum ? sysKV('Nomor WA', ownerNum) : null,
          !isWM ? sysKV('Ping Evolution', evo.configured ? `${evo.latency_ms || 0} ms` : '-') : null,
          evo.error ? sysKV('Galat', evo.error) : null,
          sysKV(isWM ? 'Last Event' : 'Last Webhook', wh.last_at ? `${fmtAgo(wh.last_at)}${wh.last_event ? ' (' + wh.last_event + ')' : ''}` : 'Belum ada'),
          sysKV('WebSocket Aktif', `${d.ws_clients || 0} klien`))),

      el('div', { class: 'sys-card' },
        el('div', { class: 'sys-card-head' },
          el('span', { class: 'sys-card-title' }, 'Sinkronisasi & Media'),
          syncBadge),
        el('div', { class: 'sys-kv-list' },
          sysKV('Terakhir Sync', sy.last_at ? fmtAgo(sy.last_at) : 'Belum ada'),
          sy.last_at ? sysKV('Hasil Terakhir', `${sy.messages || 0} pesan · ${sy.groups || 0} grup · ${sy.contacts || 0} kontak`) : null,
          sy.last_error ? sysKV('Galat Sync', sy.last_error) : null,
          sysKV('Antrian Media', `${md.ok || 0} ok · ${md.pending || 0} pending · ${md.failed || 0} gagal`))),

      el('div', { class: 'sys-card' },
        el('div', { class: 'sys-card-head' },
          el('span', { class: 'sys-card-title' }, 'Storage & Database'),
          el('span', { class: 'sys-badge' }, fmtBytes(db.size_bytes))),
        el('div', { class: 'sys-kv-list' },
          sysKV('Ukuran Database', fmtBytes(db.size_bytes)),
          sysKV('Total Data', `${db.chats || 0} chat · ${db.messages || 0} pesan · ${db.contacts || 0} kontak`),
          d.mode === 'business' ? sysKV('Total Tiket', String(db.tickets || 0)) : null,
          sysKV('Media Disk', md.dir_enabled ? `${fmtBytes(md.size_bytes)} (${md.files || 0} berkas)` : 'Nonaktif')))),

    el('div', { class: 'sys-card' },
      el('div', { class: 'sys-card-head' },
        el('span', { class: 'sys-card-title' }, 'Aktivitas Pesan — ' + fmtYMDLabel(st.date || sysStatus.date || todayStr())),
        el('span', { class: 'sys-badge' }, d.timezone || 'Asia/Jakarta')),
      el('div', { class: 'sys-stats-wrap' },
        el('div', { class: 'sys-kpi-grid' }, ...kpis),
        renderSystemCalendar(d.calendar || [], st.date || sysStatus.date || todayStr()))),

    el('div', { class: 'sys-card' },
      el('div', { class: 'sys-card-head' },
        el('span', { class: 'sys-card-title' }, 'Runtime & Konfigurasi'),
        el('span', { class: 'sys-badge ok' }, 'Uptime ' + fmtDuration(d.uptime_seconds))),
      el('div', { class: 'sys-kv-list' },
        sysKV('Gateway', isWM ? 'whatsmeow' : 'evolution'),
        sysKV('APP_MODE', d.mode || 'business'),
        sysKV('Kirim Pesan (SEND_ENABLED)', d.send_enabled ? 'Aktif' : 'Nonaktif'),
        sysKV('Read Receipt Mode', readLabel),
        sysKV('Unread Mode', unreadLabel))),
    renderSystemLogsCard(),
  );
  renderSystemLogRows();
}

function fmtLogTime(iso) {
  if (!iso) return '-';
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return String(iso);
  return dt.toLocaleTimeString('id-ID', { hour12: false });
}

function fmtLogAttrs(attrs) {
  if (!attrs || typeof attrs !== 'object') return '';
  const parts = [];
  for (const [k, v] of Object.entries(attrs)) {
    const val = typeof v === 'string' ? v : JSON.stringify(v);
    parts.push(`${k}=${val}`);
  }
  return parts.join(' ');
}

function renderSystemLogsCard() {
  const lvlSel = el('select', {
    class: 'sys-log-select',
    onchange: (e) => {
      sysStatus.logLevel = e.target.value;
      loadSystemLogs();
    },
  },
    el('option', { value: '' }, 'Semua Level'),
    el('option', { value: 'INFO' }, 'INFO'),
    el('option', { value: 'WARN' }, 'WARN'),
    el('option', { value: 'ERROR' }, 'ERROR'),
  );
  lvlSel.value = sysStatus.logLevel || '';

  const searchInp = el('input', {
    id: 'sys-log-search',
    type: 'search',
    class: 'sys-log-search',
    placeholder: 'Filter teks log...',
    value: sysStatus.logQuery || '',
    oninput: (e) => {
      sysStatus.logQuery = e.target.value;
      renderSystemLogRows();
    },
  });

  return el('div', { class: 'sys-card sys-log-card' },
    el('div', { class: 'sys-card-head' },
      el('span', { class: 'sys-card-title' }, 'Log Server'),
      el('div', { class: 'sys-log-controls' },
        lvlSel,
        searchInp,
        el('span', { id: 'sys-log-count', class: 'sys-badge muted' }, '0 baris'))),
    el('div', { id: 'sys-log-list', class: 'sys-log-list' }));
}

function renderSystemLogRows() {
  const list = $('#sys-log-list');
  const countEl = $('#sys-log-count');
  if (!list) return;

  const q = (sysStatus.logQuery || '').trim().toLowerCase();
  const rows = (sysStatus.logs || []).filter((e) => {
    if (!q) return true;
    const hay = `${e.level || ''} ${e.msg || ''} ${fmtLogAttrs(e.attrs)}`.toLowerCase();
    return hay.includes(q);
  });

  if (countEl) countEl.textContent = `${rows.length} baris`;
  if (!rows.length) {
    list.replaceChildren(el('div', { class: 'sys-log-empty' }, 'Belum ada log yang cocok.'));
    return;
  }

  list.replaceChildren(...rows.map((e) => {
    const lvl = (e.level || 'INFO').toUpperCase();
    const lvlCls = lvl === 'ERROR' ? 'err' : (lvl === 'WARN' ? 'warn' : 'info');
    const attrText = fmtLogAttrs(e.attrs);
    return el('div', { class: 'sys-log-row' },
      el('span', { class: 'sys-log-time' }, fmtLogTime(e.time)),
      el('span', { class: 'sys-log-lvl ' + lvlCls }, lvl),
      el('span', { class: 'sys-log-msg' }, e.msg || ''),
      attrText ? el('span', { class: 'sys-log-attrs' }, attrText) : null);
  }));
}

async function loadSystemLogs() {
  if (!isAdmin()) return;
  try {
    const qs = new URLSearchParams({ limit: '150' });
    if (sysStatus.logLevel) qs.set('level', sysStatus.logLevel);
    const res = await api('/api/admin/system/logs?' + qs.toString());
    sysStatus.logs = res.entries || [];
    renderSystemLogRows();
  } catch (err) {
    toast(err.message || 'Gagal memuat log server');
  }
}

async function loadSystemStatus(silent = false) {
  if (!isAdmin() || sysStatus.loading) return;
  sysStatus.loading = true;
  try {
    const q = sysStatus.date ? '?date=' + encodeURIComponent(sysStatus.date) : '';
    const lq = new URLSearchParams({ limit: '150' });
    if (sysStatus.logLevel) lq.set('level', sysStatus.logLevel);
    const [d, logRes] = await Promise.all([
      api('/api/admin/system/status' + q),
      api('/api/admin/system/logs?' + lq.toString()).catch(() => null),
    ]);
    if (logRes && Array.isArray(logRes.entries)) {
      sysStatus.logs = logRes.entries;
    }
    if (state.tab === 'settings' && !state.currentSettingsStage && isAdmin()) {
      const searchFocused = document.activeElement && document.activeElement.id === 'sys-log-search';
      if (searchFocused) {
        renderSystemLogRows();
      } else {
        renderSystemStatus(d);
      }
    }
  } catch (err) {
    if (!silent) toast(err.message || 'Gagal memuat status sistem');
  } finally {
    sysStatus.loading = false;
  }
}

function stopSystemStatusTimer() {
  if (sysStatus.timer) {
    clearInterval(sysStatus.timer);
    sysStatus.timer = null;
  }
}

function startSystemStatusTimer() {
  stopSystemStatusTimer();
  sysStatus.timer = setInterval(() => {
    if (!document.hidden && state.tab === 'settings' && !state.currentSettingsStage && isAdmin()) {
      loadSystemStatus(true);
    }
  }, 15000);
}

// ---------- pengaturan whatsapp web & profil pengguna ----------
function openSettingsSubStage(stageName) {
  state.currentSettingsStage = stageName;
  const emptyEl = $('#settings-stage-empty');
  const emptyPlaceholder = $('#settings-empty-placeholder');
  const sysDash = $('#sys-status-dash');
  const stages = document.querySelectorAll('.settings-sub-stage');
  stages.forEach((s) => (s.hidden = true));
  document.querySelectorAll('.settings-menu-nav .settings-nav-item').forEach((b) => {
    b.classList.toggle('active', b.dataset.setView === stageName);
  });
  const profCard = $('#settings-profile-card');
  if (profCard) profCard.classList.toggle('active', stageName === 'profile');

  if (!stageName) {
    if (emptyEl) emptyEl.hidden = false;
    const admin = isAdmin();
    if (emptyPlaceholder) emptyPlaceholder.hidden = admin;
    if (sysDash) sysDash.hidden = !admin;
    if (admin) {
      loadSystemStatus(false);
      startSystemStatusTimer();
    } else {
      stopSystemStatusTimer();
    }
    $('#app').classList.remove('show-chat');
    return;
  }

  stopSystemStatusTimer();

  if (emptyEl) emptyEl.hidden = true;
  const target = $('#settings-sub-' + stageName);
  if (target) {
    target.hidden = false;
    $('#app').classList.add('show-chat');
    if (stageName === 'profile' && state.me) {
      $('#profile-name-input').value = state.me.name || '';
      $('#profile-username-val').textContent = state.me.username || '';
      $('#profile-role-val').textContent = (state.me.role || '').toUpperCase();
    } else if (stageName === 'whatsapp') {
      loadWhatsAppInstances();
    }
  }
}

document.querySelectorAll('.settings-sub-back').forEach((btn) => {
  btn.addEventListener('click', () => {
    openSettingsSubStage(null);
  });
});

$('#settings-profile-card').addEventListener('click', () => {
  openSettingsSubStage('profile');
});

const sideHeadEl = $('.side-head');
if (sideHeadEl) {
  sideHeadEl.addEventListener('click', () => {
    setTab('settings', { settingsStage: 'profile' });
  });
}

document.querySelectorAll('.settings-menu-nav [data-set-view]').forEach((btn) => {
  btn.addEventListener('click', () => {
    openSettingsSubStage(btn.dataset.setView);
  });
});

$('#settings-search').addEventListener('input', (e) => {
  const q = e.target.value.toLowerCase().trim();
  document.querySelectorAll('.settings-menu-nav .settings-nav-item').forEach((item) => {
    if (item.classList.contains('admin-only-item') && (!state.me || state.me.role !== 'admin')) {
      item.hidden = true;
      return;
    }
    const txt = item.textContent.toLowerCase();
    item.hidden = q ? !txt.includes(q) : false;
  });
});

if (localStorage.getItem('wa_dismiss_notif_banner') === '1') {
  $('#settings-notif-banner').hidden = true;
}
$('#banner-close-btn').addEventListener('click', () => {
  $('#settings-notif-banner').hidden = true;
  localStorage.setItem('wa_dismiss_notif_banner', '1');
});
$('#banner-choose-now').addEventListener('click', (e) => {
  e.preventDefault();
  openSettingsSubStage('notifications');
});

$('#sidebar-logout-btn').addEventListener('click', async () => {
  document.querySelectorAll('dialog[open]').forEach((d) => {
    try { d.close(); } catch {}
  });
  try { await api('/api/logout', { method: 'POST', body: {} }); } catch { /* abaikan */ }
  state.cur = null;
  showLogin();
});

// Profile name edit
$('#save-name-btn').addEventListener('click', async () => {
  const nameVal = $('#profile-name-input').value.trim();
  if (!nameVal) {
    toast('Nama tidak boleh kosong');
    return;
  }
  $('#save-name-btn').disabled = true;
  try {
    const updated = await api('/api/me/profile', {
      method: 'PATCH',
      body: { name: nameVal },
    });
    state.me.name = updated.name;
    updateAllMyAvatars();
    toast('Nama profil berhasil disimpan');
  } catch (err) {
    toast(err.message || 'Gagal menyimpan nama');
  } finally {
    $('#save-name-btn').disabled = false;
  }
});

// Account password change form in sub-stage
$('#stage-chpass-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const oldPass = $('#stage-chpass-old').value.trim();
  const newPass = $('#stage-chpass-new').value.trim();
  const confirmPass = $('#stage-chpass-confirm').value.trim();
  const errEl = $('#stage-chpass-error');

  if (!oldPass || !newPass || !confirmPass) {
    errEl.textContent = 'Semua field wajib diisi';
    errEl.style.display = 'block';
    return;
  }
  if (newPass.length < 6) {
    errEl.textContent = 'Password baru minimal 6 karakter';
    errEl.style.display = 'block';
    return;
  }
  if (newPass !== confirmPass) {
    errEl.textContent = 'Konfirmasi password baru tidak cocok';
    errEl.style.display = 'block';
    return;
  }

  errEl.textContent = '';
  errEl.style.display = 'none';
  const submitBtn = $('#stage-chpass-form button[type="submit"]');
  submitBtn.disabled = true;

  try {
    await api('/api/me/change-password', {
      method: 'POST',
      body: { old_password: oldPass, new_password: newPass, confirm_password: confirmPass },
    });
    toast('Password berhasil diubah');
    $('#stage-chpass-old').value = '';
    $('#stage-chpass-new').value = '';
    $('#stage-chpass-confirm').value = '';
  } catch (err) {
    errEl.textContent = err.message || 'Gagal mengubah password';
    errEl.style.display = 'block';
  } finally {
    submitBtn.disabled = false;
  }
});

// Chats stage actions
$('#stage-theme-btn').addEventListener('click', () => {
  const cur = document.documentElement.dataset.theme ||
    (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  const next = cur === 'dark' ? 'light' : 'dark';
  document.documentElement.dataset.theme = next;
  localStorage.setItem('wa_theme', next);
  toast('Tema diubah ke ' + (next === 'dark' ? 'Gelap' : 'Terang'));
});

$('#stage-unread-mode-btn').addEventListener('click', () => {
  toast('Mode unread pesan saat ini aktif untuk seluruh tim.');
});

// Sync stage action
$('#stage-sync-btn').addEventListener('click', async () => {
  const btn = $('#stage-sync-btn');
  const statusBox = $('#stage-sync-status');
  btn.disabled = true;
  btn.textContent = 'Menyinkronkan…';
  statusBox.hidden = false;
  statusBox.textContent = 'Menyinkronkan kontak, grup, dan foto profil dari Evolution API…';
  try {
    const res = await api('/api/sync', { method: 'POST', body: {} });
    statusBox.innerHTML = `<strong>Sinkronisasi berhasil:</strong><br>Kontak: ${res.contacts || 0} tersinkron<br>Grup: ${res.groups || 0} tersinkron<br>Foto profil: ${res.photos || 0} diperbarui`;
    toast('Sinkronisasi selesai');
    loadChats().catch(() => {});
  } catch (err) {
    statusBox.textContent = 'Gagal sinkronisasi: ' + (err.message || 'Terjadi kesalahan');
    toast('Sinkronisasi gagal');
  } finally {
    btn.disabled = false;
    btn.textContent = 'Sync Contacts, Groups & Photos';
  }
});

// Admin tools stage actions
$('#stage-open-import-btn').addEventListener('click', () => {
  $('#import-dlg').showModal();
});

$('#stage-open-sys-btn').addEventListener('click', () => {
  if (state.me) {
    $('#settings-user-name').textContent = state.me.name;
    $('#settings-user-role').textContent = (state.me.role || '').toUpperCase();
    $('#admin-group').hidden = state.me.role !== 'admin';
    $('#settings-btn').hidden = state.me.role !== 'admin';
    $('#import-btn').hidden = state.me.role !== 'admin';
  }
  $('#settings-dlg').showModal();
});

// Avatar Management & Animal Avatar Picker
let selectedAvatarUrl = '';
let customAvatarFile = null;

function updateAllMyAvatars() {
  if (!state.me) return;
  const avUrl = state.me.avatar_url || state.me.wa_avatar_url || '/avatars/lion.svg';
  const initial = initials(state.me.name) || '?';
  const color = avatarColor(state.me.name || 'me');

  const setDivAvatar = (el) => {
    if (!el) return;
    el.innerHTML = '';
    el.style.borderRadius = '50%';
    if (avUrl) {
      const img = document.createElement('img');
      img.src = avUrl;
      img.alt = state.me.name || 'Avatar';
      img.className = 'loaded';
      img.style.width = '100%';
      img.style.height = '100%';
      img.style.borderRadius = '50%';
      img.style.objectFit = 'cover';
      img.style.display = 'block';
      img.style.opacity = '1';
      img.onerror = () => {
        el.replaceChildren(document.createTextNode(initial));
        el.style.background = color;
      };
      el.appendChild(img);
      el.style.background = 'transparent';
    } else {
      el.replaceChildren(document.createTextNode(initial));
      el.style.background = color;
    }
  };

  const setImgAvatar = (imgEl) => {
    if (!imgEl) return;
    imgEl.src = avUrl;
    imgEl.onerror = () => {
      imgEl.src = '/avatars/lion.svg';
    };
  };

  setDivAvatar($('#me-avatar'));
  setDivAvatar($('#settings-user-avatar'));
  setImgAvatar($('#nav-my-avatar'));
  setImgAvatar($('#settings-card-avatar'));
  setImgAvatar($('#profile-big-avatar'));

  if ($('#me-name')) $('#me-name').textContent = state.me.name || '';
  if ($('#settings-card-name')) $('#settings-card-name').textContent = state.me.name || '';
  if ($('#settings-card-role')) $('#settings-card-role').textContent = (state.me.role || '').toUpperCase();
  if ($('#settings-user-name')) $('#settings-user-name').textContent = state.me.name || '';
  if ($('#settings-user-role')) $('#settings-user-role').textContent = (state.me.role || '').toUpperCase();
  if ($('#profile-name-input')) $('#profile-name-input').value = state.me.name || '';
  if ($('#profile-username-val')) $('#profile-username-val').textContent = state.me.username || '';
  if ($('#profile-role-val')) $('#profile-role-val').textContent = (state.me.role || '').toUpperCase();

  const isAdminUser = state.me.role === 'admin';
  document.querySelectorAll('.admin-only-item').forEach((el) => {
    el.hidden = !isAdminUser;
  });
}

const animalAvatarList = [
  'lion', 'tiger', 'bear', 'panda', 'koala', 'fox', 'rabbit', 'cat',
  'dog', 'wolf', 'monkey', 'owl', 'penguin', 'eagle', 'duck', 'frog',
  'deer', 'elephant', 'giraffe', 'zebra', 'hedgehog', 'dolphin', 'whale', 'turtle'
];

async function initAnimalAvatarGrid() {
  const grid = $('#animal-grid');
  if (!grid || grid.children.length > 0) return;
  grid.innerHTML = '';
  animalAvatarList.forEach((animal) => {
    const url = `/avatars/${animal}.svg`;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'animal-avatar-btn';
    btn.dataset.url = url;
    btn.title = animal.charAt(0).toUpperCase() + animal.slice(1);
    const img = document.createElement('img');
    img.src = url;
    img.alt = animal;
    btn.appendChild(img);
    btn.addEventListener('click', () => {
      grid.querySelectorAll('.animal-avatar-btn').forEach((b) => b.classList.remove('selected'));
      btn.classList.add('selected');
      selectedAvatarUrl = url;
      customAvatarFile = null;
      $('#avatar-live-preview').src = url;
    });
    grid.appendChild(btn);
  });
}

function openAvatarPicker() {
  initAnimalAvatarGrid();
  customAvatarFile = null;
  selectedAvatarUrl = state.me && state.me.avatar_url ? state.me.avatar_url : '/avatars/lion.svg';
  $('#avatar-live-preview').src = selectedAvatarUrl;
  $('#custom-avatar-file').value = '';

  const grid = $('#animal-grid');
  if (grid) {
    grid.querySelectorAll('.animal-avatar-btn').forEach((btn) => {
      btn.classList.toggle('selected', btn.dataset.url === selectedAvatarUrl);
    });
  }

  $('#avatar-picker-dlg').showModal();
}

$('#change-avatar-btn').addEventListener('click', openAvatarPicker);
$('#avatar-picker-close-btn').addEventListener('click', () => $('#avatar-picker-dlg').close());
$('#avatar-picker-cancel-btn').addEventListener('click', () => $('#avatar-picker-dlg').close());

$('#upload-avatar-trigger-btn').addEventListener('click', () => {
  $('#custom-avatar-file').click();
});

$('#custom-avatar-file').addEventListener('change', (e) => {
  const file = e.target.files && e.target.files[0];
  if (!file) return;
  if (!file.type.startsWith('image/')) {
    toast('Berkas harus berupa gambar (PNG, JPG, WebP)');
    return;
  }
  if (file.size > 5 * 1024 * 1024) {
    toast('Ukuran gambar maksimal 5MB');
    return;
  }
  customAvatarFile = file;
  selectedAvatarUrl = '';
  const grid = $('#animal-grid');
  if (grid) {
    grid.querySelectorAll('.animal-avatar-btn').forEach((b) => b.classList.remove('selected'));
  }
  const reader = new FileReader();
  reader.onload = (ev) => {
    $('#avatar-live-preview').src = ev.target.result;
  };
  reader.readAsDataURL(file);
});

$('#avatar-picker-save-btn').addEventListener('click', async () => {
  const saveBtn = $('#avatar-picker-save-btn');
  saveBtn.disabled = true;
  try {
    let newAvatarUrl = '';
    if (customAvatarFile) {
      const fd = new FormData();
      fd.append('avatar_file', customAvatarFile);
      const res = await fetch('/api/me/avatar', {
        method: 'POST',
        body: fd,
      });
      if (!res.ok) {
        const errJson = await res.json().catch(() => ({}));
        throw new Error(errJson.error || 'Gagal mengunggah gambar');
      }
      const data = await res.json();
      newAvatarUrl = data.avatar_url;
    } else if (selectedAvatarUrl) {
      const data = await api('/api/me/avatar', {
        method: 'POST',
        body: { avatar_url: selectedAvatarUrl },
      });
      newAvatarUrl = data.avatar_url;
    }
    if (newAvatarUrl) {
      state.me.avatar_url = newAvatarUrl;
      updateAllMyAvatars();
      $('#avatar-picker-dlg').close();
      toast('Avatar profil berhasil diperbarui');
    }
  } catch (err) {
    toast(err.message || 'Gagal menyimpan avatar');
  } finally {
    saveBtn.disabled = false;
  }
});

// Dialog pengaturan sistem (modal lama)
$('#settings-close-btn').addEventListener('click', () => {
  $('#settings-dlg').close();
});

$('#settings-btn').addEventListener('click', () => {
  $('#settings-dlg').close();
});

$('#import-btn').addEventListener('click', () => {
  $('#settings-dlg').close();
});

$('#open-chpass-btn').addEventListener('click', () => {
  $('#chpass-error').textContent = '';
  $('#chpass-error').style.display = 'none';
  $('#chpass-old').value = '';
  $('#chpass-new').value = '';
  $('#chpass-confirm').value = '';
  $('#chpass-dlg').showModal();
});

$('#chpass-cancel').addEventListener('click', () => {
  $('#chpass-dlg').close();
});

$('#chpass-form').addEventListener('submit', async (e) => {
  e.preventDefault();
  const oldPass = $('#chpass-old').value.trim();
  const newPass = $('#chpass-new').value.trim();
  const confirmPass = $('#chpass-confirm').value.trim();
  const errEl = $('#chpass-error');

  if (!oldPass || !newPass || !confirmPass) {
    errEl.textContent = 'Semua field wajib diisi';
    errEl.style.display = 'block';
    return;
  }
  if (newPass.length < 6) {
    errEl.textContent = 'Password baru minimal 6 karakter';
    errEl.style.display = 'block';
    return;
  }
  if (newPass !== confirmPass) {
    errEl.textContent = 'Konfirmasi password baru tidak cocok';
    errEl.style.display = 'block';
    return;
  }

  errEl.textContent = '';
  errEl.style.display = 'none';
  $('#chpass-submit').disabled = true;

  try {
    await api('/api/me/change-password', {
      method: 'POST',
      body: { old_password: oldPass, new_password: newPass, confirm_password: confirmPass },
    });
    toast('Password berhasil diubah');
    $('#chpass-dlg').close();
  } catch (err) {
    errEl.textContent = err.message || 'Gagal mengubah password';
    errEl.style.display = 'block';
  } finally {
    $('#chpass-submit').disabled = false;
  }
});

// ---------- manajemen akun & koneksi whatsapp (evolution) ----------
let waPollTimer = null;
let waActiveQRInstance = '';

async function loadWhatsAppInstances() {
  const container = $('#wa-instances-list');
  if (!container) return;
  container.innerHTML = '<div class="settings-hint">Memuat status akun WhatsApp…</div>';
  try {
    const res = await api('/api/admin/whatsapp/instances');
    const list = res.instances || [];

    if (!list.length) {
      container.innerHTML = `
        <div class="settings-hint" style="padding: 12px; background: var(--panel-head); border-radius: 8px;">
          Belum ada nomor WhatsApp yang terdaftar. Masukkan nama sesi di bawah untuk menghubungkan nomor baru via scan QR.
        </div>`;
      return;
    }

    container.innerHTML = '';
    list.forEach((it) => {
      const card = el('div', { class: 'wa-instance-card' + (it.is_active ? ' active-instance' : '') });
      
      const avatarSrc = it.profile_pic_url || '/avatars/lion.svg';
      const phone = it.owner_jid ? ('+' + jidNumber(it.owner_jid)) : 'Nomor belum tertaut';
      const statusText = it.connection_status === 'open' ? '● Terhubung'
        : (it.connection_status === 'connecting' ? '● Menghubungkan…' : '○ Terputus');
      const statusClass = it.connection_status === 'open' ? 'open'
        : (it.connection_status === 'connecting' ? 'connecting' : 'close');

      const infoEl = el('div', { class: 'wa-inst-info' },
        el('div', { class: 'wa-inst-avatar' },
          el('img', { src: avatarSrc, alt: it.name, onerror: (e) => { e.target.src = '/avatars/lion.svg'; } })),
        el('div', { class: 'wa-inst-text' },
          el('div', { class: 'wa-inst-title' }, it.profile_name || it.name),
          el('div', { class: 'wa-inst-sub' }, `${phone} (sesi: ${it.name})`),
          el('div', { class: 'wa-inst-meta' },
            el('span', { class: `status-pill ${statusClass}` }, statusText),
            it.is_active ? el('span', { class: 'active-tag' }, 'Aktif di WATI') : null)));

      const actionsEl = el('div', { class: 'wa-inst-actions' });
      
      if (it.connection_status !== 'open') {
        const scanBtn = el('button', { class: 'primary', type: 'button', style: 'padding: 5px 12px; font-size: 12.5px;' }, 'Scan QR');
        scanBtn.addEventListener('click', () => openWhatsAppQRModal(it.name));
        actionsEl.append(scanBtn);
      } else {
        const logoutBtn = el('button', { class: 'sec-btn', type: 'button', style: 'padding: 5px 10px; font-size: 12px;' }, 'Logout');
        logoutBtn.addEventListener('click', async () => {
          if (!confirm(`Putuskan koneksi nomor WhatsApp pada sesi "${it.name}"?`)) return;
          try {
            await api(`/api/admin/whatsapp/instances/${encodeURIComponent(it.name)}/logout`, { method: 'POST', body: {} });
            toast('Sesi WhatsApp berhasil diputuskan');
            loadWhatsAppInstances();
          } catch (err) { toast(err.message); }
        });
        actionsEl.append(logoutBtn);
      }

      if (!it.is_active && it.connection_status === 'open') {
        const useBtn = el('button', { class: 'sec-btn', type: 'button', style: 'padding: 5px 10px; font-size: 12px;' }, 'Jadikan Aktif');
        useBtn.addEventListener('click', async () => {
          try {
            await api(`/api/admin/whatsapp/instances/${encodeURIComponent(it.name)}/set-active`, { method: 'POST', body: {} });
            toast(`Sesi "${it.name}" dijadikan instance aktif WATI`);
            loadWhatsAppInstances();
          } catch (err) { toast(err.message); }
        });
        actionsEl.append(useBtn);
      } else if (it.is_active && it.connection_status === 'open') {
        const syncWebhookBtn = el('button', { class: 'sec-btn', type: 'button', title: 'Perbarui konfigurasi webhook di Evolution API', style: 'padding: 5px 10px; font-size: 12px;' }, '🔄 Sinkron Webhook');
        syncWebhookBtn.addEventListener('click', async () => {
          try {
            const res = await api(`/api/admin/whatsapp/instances/${encodeURIComponent(it.name)}/set-active`, { method: 'POST', body: {} });
            if (res && res.webhook_warning) {
              toast(`Peringatan: ${res.webhook_warning}`);
            } else {
              toast(`Webhook untuk "${it.name}" berhasil diperbarui & disinkronkan`);
            }
            loadWhatsAppInstances();
          } catch (err) { toast(err.message); }
        });
        actionsEl.append(syncWebhookBtn);
      }

      const delBtn = el('button', { class: 'icon-btn', type: 'button', title: 'Hapus Sesi', style: 'color: var(--err); font-size: 14px;' }, '🗑');
      delBtn.addEventListener('click', async () => {
        if (!confirm(`Hapus sesi WhatsApp "${it.name}" dari Evolution?`)) return;
        try {
          await api(`/api/admin/whatsapp/instances/${encodeURIComponent(it.name)}`, { method: 'DELETE' });
          toast('Sesi berhasil dihapus');
          loadWhatsAppInstances();
        } catch (err) { toast(err.message); }
      });
      actionsEl.append(delBtn);

      card.append(infoEl, actionsEl);
      container.append(card);
    });
  } catch (err) {
    container.innerHTML = `<div class="error" style="padding: 10px;">${err.message}</div>`;
  }
}

async function openWhatsAppQRModal(instanceName, initialBase64 = null) {
  waActiveQRInstance = instanceName;
  const dlg = $('#wa-qr-dlg');
  if (!dlg) return;
  dlg.showModal();

  $('#wa-qr-title').textContent = `Scan QR: ${instanceName}`;
  $('#wa-qr-loading').hidden = !!initialBase64;
  $('#wa-qr-container').hidden = !initialBase64;
  if (initialBase64) {
    $('#wa-qr-image').src = initialBase64;
  }

  clearInterval(waPollTimer);

  const fetchQR = async () => {
    try {
      const res = await api(`/api/admin/whatsapp/instances/${encodeURIComponent(instanceName)}/qr`);
      if (res.status === 'open') {
        onWhatsAppConnected(instanceName);
        return;
      }
      if (res.qr && res.qr.base64) {
        $('#wa-qr-image').src = res.qr.base64;
        $('#wa-qr-loading').hidden = true;
        $('#wa-qr-container').hidden = false;
        if (res.qr.pairing_code) {
          $('#wa-pairing-code-box').hidden = false;
          $('#wa-pairing-code-text').textContent = res.qr.pairing_code;
        } else {
          $('#wa-pairing-code-box').hidden = true;
        }
      }
    } catch (err) {
      $('#wa-qr-timer').textContent = 'Galat: ' + err.message;
    }
  };

  if (!initialBase64) {
    await fetchQR();
  }

  // Polling status setiap 2.5 detik
  waPollTimer = setInterval(async () => {
    try {
      const st = await api(`/api/admin/whatsapp/instances/${encodeURIComponent(instanceName)}/status`);
      if (st.status === 'open') {
        onWhatsAppConnected(instanceName);
      }
    } catch (_) {}
  }, 2500);
}

function onWhatsAppConnected(instanceName) {
  clearInterval(waPollTimer);
  const dlg = $('#wa-qr-dlg');
  if (dlg && dlg.open) dlg.close();
  toast(`WhatsApp (${instanceName}) Berhasil Terhubung! 🎉`);
  loadWhatsAppInstances();
  loadChats().catch(() => {});
}

// Event listeners untuk QR dialog & WhatsApp management
$('#wa-qr-close-btn')?.addEventListener('click', () => {
  clearInterval(waPollTimer);
  $('#wa-qr-dlg')?.close();
});
$('#wa-qr-cancel-btn')?.addEventListener('click', () => {
  clearInterval(waPollTimer);
  $('#wa-qr-dlg')?.close();
});
$('#wa-qr-refresh-btn')?.addEventListener('click', () => {
  if (waActiveQRInstance) {
    openWhatsAppQRModal(waActiveQRInstance);
  }
});
$('#wa-refresh-instances-btn')?.addEventListener('click', () => {
  loadWhatsAppInstances();
});
$('#wa-open-restore-btn')?.addEventListener('click', () => {
  $('#import-dlg')?.showModal();
});
$('#wa-create-instance-form')?.addEventListener('submit', async (e) => {
  e.preventDefault();
  const nameInput = $('#wa-new-instance-name');
  const name = (nameInput.value || '').trim();
  if (!name) return;
  const submitBtn = e.target.querySelector('button[type="submit"]');
  submitBtn.disabled = true;
  try {
    const res = await api('/api/admin/whatsapp/instances', {
      method: 'POST',
      body: { name },
    });
    nameInput.value = '';
    const qrBase64 = res.qr ? res.qr.base64 : null;
    openWhatsAppQRModal(name, qrBase64);
  } catch (err) {
    toast(err.message);
  } finally {
    submitBtn.disabled = false;
  }
});

// ---------- mulai ----------
async function boot() {
  try {
    state.me = await api('/api/me');
  } catch (err) {
    if (!err || err.status === 401) {
      showLogin();
      return;
    }
    toast('Server belum merespons, mencoba menyambung ulang…');
    setTimeout(boot, 3000);
    return;
  }
  initFmt();
  applyNavLogo(state.me && state.me.nav_logo);
  updateAllMyAvatars();
  $('#login-view').hidden = true;
  $('#app').hidden = false;
  $('#app').classList.toggle('role-noc', isNOC());
  $('#app').classList.add('send-disabled');
  $('#admin-group').hidden = state.me.role !== 'admin';
  $('#settings-btn').hidden = state.me.role !== 'admin';
  $('#import-btn').hidden = state.me.role !== 'admin';
  if (isNOC()) {
    $('#search').placeholder = 'Cari tiket';
    setTab('tickets');
  } else {
    await loadChats().catch((e) => toast(e.message));
    loadTicketDot();
    loadFeatures();
  }
  connectEvents();
}

injectIcons();
boot();
