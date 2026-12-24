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
  let r;
  try {
    r = await fetch(path, { method, headers: { 'X-Pioke-Guest': guest }, body: body && JSON.stringify(body) });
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
let query = '', shown = 0, searchID = 0;
async function search(more) {
  const id = ++searchID;
  if (!more) shown = 0;
  let r;
  try {
    r = await call('GET', `api/songs?q=${encodeURIComponent(query)}&offset=${shown}`);
  } catch (e) { toast(e.message); return; }
  if (id !== searchID) return; // já digitaram outra coisa
  if (!more) $('results').replaceChildren();
  for (const s of r.songs) {
    const li = el('li'), text = el('div'), add = el('button', 'Cantar');
    text.append(el('b', s.title), el('small', s.artist));
    add.setAttribute('aria-label', `Pôr ${s.title} na fila`);
    add.onclick = () => request(s, add);
    li.append(text, add);
    $('results').append(li);
  }
  shown += r.songs.length;
  $('total').textContent = r.total === 0 ? 'Nenhuma música encontrada.' : r.total === 1 ? '1 música' : `${r.total} músicas`;
  $('more').hidden = shown >= r.total;
}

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

search(false);
refresh();
setInterval(() => { if (!document.hidden) refresh(); }, 2500);
document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh(); });
