'use strict';
const $ = id => document.getElementById(id);

// O navegador pode proibir guardar dados (aba anônima): aí vale só até fechar a página.
const memory = {};
const saved = {
  get(k) { try { return localStorage.getItem(k) ?? memory[k]; } catch { return memory[k]; } },
  set(k, v) { memory[k] = v; try { localStorage.setItem(k, v); } catch { /* sem guardar */ } },
};
let guest = saved.get('pioke-guest');
if (!guest) {
  // crypto.randomUUID não existe em páginas http.
  guest = [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join('');
  saved.set('pioke-guest', guest);
}

async function call(method, path, body) {
  const raw = body instanceof Blob;
  let r;
  try {
    r = await fetch(path, { method, headers: { 'X-Pioke-Guest': guest }, body: raw ? body : body && JSON.stringify(body) });
  } catch {
    throw new Error('Não achei o PioKe. Você está no mesmo Wi-Fi?');
  }
  if (!r.ok) throw new Error((await r.text()).trim());
  return r.status === 204 ? null : r.json();
}

function el(tag, text, className) {
  const e = document.createElement(tag);
  if (text) e.textContent = text;
  if (className) e.className = className;
  return e;
}

let toastTimer;
function toast(text) {
  $('toast').textContent = text;
  $('toast').hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { $('toast').hidden = true; }, 3000);
}

function askName() {
  return new Promise(resolve => {
    const close = ok => {
      const name = $('name').value.trim();
      if (ok && !name) { $('name').focus(); return; }
      if (ok) saved.set('pioke-name', name);
      $('ask').close();
      resolve(ok);
    };
    $('name').value = saved.get('pioke-name') || '';
    $('ask-ok').onclick = () => close(true);
    $('ask-cancel').onclick = () => close(false);
    $('name').onkeydown = e => { if (e.key === 'Enter') close(true); };
    $('ask').oncancel = e => { e.preventDefault(); close(false); };
    $('ask').showModal();
    $('name').focus();
  });
}

// Músicas
let query = '', shown = 0, searchID = 0, byArtist = saved.get('pioke-view') === 'artists';
const count = (n, one, many) => `${n} ${n === 1 ? one : many}`;
async function search(more) {
  const id = ++searchID, artists = byArtist;
  if (!more) shown = 0;
  let r;
  try {
    r = await call('GET', `api/${artists ? 'artists' : 'songs'}?q=${encodeURIComponent(query)}&offset=${shown}`);
  } catch (e) { toast(e.message); return; }
  if (id !== searchID) return; // já digitaram outra coisa
  if (!more) $('results').replaceChildren();
  const found = artists ? r.artists : r.songs;
  $('results').append(...found.map(artists ? artistRow : s => songRow(s, true)));
  shown += found.length;
  $('total').textContent = r.total === 0 ? 'Nenhuma música encontrada.' : artists ? count(r.total, 'artista', 'artistas') : count(r.total, 'música', 'músicas');
  $('more').hidden = shown >= r.total;
}

function songRow(s, withArtist) {
  const li = el('li'), text = el('div'), add = el('button', 'Cantar');
  text.append(el('b', s.title));
  if (withArtist) text.append(el('small', s.artist));
  add.setAttribute('aria-label', `Pôr ${s.title} na fila`);
  add.onclick = () => request(s, add);
  li.append(text, add);
  return li;
}

// artistRow mostra um artista; as músicas dele só são buscadas quando a pessoa abre.
function artistRow(a) {
  const li = el('li', '', 'artist'), head = el('button'), songs = el('ul'), q = query;
  head.append(el('b', a.name || 'Sem artista'), el('span', count(a.songs, 'música', 'músicas')));
  head.setAttribute('aria-expanded', false);
  songs.hidden = true;
  let loading = false;
  head.onclick = async () => {
    if (loading) return;
    if (songs.hidden && !songs.children.length) {
      loading = true;
      try {
        const rows = [];
        for (let total = 1; rows.length < total;) {
          const r = await call('GET', `api/songs?artist=${a.id}&q=${encodeURIComponent(q)}&offset=${rows.length}`);
          if (!r.songs.length) break;
          total = r.total;
          rows.push(...r.songs.map(s => songRow(s, false)));
        }
        songs.append(...rows);
      } catch (e) { toast(e.message); return; } finally { loading = false; }
    }
    songs.hidden = !songs.hidden;
    head.setAttribute('aria-expanded', !songs.hidden);
  };
  li.append(head, songs);
  return li;
}

function setView(artists) {
  byArtist = artists;
  saved.set('pioke-view', artists ? 'artists' : 'songs');
  $('view-songs').setAttribute('aria-pressed', !artists);
  $('view-artists').setAttribute('aria-pressed', artists);
  search(false);
}
$('view-songs').onclick = () => setView(false);
$('view-artists').onclick = () => setView(true);

async function request(song, button) {
  if (!saved.get('pioke-name') && !await askName()) return;
  button.disabled = true;
  try {
    await call('POST', 'api/queue', { song: song.id, name: saved.get('pioke-name') });
    button.textContent = 'Na fila';
    button.className = 'done';
    toast('Pronto! Você entrou na fila.');
    refresh();
  } catch (e) { toast(e.message); }
  setTimeout(() => { button.disabled = false; button.textContent = 'Cantar'; button.className = ''; }, 4000);
}

let typing;
$('search').oninput = () => {
  clearTimeout(typing);
  typing = setTimeout(() => { query = $('search').value; search(false); }, 250);
};
$('more').onclick = () => search(true);

// Fila
let last = '';
async function refresh() {
  let s;
  try {
    s = await call('GET', 'api/state');
  } catch (e) { last = ''; $('now').textContent = e.message; return; }
  const text = JSON.stringify(s);
  if (text === last) return; // não refaz a lista à toa, para não perder um toque
  last = text;
  const p = s.playing;
  if (p) {
    $('now').replaceChildren(p.singer ? `${p.singer} canta ` : 'Tocando ', el('b', p.title));
  } else {
    $('now').textContent = 'Nenhuma música tocando';
  }
  const turn = p?.mine ? 'É a sua vez! Vai lá!' : s.queue[0]?.mine ? 'Você é o próximo a cantar!' : '';
  $('turn').textContent = turn;
  $('turn').hidden = !turn;
  showControls(p, s.queue[0]);
  showVoting(s.voting);
  $('video').hidden = !s.videos;
  $('count').textContent = s.queue.length;
  $('empty').hidden = s.queue.length > 0;
  $('waiting').replaceChildren(...s.queue.map((q, i) => {
    const li = el('li', '', q.mine ? 'mine' : ''), text = el('div');
    text.append(el('b', q.title), el('small', `${q.singer}${q.artist ? ' · ' + q.artist : ''}`));
    li.append(el('span', String(i + 1), 'pos'), text);
    if (q.mine) {
      const b = el('button', 'Tirar');
      b.setAttribute('aria-label', `Tirar ${q.title} da fila`);
      b.onclick = async () => {
        try { await call('DELETE', `api/queue/${q.id}`); } catch (e) { toast(e.message); }
        refresh();
      };
      li.append(b);
    }
    return li;
  }));
}
// Comandos de quem está cantando
let paused = false;
function showControls(p, next) {
  $('controls').hidden = !p?.mine;
  $('start').hidden = !!p || !next?.mine;
  if (!p?.mine) return;
  paused = p.paused;
  $('play').textContent = paused ? 'Continuar' : 'Pausar';
  $('tone').textContent = p.tone > 0 ? `+${p.tone}` : p.tone === 0 ? 'Original' : String(p.tone).replace('-', '−');
  $('speed').textContent = `${p.speed}%`;
}
async function control(command) {
  navigator.vibrate?.(15);
  try { await call('POST', 'api/control', { command }); } catch (e) { toast(e.message); }
  setTimeout(refresh, 250);
}
$('play').onclick = () => control(paused ? 'resume' : 'pause');
$('start').onclick = () => control('start');
// Pular não tem volta: pede um segundo toque.
let sure;
function askSkip(on) {
  clearTimeout(sure);
  $('skip').textContent = on ? 'Pular mesmo?' : 'Pular';
  $('skip').classList.toggle('sure', on);
  if (on) sure = setTimeout(askSkip, 3000, false);
}
$('skip').onclick = () => {
  const again = $('skip').classList.contains('sure');
  askSkip(!again);
  if (again) control('skip');
};
for (const b of document.querySelectorAll('[data-command]')) b.onclick = () => control(b.dataset.command);

// Nota do público
for (let i = 1; i <= 10; i++) {
  const b = el('button', String(i));
  b.setAttribute('aria-label', `Nota ${i}`);
  b.onclick = async () => {
    navigator.vibrate?.(15);
    try {
      await call('POST', 'api/vote', { value: i });
      markVote(i);
    } catch (e) { toast(e.message); }
  };
  $('votes').append(b);
}
function markVote(value) {
  [...$('votes').children].forEach((b, i) => b.setAttribute('aria-pressed', i + 1 === value));
}
function showVoting(v) {
  $('voting').hidden = !v || v.mine;
  if (!v) return;
  $('vote-title').textContent = v.singer ? `Sua nota para ${v.singer}:` : `Sua nota para quem canta ${v.title}:`;
  markVote(v.vote);
}

$('rename').onclick = async () => { if (await askName()) toast('Nome trocado. Vale para as próximas músicas.'); };

const tabs = ['songs', 'queue'];
for (const t of tabs) {
  $('tab-' + t).onclick = () => {
    for (const o of tabs) { $(o).hidden = o !== t; $('tab-' + o).setAttribute('aria-selected', o === t); }
    scrollTo(0, 0);
  };
}

// Emojis
call('GET', 'api/emojis').then(list => {
  for (const e of list) {
    const b = el('button', e.char);
    b.setAttribute('aria-label', e.name);
    b.onclick = () => {
      navigator.vibrate?.(15);
      call('POST', 'api/react', { emoji: e.name, name: saved.get('pioke-name') || '' }).catch(err => toast(err.message));
    };
    $('emojis').append(b);
  }
}).catch(() => {});

// Vídeo: o celular corta e transforma em fotos, que o PioKe mostra em sequência.
const clipSeconds = 4, clipFPS = 12, clipSide = 400;
const video = $('clip-video');
$('video').onclick = async () => {
  if (!saved.get('pioke-name') && !await askName()) return;
  $('video-file').value = '';
  $('video-file').click();
};
const event = (target, name, ms) => new Promise((resolve, reject) => {
  const timer = setTimeout(() => done(reject), ms);
  const fail = () => done(reject), ok = () => done(resolve);
  function done(f) {
    clearTimeout(timer);
    target.removeEventListener(name, ok);
    target.removeEventListener('error', fail);
    f(new Error('Não consegui abrir esse vídeo. Tente outro.'));
  }
  target.addEventListener(name, ok);
  target.addEventListener('error', fail);
});
const clipStart = () => Number($('clip-start').value);
$('video-file').onchange = async () => {
  const file = $('video-file').files[0];
  if (!file) return;
  const url = URL.createObjectURL(file);
  try {
    const ready = event(video, 'loadeddata', 15000);
    video.src = url;
    video.load();
    await ready;
    const spare = Number.isFinite(video.duration) ? video.duration - clipSeconds : 0;
    $('clip-start').max = Math.max(spare, 0);
    $('clip-start').value = 0;
    $('clip-from').hidden = spare < 0.3;
    $('clip-info').textContent = spare < 0.3 ? 'Vai sem som.' : `Vão ${clipSeconds} segundos, sem som. Escolha o começo.`;
    video.ontimeupdate = () => { if (video.currentTime > clipStart() + clipSeconds) video.currentTime = clipStart(); };
    $('clip-start').oninput = () => { video.currentTime = clipStart(); };
    $('clip').showModal();
    video.play().catch(() => {});
    if (await new Promise(resolve => {
      $('clip-ok').onclick = () => resolve(true);
      $('clip-cancel').onclick = () => resolve(false);
      $('clip').oncancel = e => { e.preventDefault(); resolve(false); };
    })) {
      $('clip-ok').disabled = $('clip-cancel').disabled = $('clip-start').disabled = true;
      $('clip').oncancel = e => e.preventDefault();
      video.ontimeupdate = null;
      video.pause();
      const clip = await convert(done => { $('clip-info').textContent = `Preparando… ${done}%`; });
      $('clip-info').textContent = 'Mandando…';
      await call('POST', `api/video?name=${encodeURIComponent(saved.get('pioke-name') || '')}`, clip);
      toast('Pronto! Olha a tela.');
    }
  } catch (e) { toast(e.message); }
  $('clip-ok').disabled = $('clip-cancel').disabled = $('clip-start').disabled = false;
  if ($('clip').open) $('clip').close();
  video.ontimeupdate = null;
  video.pause();
  video.removeAttribute('src');
  video.load();
  URL.revokeObjectURL(url);
};
async function convert(progress) {
  const scale = Math.min(1, clipSide / Math.max(video.videoWidth, video.videoHeight));
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(video.videoWidth * scale));
  canvas.height = Math.max(1, Math.round(video.videoHeight * scale));
  const pen = canvas.getContext('2d'), from = clipStart();
  const seconds = Number.isFinite(video.duration) ? Math.min(clipSeconds, video.duration - from) : clipSeconds;
  const count = Math.max(1, Math.floor(seconds * clipFPS)), parts = [];
  for (let i = 0; i < count; i++) {
    const at = from + i / clipFPS;
    if (Math.abs(video.currentTime - at) > 0.001) {
      const there = event(video, 'seeked', 5000);
      video.currentTime = at;
      await there;
    }
    pen.drawImage(video, 0, 0, canvas.width, canvas.height);
    const photo = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.7));
    if (!photo) throw new Error('Não consegui converter esse vídeo.');
    const size = new DataView(new ArrayBuffer(4));
    size.setUint32(0, photo.size);
    parts.push(size, photo);
    progress(Math.round(100 * (i + 1) / count));
  }
  return new Blob(parts);
}

setView(byArtist);
refresh();
setInterval(() => { if (!document.hidden) refresh(); }, 1500);
document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
