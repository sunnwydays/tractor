import { api, balance, card, cardHTML, cardRow, counter, drawFelt, el, leadOf, markOf, pct, reasons, signed, sorted, toast, trumpLine } from './table.js';
import { hideTip, hover, spark } from './charts.js';
import { idea } from './odds.js';

const save = v => localStorage.setItem('ff.train', JSON.stringify(v));
const load = () => { try { return { ...blank, ...JSON.parse(localStorage.getItem('ff.train')) }; } catch { return { ...blank }; } };
const blank = { rating: 1200, past: [], done: [], n: 0, right: 0, streak: 0, kind: 'all' };
const ASK = { play: 'What do you play?', friend: 'Who is hiding?', side: 'Show your card?' };

// Train shows positions from simulated rounds: find the best play or the hidden
// friend, or choose a side while a card of yours is called. Puzzles and player
// have ratings, as in chess.
export function train(root) {
  let alive = true, list = [], p = null, answer = null, picked = new Set(), busy = false, asked = 0, me = load();
  const page = el('<div class="play train"><section class="stage"><div class="felt"></div><div class="hand"></div><div class="bar"></div></section><aside class="side"></aside></div>');
  root.append(page);
  const felt = page.querySelector('.felt'), hand = page.querySelector('.hand'), bar = page.querySelector('.bar'), side = page.querySelector('.side');
  const name = q => p.state.names[q];
  const chosen = () => [...picked].map(k => +k.split(':')[0]);

  function next() {
    const open = list.filter(x => (me.kind === 'all' || x.kind === me.kind) && !me.done.includes(x.id));
    if (!open.length) { me.done = me.done.filter(id => !list.some(x => x.id === id && (me.kind === 'all' || x.kind === me.kind))); save(me); return list.length && next(); }
    // One of the dozen closest to the player's level.
    const near = open.sort((a, b) => Math.abs(a.rating - me.rating) - Math.abs(b.rating - me.rating)).slice(0, 12);
    show(near[Math.floor(Math.random() * near.length)].id);
  }

  // show fetches a puzzle. Until it is there, the old one takes no more answers.
  async function show(id) {
    const mine = ++asked;
    busy = true;
    bar.querySelectorAll('button').forEach(b => { b.disabled = true; });
    try {
      const x = await api('puzzle?i=' + id);
      if (!alive || mine !== asked) return;
      p = x; answer = null; picked.clear(); busy = false;
      p.expect = 1 / (1 + 10 ** ((p.rating - me.rating) / 400)); // the player's chance, by the ratings
      p.stake = me.n < 10 ? 64 : 32;
      p.state.friends = [...new Set([...p.state.friends, ...p.state.slots.filter(s => s >= 0)])]; // whoever just showed a called card is out too
      draw();
    } catch (e) {
      toast(e.message);
      if (alive && mine === asked) { busy = false; if (p) drawBar(); }
    }
  }

  // --- answers -----------------------------------------------------------------------

  // settle moves both ratings' idea of the player: score is 1 for right, 0 for wrong.
  function settle(score) {
    const gain = Math.round(p.stake * (score - p.expect));
    me.rating += gain;
    me.past.push(me.rating); if (me.past.length > 200) me.past.shift();
    me.done.push(p.id);
    me.n++; me.right += score === 1; me.streak = score === 1 ? me.streak + 1 : 0;
    save(me);
    return gain;
  }

  async function play() {
    if (busy || answer || !picked.size) return;
    busy = true;
    const mine = asked, cards = chosen(), key = c => [...c].sort((a, b) => a - b).join();
    let o = p.options.find(x => key(x.action.cards) === key(cards));
    try {
      o ??= { ...await api('puzzle?i=' + p.id, { kind: 'play', card: 0, count: 0, cards, calls: [] }), extra: true };
    } catch (e) { toast(e.message); if (mine === asked) busy = false; return; }
    if (!alive || mine !== asked) return;
    busy = false;
    answer = { o, good: o.behind < 0.05 };
    answer.gain = settle(answer.good ? 1 : o.behind < 0.1 ? 0.5 : 0);
    draw();
  }

  function choose(show) {
    if (busy || answer) return;
    const o = p.options.find(x => x.shows === show);
    answer = { o, good: !o.behind };
    answer.gain = settle(answer.good ? 1 : 0);
    draw();
  }

  function accuse(seat) {
    if (busy || answer || p.kind !== 'friend') return;
    answer = { seat, good: p.friends.includes(seat) };
    answer.gain = settle(answer.good ? 1 : 0);
    draw();
  }

  // --- drawing -------------------------------------------------------------------------

  function draw() {
    const st = p.state, hiding = p.kind === 'friend' && !answer;
    hideTip();
    drawFelt(felt, st, {
      human: 0, turn: 0, trick: st.trick, best: st.trick.length ? st.best : -1, friend: answer ? p.friend : null, mid: trumpLine(st),
      why: (pod, q) => {
        if (hiding && q !== st.landlord && !st.friends.includes(q)) {
          pod.classList.add('pick');
          pod.onclick = () => accuse(q);
        }
        if (answer && p.friends.length) {
          if (p.friends.includes(q)) pod.querySelector('.who').prepend(el('<span class="badge friend">友</span>'));
          if (answer.seat === q) pod.classList.add(answer.good ? 'right' : 'wrong');
        }
        if (answer && q !== st.landlord && !st.friends.includes(q)) hover(pod, () => `The bot in your seat thinks ${name(q)} is a friend: <b>${pct(p.friend[q])}</b>${reasons(p.tells[q], p.weights)}`);
      },
    });
    drawHand(); drawBar(); drawSide();
  }

  function drawHand() {
    const st = p.state, cards = sorted(st.hand, st), cw = innerWidth < 980 ? 46 : 58, width = hand.clientWidth || 800;
    hand.replaceChildren();
    hand.style.setProperty('--lap', Math.max(-0.82, Math.min(-0.25, ((width - cw * 2) / Math.max(1, cards.length - 1) - cw) / cw)));
    const best = answer?.o ? [...p.options[0].action.cards] : [];
    let last = null;
    cards.forEach((c, i) => {
      const b = card(c, st, 'button'), id = c + ':' + cards.slice(0, i).filter(x => x === c).length;
      if (last !== null && st.group[c] !== last) b.classList.add('gap');
      last = st.group[c];
      b.classList.toggle('up', picked.has(id));
      if (best.includes(c)) { best.splice(best.indexOf(c), 1); b.classList.add('hint'); }
      if (p.kind === 'play' && !answer) b.onclick = () => { picked.has(id) ? picked.delete(id) : picked.add(id); b.classList.toggle('up'); drawBar(); };
      else b.style.cursor = 'default';
      hand.append(b);
    });
  }

  const role = st => (st.landlord === 0 ? '<span class="badge">庄</span> Landlord' : st.friends.includes(0) ? '<span class="badge friend">友</span> Friend' : st.calls.some((c, i) => st.slots[i] < 0 && st.hand.includes(c.card)) ? `You hold a called card, ${pct(p.friend[0])} to be the friend` : 'Peasant');

  function drawBar() {
    bar.replaceChildren(el(`<span class="say me">${role(p.state)}</span>`));
    const add = (text, go, off) => { const b = el(`<button class="main">${text}</button>`); b.disabled = !!off; b.onclick = go; bar.append(b); };
    if (answer) add('Next puzzle', next);
    else if (p.kind === 'side') { add('Show it', () => choose(true)); add('Keep it', () => choose(false)); }
    else if (p.kind === 'play') { bar.append(el(`<span class="say">${p.state.trick.length ? 'Your turn to follow' : 'Your lead'}</span>`)); add('Play', play, !picked.size); }
    else bar.append(el(`<span class="say">Click the player you suspect${p.friends.length > 1 ? `. ${p.friends.length} friends are still hidden, one is enough` : ''}</span>`));
  }

  function drawSide() {
    const box = el(`<section><h3>${ASK[p.kind]}<span class="dim num">rated ${p.rating}</span></h3></section>`);
    const boss = p.state.landlord ? name(p.state.landlord) + "'s" : 'your', mine = [...new Set(p.state.calls.filter((c, i) => p.state.slots[i] < 0 && p.state.hand.includes(c.card)).map(c => cardHTML(c.card)))];
    if (!answer) box.append(el(`<div class="dim">${{ play: 'The natural move is wrong here. Look at who is winning, what is left, and who your friends might be.',
      side: `Your ${mine.join(' and ')} ${mine.length > 1 ? 'are' : 'is'} called. Show ${mine.length > 1 ? 'one' : 'it'} and you join ${boss} team; until then you can still end up on either side. Who is winning?`,
      friend: `Somebody is on ${boss} team and hasn't said so. How they played gives them away.` }[p.kind]}</div>`));
    else box.append(...{ play: judged, side: sided, friend: unmasked }[p.kind]());
    side.replaceChildren(box, history(), counter(p.state), standing());
  }

  const grade = ({ o, good, gain }) => el(`<div class="grade ${good ? 'good' : 'bad'}">${good ? 'Right' : `Costs ${o.behind.toFixed(2)} levels`} <span class="num">${signed(gain, 0)}</span></div>`);

  function sided() {
    const [best, other] = p.options, rule = leadOf(p.state) >= markOf(p.state.cfg.players) === best.shows, box = balance(p.state);
    box.append(el(`<div class="dim">${rule ? 'The rule of thumb works here.' : 'This is one of the exceptions.'}</div>`));
    return [grade(answer), el(`<div style="margin-bottom:12px">${best.shows ? 'Showing' : 'Keeping'} it wins <b>${pct(best.win)}</b> of the time, ${other.shows ? 'showing' : 'keeping'} it ${pct(other.win)}. Both were played out on 1,200 possible deals.</div>`), box, options()];
  }

  function judged() {
    const { o, good } = answer, best = p.options[0];
    return [grade(answer), el(`<div class="dim">${good ? `It wins ${pct(o.win)} of the time.` : `It wins ${pct(o.win)} of the time, the best play ${pct(best.win)}.`} Every option was played out on 1,200 possible deals.</div>`), options()];
  }

  // options lists the plays with what they are worth.
  function options() {
    const { o } = answer, best = p.options[0];
    const rows = p.options.slice(0, 6);
    if (!rows.includes(o)) rows.push(o);
    const box = el('<div></div>');
    rows.forEach((x, i) => {
      const r = el(`<div class="opt ${x === best ? 'best' : ''} ${x === o ? 'taken' : ''}"><span class="c"></span><span class="v"><b>${pct(x.win)}</b><small>${i ? signed(-x.behind) + ' lv' : 'best'}</small></span><span class="n">${[x === o ? '<b>You</b>' : '', x.note.replace(/seat (\d)/g, (_, k) => name(k - 1))].filter(Boolean).join(': ')}</span></div>`);
      r.querySelector('.c').append(cardRow(x.action.cards, p.state, 'mini'));
      box.append(r);
    });
    return box;
  }

  function unmasked() {
    const { seat, good, gain } = answer, who = good ? seat : [...p.friends].sort((a, b) => p.friend[b] - p.friend[a])[0];
    return [el(`<div class="grade ${good ? 'good' : 'bad'}">${good ? `Right, ${name(seat)} is a friend` : `${name(seat)} is a peasant`} <span class="num">${signed(gain, 0)}</span></div>`),
      el(`<div>${good ? '' : `The friend is <b>${p.friends.map(name).join(' and ')}</b>. `}What gives ${name(who)} away:</div>`),
      el(`<div class="clues">${reasons(p.tells[who], p.weights)}</div>`),
      el('<div class="dim">Point at the other players to compare.</div>')];
  }

  // history is every trick so far, one column per seat.
  function history() {
    const n = p.state.cfg.players, seats = [...Array(n).keys()];
    const box = el(`<section><h3>What happened</h3><div class="wide"><table class="hist"><thead><tr>${seats.map(q => `<th>${name(q)}</th>`).join('')}<th></th></tr></thead><tbody></tbody></table></div><div class="dim cap">› led the trick. Gold took it.</div></section>`);
    p.tricks.forEach(t => {
      const tr = el(`<tr>${seats.map(q => { const x = t.plays.find(y => y.seat === q); return `<td class="${t.winner === q ? 'won' : ''}">${x ? (x === t.plays[0] ? '<i>›</i>' : '') + sorted(x.cards, p.state).map(c => `<span>${c === 53 ? 'BJ' : c === 52 ? 'SJ' : cardHTML(c)}</span>`).join(' ') : ''}</td>`; }).join('')}<td class="r num">${t.winner >= 0 ? t.points : ''}</td></tr>`);
      box.querySelector('tbody').append(tr);
    });
    return box;
  }

  function standing() {
    const n = me.n;
    const box = el(`<section><h3>You <select aria-label="Kind of puzzle"><option value="all">all puzzles</option><option value="play">best plays</option><option value="friend">hidden friends</option><option value="side">show it or keep it</option></select></h3>
      <div class="chance"><b class="num">${me.rating}</b><span class="dim">${n ? `rating. ${me.right} of ${n} right${me.streak > 1 ? `, ${me.streak} in a row` : ''}` : 'rating to start with'}</span></div></section>`);
    if (n > 1) box.append(spark([1200, ...me.past], 'Your rating so far'));
    const up = Math.round(p.stake * (1 - p.expect)), down = Math.round(p.stake * p.expect);
    box.append(idea('A fair bet', `The formula of chess ratings turns the gap between you and this position into your chance of getting it right: ${pct(p.expect)}. A right answer brings +${up}, a wrong one −${down}. On average that is ${p.expect.toFixed(2)} × ${up} − ${(1 - p.expect).toFixed(2)} × ${down}, about 0. So you only climb if you are better than your rating says.`));
    const s = box.querySelector('select');
    s.value = me.kind;
    s.onchange = () => { me.kind = s.value; save(me); next(); };
    return box;
  }

  const onKey = e => { if (e.key === 'Enter' && p && document.activeElement?.tagName !== 'BUTTON') { if (answer) next(); else if (p.kind === 'play') play(); } };
  const onSize = () => { if (p) drawHand(); };
  addEventListener('keydown', onKey);
  addEventListener('resize', onSize);
  api('puzzles').then(l => { if (alive) { list = l; next(); } }).catch(e => { felt.append(el(`<div class="mid">${e.message}</div>`)); });
  return () => { alive = false; hideTip(); removeEventListener('keydown', onKey); removeEventListener('resize', onSize); };
}
