import { api, callText, cardHTML, cardRow, cast, drawFelt, el, pct, rankName, reasons, signed, toast, trumpLine } from './table.js';
import { hideTip, hover, INK, lines } from './charts.js';
import { idea } from './odds.js';

const TABS = { hands: 'Hands', minds: 'Minds', whatif: 'What if' };

// Watch steps through a finished round with every hand visible, shows what each
// player believed, and can change a play to see where that would have led.
export function watch(root, query) {
  let alive = true, data = null, minds = null, at = 0, timer = null, odds = [], tab = 'hands', asked = 0;
  let who = {};
  cast().then(c => { who = c; }).catch(e => toast(e.message));
  let origin = null; // the round a changed one came from: { id, at, odds, result, text }
  const page = el(`<div class="watch"><div class="tools"></div><div class="stage2"><div class="felt"></div><div class="panel"><div class="tabs" role="tablist"></div><div class="pane"></div></div></div><section class="time"></section></div>`);
  root.append(page);
  const tools = page.querySelector('.tools'), felt = page.querySelector('.felt'), tabs = page.querySelector('.tabs'), pane = page.querySelector('.pane'), time = page.querySelector('.time');
  const human = () => data.state.human;
  const name = p => data.state.names[p];

  const form = el(`<form><label>Players <select name="players"><option>7</option><option>8</option><option>9</option></select></label>
    <label>Bots <select name="bots"><option value="rules">Strong</option><option value="characters">Characters</option><option value="search20">Calculating</option><option value="learned">Self-taught</option><option value="think160">Self-taught, calculating</option><option value="greedy">Simple</option></select></label>
    <label>Seed <input name="seed" size="8" inputmode="numeric" placeholder="random"></label><button class="main">Watch a round</button></form>`);
  const steps = el('<div class="steps"></div>');
  tools.append(form, steps);
  form.onsubmit = async e => {
    e.preventDefault();
    const b = form.querySelector('button');
    b.disabled = true; b.textContent = 'Playing…';
    try {
      const r = await api('new', { watch: true, players: +form.players.value, bots: form.bots.value, seed: +form.seed.value || 0, level: 0 });
      origin = null;
      await open(r.id);
    } catch (err) { toast(err.message); }
    b.disabled = false; b.textContent = 'Watch a round';
  };

  async function open(id, from) {
    try { [data, minds] = await Promise.all([api('replay?id=' + id), api('minds?id=' + id)]); } catch (e) { toast(e.message); return; }
    if (!alive) return;
    data.first = data.events.findIndex(e => e.kind === 'play');
    data.id = id; odds = []; at = from ?? data.first; stop();
    draw(); forecast(id);
  }

  // The landlord team's chance before every trick, then the result.
  async function forecast(id) {
    for (const i of starts().concat(data.events.length)) {
      try {
        const r = await api(`chance?id=${id}&i=${i}&worlds=400`);
        if (!alive || data.id !== id) return;
        odds.push({ at: i, v: r.win, points: r.points });
        drawTime();
      } catch (e) { toast(e.message); return; }
    }
  }
  const starts = () => data.events.map((e, i) => (e.leads ? i : -1)).filter(i => i >= 0);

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

  const role = p => { const t = data.state.result.team; return p === t[0] ? 'landlord' : t.includes(p) ? 'friend' : 'peasant'; };
  const peasants = () => data.hands.map((_, p) => p).filter(p => role(p) === 'peasant');
  const mindAt = i => Math.max(0, Math.min(minds.sure.length - 1, i - minds.first));
  // shared is what the peasants think of a seat on average, leaving out the seat itself.
  const shared = (k, seat) => { const ps = peasants().filter(p => p !== seat); return ps.reduce((a, p) => a + minds.sure[k][p][seat], 0) / Math.max(1, ps.length) / 100; };
  const title = p => (data.state.bots === 'characters' && who[name(p)] ? `<b>${name(p)} ${who[name(p)].style}</b><br>${who[name(p)].about}<br>` : '');
  const why = (k, seat) => reasons(minds.tells[k][seat], minds.weights);

  function draw() {
    const s = state(), k = mindAt(at);
    drawFelt(felt, s, {
      human: human(), turn: s.turn, trick: s.trick, best: s.best, mid: trumpLine(s) + (s.note ? `<div class="calls"><b>${s.note}</b></div>` : ''),
      friend: s.hands.map((_, p) => shared(k, p)),
      why: (pod, p) => hover(pod, () => title(p) + (p === s.landlord ? '' : `The peasants think ${name(p)} is on the landlord's team: <b>${pct(shared(k, p))}</b>${s.friends.includes(p) ? '' : why(k, p)}`)),
    });
    if (human() === 0) felt.append(el(`<div class="seat" style="left:50%;top:90%"><div class="pod ${s.turn === 0 ? 'turn' : ''}"><div class="who">${s.landlord === 0 ? '<span class="badge">庄</span>' : s.friends.includes(0) ? '<span class="badge friend">友</span>' : ''}You</div><div class="sub num">level ${rankName(s.levels[0])} · ${s.handN[0]} cards${s.points[0] ? ` · ${s.points[0]} pts` : ''}</div></div></div>`));
    tabs.replaceChildren(...Object.entries(TABS).map(([id, text]) => { const b = el(`<button role="tab" aria-selected="${id === tab}">${text}</button>`); b.onclick = () => { tab = id; draw(); }; return b; }));
    ({ hands: drawHands, minds: drawMinds, whatif: drawWhatIf })[tab](s, k);
    steps.replaceChildren();
    const go = (t, f, label) => { const x = el(`<button aria-label="${label}">${t}</button>`); x.onclick = f; steps.append(x); };
    go('⏮', () => jump(data.first), 'Start'); go('−1 trick', () => jump(trick(-1)), 'Previous trick'); go('−1', () => jump(at - 1), 'Back one play');
    go(timer ? 'Pause' : 'Run', run, 'Run or pause'); go('+1', () => jump(at + 1), 'Forward one play'); go('+1 trick', () => jump(trick(1)), 'Next trick'); go('⏭', () => jump(data.events.length), 'End');
    drawTime();
  }

  // --- the three panels ----------------------------------------------------------

  function drawHands(s) {
    const box = el('<div class="hands"></div>');
    s.hands.forEach((h, p) => {
      const r = el(`<div class="line ${s.turn === p ? 'turn' : ''}"><div class="who2">${name(p)}<span class="dim">${role(p)}</span></div></div>`);
      r.append(cardRow(h, s, 'mini'));
      box.append(r);
    });
    const b = el('<div class="line"><div class="who2">Buried<span class="dim">kitty</span></div></div>');
    b.append(cardRow(data.buried, s, 'mini'));
    box.append(b);
    pane.replaceChildren(box);
  }

  function drawMinds(s, k) {
    const boss = data.state.result.team[0], all = s.hands.map((_, p) => p), cols = all.filter(p => p !== boss);
    const out = s.friends, hidden = cols.filter(p => role(p) === 'friend' && !out.includes(p));
    const t = el(`<table class="minds"><caption>How likely each player thinks the others are on ${name(boss)}'s team, in percent</caption><thead><tr><th></th>${cols.map(p => `<th class="${role(p)}">${name(p)}</th>`).join('')}</tr></thead><tbody></tbody></table>`);
    all.forEach(v => {
      const tr = el(`<tr class="${s.turn === v ? 'turn' : ''}"><th>${name(v)}<span class="dim">${role(v)}</span></th></tr>`);
      cols.forEach(p => {
        const x = minds.sure[k][v][p], known = out.includes(p);
        const td = el(`<td class="${known ? 'known' : ''} ${v === p ? 'self' : ''}" style="--x:${x}%">${known ? '友' : v === p && !x ? '–' : x}</td>`);
        hover(td, () => {
          if (known) return `${name(p)} played a called card, so everybody knows.`;
          if (v !== p) return `${name(v)} about ${name(p)}: <b>${x}%</b>${why(k, p)}`;
          return x ? `${name(v)} holds a called card. <b>${x}%</b> to be the one who fills the call: others may play their copy first.` : `${name(v)} has no called card.`;
        });
        tr.append(td);
      });
      t.querySelector('tbody').append(tr);
    });
    let line;
    if (data.state.solo) line = `${name(boss)} plays alone, and everybody knows it.`;
    else if (!hidden.length) line = 'Every friend is out in the open now.';
    else {
      const open = cols.filter(p => !out.includes(p)), top = open.sort((a, b) => shared(k, b) - shared(k, a))[0];
      const usual = open.reduce((a, p) => a + shared(k, p), 0) / open.length;
      if (shared(k, top) < usual + 0.04) line = `Nobody stands out to the peasants yet. The hidden friend${hidden.length > 1 ? 's are' : ' is'} ${hidden.map(name).join(' and ')}.`;
      else line = `The peasants suspect <b>${name(top)}</b> most, at ${pct(shared(k, top))}. ${hidden.includes(top) ? 'They are right.' : `They are wrong: the hidden friend${hidden.length > 1 ? 's are' : ' is'} ${hidden.map(name).join(' and ')}.`}`;
    }
    pane.replaceChildren(el('<div class="scroll"></div>'), el(`<p class="verdict">${line}</p>`), el('<p class="dim cap">Point at a number to see what gives somebody away. Outlined: what they think of themselves.</p>'));
    pane.firstElementChild.append(t);
    const times = (clue, n = 1) => '×' + Math.exp(n * minds.weights.find(w => w.name === clue).weight).toFixed(2);
    if (!data.state.solo) pane.append(idea('Bayes’ rule', `Before the first trick, everybody else is equally suspicious. After that, each clue multiplies somebody’s odds of being a friend. Here everybody reckons with ${times('ledTrump')} for leading trumps and ${times('ledOther')} for leading a suit that nobody called. One clue proves little, but leading trumps three times already makes ${times('ledTrump', 3)}.`));
  }

  async function drawWhatIf(s) {
    const e = data.events[at], tag = ++asked, id = data.id, i = at;
    if (!e || e.kind !== 'play') { pane.replaceChildren(el('<p class="dim">The round is over. Step back to a play you want to change.</p>')); return; }
    const head = el(`<p>${name(e.seat)} ${e.leads ? 'leads' : 'follows'} in trick ${starts().filter(x => x <= at).length}. Choose another play to see how the round would have gone on.</p>`);
    pane.replaceChildren(head, el('<p class="dim">Trying every option…</p>'));
    let r;
    try { r = await api(`whatif?id=${id}&i=${i}&worlds=200`); } catch (err) { toast(err.message); return; }
    if (!alive || tag !== asked || tab !== 'whatif' || at !== i || data.id !== id) return;
    const list = el('<table class="branches"><thead><tr><th>Play</th><th class="r">Looked like</th><th>What really follows</th><th></th></tr></thead><tbody></tbody></table>');
    const shown = r.options.slice(0, 9).concat(r.options.slice(9).filter(o => o.taken));
    shown.forEach(o => {
      const tr = el(`<tr class="${o.taken ? 'taken' : ''}"><td class="c"></td><td class="r num"><b>${pct(o.win)}</b><div class="dim">${o.behind < 0.005 ? 'best' : signed(-o.behind) + ' lv'}</div></td><td class="num"><i class="key ${o.held ? 'gold' : 'blue'}"></i>${o.held ? 'Landlord team' : 'Peasants'}<div class="dim">${o.then} points</div></td><td class="r"></td></tr>`);
      tr.querySelector('.c').append(cardRow(o.action.cards, s, 'mini'));
      const b = el(`<button ${o.taken ? 'disabled' : ''}>${o.taken ? 'Played' : 'Play this'}</button>`);
      b.onclick = async () => { b.disabled = true; b.textContent = 'Playing…'; await fork(i, o, e); b.disabled = false; b.textContent = 'Play this'; };
      tr.lastElementChild.append(b);
      list.querySelector('tbody').append(tr);
    });
    pane.replaceChildren(head, list, el(`<p class="dim cap">“Looked like” is the chance for ${name(e.seat)}'s side as ${name(e.seat)} could judge it. The rest is what the real cards would have done.</p>`));
    const wins = o => o.held === (role(e.seat) !== 'peasant'), n = shown.length, k = shown.filter(wins).length;
    if (n > 1) pane.append(idea('Decision and result', `“Looked like” is an average over ${shown[0].n} deals that ${name(e.seat)} had to reckon with. What really follows is one single deal, the real one. There, ${k === n ? `all ${n} of these options win` : k ? `${k} of these ${n} options win${k > 1 ? '' : 's'}, ${wins(shown[0]) ? 'and the one that looked best is among them' : 'but not the one that looked best'}` : `none of these ${n} options wins`}. A good decision can end badly, so judge it by what could be known at the time.`));
  }

  async function fork(i, o, e) {
    try {
      const f = await api(`fork?id=${data.id}&i=${i}`, o.action);
      const text = `${name(e.seat)} played ${o.action.cards.map(cardHTML).join(' ')} instead of ${e.cards.map(cardHTML).join(' ')} in trick ${starts().filter(x => x <= i).length}`;
      if (!origin) origin = { id: data.id, odds: [], result: data.state.result, texts: [], first: data.first };
      if (!origin.odds.length || origin.id === data.id) origin.odds = odds;
      origin.at = i; origin.texts = [...origin.texts, text];
      await open(f.id, i + 1);
    } catch (err) { toast(err.message); }
  }

  // --- the timeline ----------------------------------------------------------------

  const outcome = r => `${r.landlordWon ? 'landlord team' : 'peasants'} won with ${r.points} peasant points`;

  function drawTime() {
    const r = data.state.result, n = data.events.length, base = data.first;
    const calls = data.state.solo ? 'went solo' : 'called ' + data.state.calls.map(callText).join(', ');
    time.replaceChildren();
    const head = el(`<div class="head"><div><h3>Landlord team's chance of winning, judged from the landlord's seat</h3>
      <div class="dim">${name(r.team[0])} declared ${cardHTML(data.state.decl.Card)} and ${calls}. In the end the ${outcome(r)}. Seed ${data.state.seed}. Click the line to jump.</div></div></div>`);
    if (origin) {
      const back = el('<button>Back to the real round</button>');
      back.onclick = () => { const id = origin.id, i = origin.at; origin = null; open(id, i); };
      const box = el(`<div class="changed"><div><b>Changed round.</b> ${origin.texts.join('; then ')}. The ${outcome(r)}. ${r.landlordWon === origin.result.landlordWon ? 'The same side wins either way' : '<b>That turns the round around</b>'} (really ${origin.result.points} points).</div></div>`);
      box.append(back);
      head.append(box);
    }
    time.append(head);
    const ticks = starts().map((i, k) => ({ at: i - base, text: k + 1 }));
    const near = (list, i) => list.filter(o => o.at <= i + base).at(-1);
    const tip = i => { const o = near(odds, i); return o ? `<b>${pct(o.v)}</b> landlord team wins, about ${Math.round(o.points)} peasant points${origin && near(origin.odds, i) ? `<br>${pct(near(origin.odds, i).v)} in the real round` : ''}` : ''; };
    const shift = list => list.map(o => ({ at: o.at - base, v: o.v }));
    const series = [{ points: shift(odds), color: '#d9b25f' }];
    if (origin) series.push({ points: shift(origin.odds), color: INK.grey, width: 1.5 });
    const turns = moments();
    time.append(lines(series, { count: n - base + 1, ticks, now: at - base, label: 'Win chance by trick', tip, pick: i => jump(i + base), right: 70, marks: turns.map(m => ({ at: m.to - base, v: m.v, text: `${m.d > 0 ? '+' : '−'}${Math.abs(Math.round(m.d * 100))}` })) }));

    // How exposed each real friend was, against the wrong guess that did best.
    if (!data.state.solo && r.team.length > 1) {
      const row = seat => minds.sure.map((_, k) => ({ at: k, v: shared(k, seat) }));
      const wrong = peasants().map(p => [p, Math.max(...minds.sure.slice(0, Math.ceil(minds.sure.length * 0.7)).map((_, k) => shared(k, p)))]).sort((a, b) => b[1] - a[1])[0][0];
      const cols = r.team.slice(1).map(p => ({ points: row(p), color: INK.red, step: true, end: name(p) }));
      cols.push({ points: row(wrong), color: INK.grey, width: 1.5, step: true, end: name(wrong) });
      time.append(el(`<h3 class="gap">What the peasants think: <i class="key red"></i> the real friends <i class="key grey"></i> ${name(wrong)}, a peasant</h3>`),
        lines(cols, { count: n - base + 1, now: at - base, height: 120, right: 70, label: 'How sure the peasants are about each friend', pick: i => jump(i + base),
          tip: i => cols.map(c => `${c.end} <b>${pct(c.points[Math.min(c.points.length - 1, i)].v)}</b>`).join('<br>') }));
    }
    if (turns.length) {
      const box = el('<div class="turns"><span class="dim">Turning points</span></div>');
      turns.forEach(m => { const b = el(`<button>Trick ${m.trick}: ${m.text}, <span class="num">${pct(m.v - m.d)} → ${pct(m.v)}</span></button>`); b.onclick = () => jump(m.from); box.append(b); });
      time.append(box);
    }
    if (odds.length) time.append(idea('A fair forecast', `The line starts at ${pct(odds[0].v)} and ends at 0% or 100%, when nothing is left to chance. In between every trick is news, so it may jump. But from the landlord’s seat you should never be able to tell which way: if you could, the number would have to be higher or lower already.`));
  }

  // moments are the tricks that moved the landlord team's chance the most.
  function moments() {
    const st = starts();
    return odds.slice(1).map((o, k) => {
      const from = odds[k].at, last = data.events[(st[k + 1] ?? data.events.length) - 1];
      return { from, to: o.at, trick: k + 1, v: o.v, d: o.v - odds[k].v, text: `${name(last.winner)} took ${last.points ? last.points + ' points' : 'it'}` };
    }).filter(m => Math.abs(m.d) >= 0.13).sort((a, b) => Math.abs(b.d) - Math.abs(a.d)).slice(0, 3).sort((a, b) => a.from - b.from);
  }

  function trick(d) {
    const marks = starts().concat(data.events.length);
    return d > 0 ? marks.find(i => i > at) ?? data.events.length : marks.filter(i => i < at).pop() ?? data.first;
  }
  function jump(i) { hideTip(); at = Math.max(data.first, Math.min(data.events.length, i)); if (at === data.events.length) stop(); draw(); }
  function stop() { clearInterval(timer); timer = null; }
  function run() { if (timer) stop(); else { if (at >= data.events.length) at = data.first; timer = setInterval(() => jump(at + 1), 550); } draw(); }

  const onKey = e => {
    if (!data || /INPUT|SELECT/.test(document.activeElement?.tagName)) return;
    if (e.key === 'ArrowRight') jump(e.shiftKey ? trick(1) : at + 1);
    if (e.key === 'ArrowLeft') jump(e.shiftKey ? trick(-1) : at - 1);
  };
  addEventListener('keydown', onKey);
  if (query.get('tab') in TABS) tab = query.get('tab');
  if (query.get('id')) open(query.get('id')); else { form.seed.value = query.get('seed') ?? ''; if (query.get('bots')) form.bots.value = query.get('bots'); form.requestSubmit(); }
  return () => { alive = false; stop(); hideTip(); removeEventListener('keydown', onKey); };
}
