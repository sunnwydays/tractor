import { api, callText, cardHTML, cardRow, drawFelt, el, pct, rankName, seatName, toast, trumpLine } from './table.js';
import { hideTip, line } from './charts.js';

// Watch steps through a finished round with every hand visible.
export function watch(root, query) {
  let alive = true, data = null, at = 0, timer = null, odds = [];
  const page = el(`<div class="watch"><div class="tools"></div><div class="stage2"><div class="felt"></div><div class="hands"></div></div><section class="time"></section></div>`);
  root.append(page);
  const tools = page.querySelector('.tools'), felt = page.querySelector('.felt'), hands = page.querySelector('.hands'), time = page.querySelector('.time');
  const human = () => data.state.human;
  const name = p => seatName(p, human());

  const form = el(`<form><label>Players <select name="players"><option>7</option><option>8</option><option>9</option></select></label>
    <label>Bots <select name="bots"><option value="rules">Strong</option><option value="search20">Strongest</option><option value="greedy">Simple</option></select></label>
    <label>Seed <input name="seed" size="8" inputmode="numeric" placeholder="random"></label><button class="main">Watch a round</button></form>`);
  const steps = el('<div class="steps"></div>');
  tools.append(form, steps);
  form.onsubmit = async e => {
    e.preventDefault();
    const b = form.querySelector('button');
    b.disabled = true; b.textContent = 'Playing…';
    try {
      const r = await api('new', { watch: true, players: +form.players.value, bots: form.bots.value, seed: +form.seed.value || 0, level: 0 });
      await open(r.id);
    } catch (err) { toast(err.message); }
    b.disabled = false; b.textContent = 'Watch a round';
  };

  async function open(id) {
    try { data = await api('replay?id=' + id); } catch (e) { toast(e.message); return; }
    if (!alive) return;
    data.first = data.events.findIndex(e => e.kind === 'play');
    data.id = id; odds = []; at = data.first; stop();
    draw(); forecast(id);
  }

  // The landlord team's chance before every trick, then the result.
  async function forecast(id) {
    const marks = data.events.map((e, i) => (e.kind === 'play' && e.leads ? i : -1)).filter(i => i >= 0).concat(data.events.length);
    for (const i of marks) {
      try {
        const r = await api(`chance?id=${id}&i=${i}&worlds=120`);
        if (!alive || data.id !== id) return;
        odds.push({ at: i, v: r.win, text: `<b>${pct(r.win)}</b> landlord team wins<br>${i < data.events.length ? 'before trick ' + (odds.length + 1) : 'final result'}, about ${Math.round(r.points)} peasant points` });
        drawTime();
      } catch (e) { toast(e.message); return; }
    }
  }

  // state replays the events up to at (exclusive).
  function state() {
    const f = data.state, n = f.cfg.players;
    const s = { ...f, hands: data.hands.map(h => [...h]), trick: [], points: Array(n).fill(0), friends: [], landlord: -1, calls: [], slots: [], voids: Array(n).fill([]), handN: [], best: -1, turn: -1, note: '' };
    data.events.slice(0, at).forEach(e => {
      s.note = '';
      if (e.kind === 'bury') {
        s.landlord = e.seat;
        s.hands[e.seat].push(...data.kitty);
        data.buried.forEach(c => s.hands[e.seat].splice(s.hands[e.seat].indexOf(c), 1));
      } else if (e.kind === 'call') { s.calls = e.calls; s.slots = f.slots.map(() => -1); }
      else if (e.kind === 'solo') s.solo = true;
      else if (e.kind === 'play') {
        if (e.leads) s.trick = [];
        s.trick.push({ seat: e.seat, cards: e.cards, tag: e.attempted.length ? 'throw failed' : '' });
        e.cards.forEach(c => s.hands[e.seat].splice(s.hands[e.seat].indexOf(c), 1));
        s.best = e.best; s.friends = e.friends;
        s.slots = s.slots.map((_, i) => (e.friends.includes(f.slots[i]) ? f.slots[i] : -1));
        s.turn = (e.seat + 1) % n;
        if (e.winner >= 0) { s.points[e.winner] += e.points; s.turn = e.winner; s.note = `${name(e.winner)} took it${e.points ? ` with ${e.points} points` : ''}`; }
      }
    });
    if (at >= data.events.length) s.turn = -1;
    s.handN = s.hands.map(h => h.length);
    return s;
  }

  function draw() {
    const s = state();
    drawFelt(felt, s, { human: human(), turn: s.turn, trick: s.trick, best: s.best, mid: trumpLine(s) + (s.note ? `<div class="calls"><b>${s.note}</b></div>` : '') });
    if (human() === 0) felt.append(el(`<div class="seat" style="left:50%;top:90%"><div class="pod ${s.turn === 0 ? 'turn' : ''}"><div class="who">${s.landlord === 0 ? '<span class="badge">庄</span>' : s.friends.includes(0) ? '<span class="badge friend">友</span>' : ''}You</div><div class="sub num">level ${rankName(s.levels[0])} · ${s.handN[0]} cards${s.points[0] ? ` · ${s.points[0]} pts` : ''}</div></div></div>`));
    hands.replaceChildren();
    const team = data.state.result.team;
    s.hands.forEach((h, p) => {
      const r = el(`<div class="line ${s.turn === p ? 'turn' : ''}"><div class="who2">${name(p)}<span class="dim">${p === team[0] ? 'landlord' : team.includes(p) ? 'friend' : 'peasant'}</span></div></div>`);
      r.append(cardRow(h, s, 'mini'));
      hands.append(r);
    });
    const b = el('<div class="line"><div class="who2">Buried<span class="dim">kitty</span></div></div>');
    b.append(cardRow(data.buried, s, 'mini'));
    hands.append(b);
    steps.replaceChildren();
    const go = (t, f, label) => { const x = el(`<button aria-label="${label}">${t}</button>`); x.onclick = f; steps.append(x); };
    go('⏮', () => jump(data.first), 'Start'); go('−1 trick', () => jump(trick(-1)), 'Previous trick'); go('−1', () => jump(at - 1), 'Back one play');
    go(timer ? 'Pause' : 'Run', run, 'Run or pause'); go('+1', () => jump(at + 1), 'Forward one play'); go('+1 trick', () => jump(trick(1)), 'Next trick'); go('⏭', () => jump(data.events.length), 'End');
    drawTime();
  }

  function drawTime() {
    const r = data.state.result, n = data.events.length;
    const calls = data.state.solo ? 'solo' : data.state.calls.map(callText).join(', ');
    time.replaceChildren(el(`<h3>Landlord team's chance of winning, judged from the landlord's seat</h3>`),
      el(`<div class="dim">${name(r.team[0])} declared ${cardHTML(data.state.decl.Card)} and called ${calls}. ${r.landlordWon ? 'Landlord team' : 'Peasants'} won, ${r.points} peasant points. Click the line to jump. Seed ${data.state.seed}.</div>`));
    const ticks = data.events.map((e, i) => i).filter(i => data.events[i].leads).map((i, k) => ({ at: i - data.first, text: k + 1 }));
    time.append(line(odds.map(o => ({ ...o, at: o.at - data.first })), { count: n - data.first + 1, ticks, now: at - data.first, label: 'Win chance by trick', pick: i => jump(i + data.first) }));
  }

  function trick(d) {
    const marks = data.events.map((e, i) => (e.leads ? i : -1)).filter(i => i >= 0).concat(data.events.length);
    return d > 0 ? marks.find(i => i > at) ?? data.events.length : marks.filter(i => i < at).pop() ?? data.first;
  }
  function jump(i) { at = Math.max(data.first, Math.min(data.events.length, i)); if (at === data.events.length) stop(); draw(); }
  function stop() { clearInterval(timer); timer = null; }
  function run() { if (timer) stop(); else { if (at >= data.events.length) at = data.first; timer = setInterval(() => jump(at + 1), 550); } draw(); }

  const onKey = e => {
    if (!data || /INPUT|SELECT/.test(document.activeElement?.tagName)) return;
    if (e.key === 'ArrowRight') jump(e.shiftKey ? trick(1) : at + 1);
    if (e.key === 'ArrowLeft') jump(e.shiftKey ? trick(-1) : at - 1);
  };
  addEventListener('keydown', onKey);
  if (query.get('id')) open(query.get('id')); else form.requestSubmit();
  return () => { alive = false; stop(); hideTip(); removeEventListener('keydown', onKey); };
}
