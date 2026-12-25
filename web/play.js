import {
  api, balance, callText, card, cardHTML, cardRow, cast, counter, drawFelt, el, leadOf, markOf, pct, pointsOf, rankName, reasons, report, seal,
  signed, sleep, sorted, SUITS, toast, trumpLine,
} from './table.js';
import { hideTip, hover } from './charts.js';
import { idea } from './odds.js';
import { leaves } from './pocket.js';

const save = (k, v) => localStorage.setItem('ff.' + k, JSON.stringify(v));
const load = (k, d) => { try { return JSON.parse(localStorage.getItem('ff.' + k)) ?? d; } catch { return d; } };

let st = null; // the last reply; kept across pages
let logs = [];
let seats = []; // who sits where
let who = {}; // the characters by name
let found = null; // what the lab measured, for the card shown while the coach is off

export function play(root) {
  let alive = true, busy = false, picked = new Set(), advice = null, asked = 0;
  let coach = load('coach', true), speed = load('speed', 1), known = [];
  const page = el(`<div class="play ${st ? '' : 'empty'}"><section class="stage"><div class="felt"></div><div class="hand"></div><div class="bar"></div></section><aside class="side"></aside></div>`);
  root.append(page);
  const felt = page.querySelector('.felt'), hand = page.querySelector('.hand'), bar = page.querySelector('.bar'), side = page.querySelector('.side');
  const wait = ms => sleep(ms / speed);
  const name = p => seats[p];
  const fix = t => t.replace(/seat (\d)/g, (_, k) => name(k - 1));
  cast().then(c => { who = c; }).catch(e => toast(e.message));
  if (!found) report().then(r => { found = r; if (alive && !coach) drawSide(); }).catch(() => {});

  // --- drawing ---------------------------------------------------------------

  function mid(d) {
    if (d.rank) return trumpLine(d);
    if (d.decl.Player >= 0) return `<div class="big">${cardHTML(d.decl.Card)}${d.decl.Count > 1 ? ' ×' + d.decl.Count : ''}</div><div class="calls">declared by ${name(d.decl.Player)}</div>`;
    return '<div class="calls">Nobody has declared yet</div>';
  }

  function drawTable(d, extra = {}) {
    const read = advice && coach && advice.friend.length ? advice : null;
    drawFelt(felt, d, { human: 0, turn: d.phase === 'done' ? -1 : d.toAct, trick: d.trick, best: d.trick.length ? d.best : -1, friend: read?.friend, why: (pod, p) => about(pod, p, d, read), mid: mid(d), ...extra });
  }

  // about explains a seat: whose style it is, and what gives them away.
  function about(pod, p, d, read) {
    const c = d.bots === 'characters' ? who[name(p)] : null;
    const guess = read && p !== d.landlord && d.slots.some(x => x < 0);
    if (!c && !guess) return;
    hover(pod, () => (c ? `<b>${c.name} ${c.style}</b><br>${c.about}` : `<b>${name(p)}</b>`) + (guess ? `<div style="margin-top:6px">On ${d.landlord ? name(d.landlord) + "'s" : 'your'} team: <b>${pct(read.friend[p])}</b></div>${d.friends.includes(p) ? '' : reasons(read.tells[p], read.weights)}` : ''));
  }

  function drawHand(cards, d, fresh = []) {
    hand.replaceChildren();
    const list = sorted(cards, d, d.levels[0]);
    const width = hand.clientWidth || 800, cw = innerWidth < 980 ? 46 : 58;
    hand.style.setProperty('--lap', Math.max(-0.82, Math.min(-0.25, ((width - cw * 2) / Math.max(1, list.length - 1) - cw) / cw)));
    const tips = coach && advice && advice.options[0] ? [...advice.options[0].action.cards] : [];
    let last = null;
    list.forEach((c, i) => {
      const b = card(c, d, 'button');
      const g = d.group ? d.group[c] : -1;
      if (last !== null && g !== last && d.group) b.classList.add('gap');
      last = g;
      const id = c + ':' + list.slice(0, i).filter(x => x === c).length;
      if (picked.has(id)) b.classList.add('up');
      const tip = tips.indexOf(c);
      if (tip >= 0) { tips.splice(tip, 1); b.classList.add('hint'); }
      if (fresh.includes(c)) b.classList.add('deal');
      b.onclick = () => {
        if (busy) return;
        picked.has(id) ? picked.delete(id) : picked.add(id);
        b.classList.toggle('up');
        drawBar();
      };
      hand.append(b);
    });
  }

  const chosen = () => [...picked].map(k => +k.split(':')[0]);
  const calledMine = () => st.landlord !== 0 && !st.friends.includes(0) && st.calls.some((c, i) => st.slots[i] < 0 && st.hand.includes(c.card));

  function button(text, go, main, off) {
    const b = el(`<button class="${main ? 'main' : ''}">${text}</button>`);
    b.disabled = !!off;
    b.onclick = go;
    return b;
  }

  function drawBar() {
    bar.replaceChildren();
    const say = t => bar.append(el(`<span class="say">${t}</span>`));
    if (!st || busy) return;
    if (st.rank) {
      const role = st.landlord === 0 ? '<span class="badge">庄</span> Landlord' : st.friends.includes(0) ? '<span class="badge friend">友</span> Friend' : calledMine() ? 'You hold a called card' + (coach && advice?.friend.length ? `, ${pct(advice.friend[0])} to be the friend` : '') : 'Peasant';
      bar.append(el(`<span class="say me">${role} · level ${rankName(st.levels[0])}${st.points[0] ? ` · ${st.points[0]} points` : ''}</span>`));
    }
    if (st.phase === 'deal') {
      say(st.dealt < st.cfg.players * st.handSize ? `${st.hand.length} of ${st.handSize} cards dealt` : 'All cards are dealt');
      for (const a of st.declares) bar.append(button(`Declare ${cardHTML(a.card)}${a.count > 1 ? ' ×' + a.count : ''}`, () => act(a), true));
      bar.append(button('Pass', () => act({ kind: 'pass' })));
    } else if (st.phase === 'bury') {
      const n = picked.size, pts = chosen().reduce((s, c) => s + pointsOf(c), 0);
      say(`You are the landlord. Bury ${st.cfg.kitty} cards${n ? ` · ${n} picked, ${pts} points` : ''}`);
      bar.append(button('Bury', () => act({ kind: 'bury', cards: chosen() }), true, n !== st.cfg.kitty));
    } else if (st.phase === 'play') {
      say(st.trick.length ? 'Your turn to follow' : 'Your lead');
      bar.append(button('Play', () => act({ kind: 'play', cards: chosen() }), true, !picked.size));
      if (picked.size) bar.append(button('Clear', () => { picked.clear(); drawHand(st.hand, st); drawBar(); }));
    } else if (st.phase === 'done') {
      bar.append(button('Show result', result, true));
    }
  }

  function drawSide() {
    side.replaceChildren();
    if (!st) return;
    const box = el(`<section><h3>Coach <button aria-pressed="${coach}">${coach ? 'On' : 'Off'}</button></h3></section>`);
    box.querySelector('button').onclick = () => {
      coach = !coach; save('coach', coach);
      advice = null;
      redraw(); ask();
    };
    if (coach) {
      if (advice) box.append(...rated(advice), ...explained(advice));
      else box.append(el(`<div class="dim">${st.phase === 'done' ? 'The round is over. Review it to see where levels were won or lost.' : busy ? 'Waiting for your turn' : 'Playing out possible deals…'}</div>`));
    } else {
      box.append(el('<div class="dim">Turn it on to see your options rated. Without it, this is what the Playbook says for your seat.</div>'));
      if (found) box.append(leaves(found)[!st.rank ? 3 : st.landlord === 0 ? 0 : st.friends.includes(0) || calledMine() ? 1 : 2]);
    }
    side.append(box);
    if (st.rank) side.append(counter(st, advice?.unseen));
    const log = el('<section><h3>This round</h3><div class="log"></div></section>');
    logs.slice().reverse().forEach(l => log.lastElementChild.append(el(`<div>${l}</div>`)));
    side.append(log);
    const sp = el(`<section class="dim">Seed <span class="num">${st.seed}</span>, round ${st.round}. Speed <select aria-label="Speed"><option value="0.6">slow</option><option value="1">normal</option><option value="2.5">fast</option></select> <button>New match</button></section>`);
    sp.querySelector('select').value = speed;
    sp.querySelector('select').onchange = e => { speed = +e.target.value; save('speed', speed); };
    sp.querySelector('button').onclick = setup;
    side.append(sp);
  }

  function rated(a) {
    const sure = a.friend[0] ?? 0;
    const side = !st.rank ? '' : sure === 1 || st.landlord === 0 ? ' (landlord team)' : sure ? `. ${pct(sure)} that you become a friend` : ' (peasants)';
    const out = [el(`<div><div class="chance"><b class="num">${pct(a.win)}</b><span class="dim">chance your side wins${side}</span></div><div class="meter"><i style="width:${a.win * 100}%"></i></div></div>`)];
    if (a.phase === 'play' && calledMine() && sure === 1) out.push(el(`<div class="balance">Nobody else can still play the card that you hold. You are on ${name(st.landlord)}'s team, so show it when that helps.</div>`));
    else if (a.phase === 'play' && calledMine() && sure) {
      const box = balance(st), show = a.options.find(o => o.shows), keep = a.options.find(o => !o.shows), gain = show && keep ? keep.behind - show.behind : 0;
      const say = !show ? (leadOf(st) >= markOf(st.cfg.players) ? 'It can’t be shown in this trick.' : '') : !keep ? 'This time you have no other choice.'
        : Math.abs(gain) < Math.max(0.05, 2 * (gain > 0 ? keep : show).se) ? 'Played out, both are about as good right now.' : `Played out, ${gain > 0 ? 'showing' : 'keeping'} it now is worth ${Math.abs(gain).toFixed(2)} levels more.`;
      if (say) box.append(el(`<div class="dim">${say}</div>`));
      out.push(box);
    }
    const list = el('<div></div>');
    a.options.slice(0, 6).forEach((o, i) => list.append(optionRow(o, i, a, () => {
      if (busy || a !== advice) return;
      if (o.action.kind === 'play' || o.action.kind === 'bury') {
        picked.clear();
        const n = {};
        o.action.cards.forEach(c => { n[c] = (n[c] ?? -1) + 1; picked.add(c + ':' + n[c]); });
        drawHand(st.hand, st); drawBar();
      } else act(o.action);
    })));
    out.push(list);
    return out;
  }

  // explained says where the coach's numbers come from.
  function explained(a) {
    const top = a.options[0], seen = a.options.slice(0, 6), often = seen.reduce((x, o) => (o.win > x.win ? o : x));
    const out = [idea('Conditional probability', `The coach deals the cards you can’t see in ${top.n} ways that fit what you know, and plays each of them to the end. Your side won ${Math.round(top.win * top.n)} of them, so your chance is ${pct(top.win)}. Every card that falls rules some of those deals out, and the number moves.`)];
    const open = st.slots.some(x => x < 0) ? a.friend.map((x, p) => [x, p]).filter(([, p]) => p && p !== st.landlord && !st.friends.includes(p) && !st.slots.includes(p)).sort((x, y) => y[0] - x[0]) : [];
    if (pct(often.win) !== pct(top.win) && top.swing - often.swing > 0.03) out.push(idea('Expected value', `Another option wins more often, ${pct(often.win)} of the time. But on average it brings ${signed(often.swing)} levels, and the best one ${signed(top.swing)}. How much you win or lose counts too, not only how often.`));
    else if (open.length > 1 && open[0][0] > open[1][0] && reasons(a.tells[open[0][1]], a.weights).includes('▲')) out.push(idea('Bayes’ rule', `${name(open[0][1])} is your best guess for a hidden friend, at ${pct(open[0][0])}. Every clue moves that number, by how much more often friends do such a thing than peasants. Point at ${name(open[0][1])} to see the clues.`));
    return out;
  }

  function redraw() {
    if (!st) return;
    drawTable(st); drawHand(st.hand, st); drawBar(); drawSide();
    if (st.phase === 'call' && !busy && !felt.querySelector('.sheet')) caller();
  }

  // --- talking to the server ---------------------------------------------------

  async function ask() {
    const tag = ++asked;
    if (!coach || !st || st.phase === 'done' || st.toAct !== 0 || busy) return;
    try {
      const a = await api(`coach?id=${st.id}&worlds=${st.phase === 'deal' ? 120 : 400}`);
      if (tag !== asked || !alive) return;
      advice = a;
      drawTable(st); drawHand(st.hand, st); drawBar(); drawSide();
    } catch (e) { toast(e.message); }
  }

  async function act(a) {
    if (busy) return;
    busy = true; asked++;
    let next;
    try {
      next = await api('act?id=' + st.id, { card: 0, count: 0, cards: [], calls: [], ...a });
    } catch (e) {
      busy = false; toast(e.message);
      return;
    }
    felt.querySelector('.sheet')?.remove();
    picked.clear(); advice = null;
    await show(next);
  }

  // show plays the events, then settles on the new state.
  async function show(next) {
    busy = true; seats = next.names;
    page.classList.remove('empty');
    const d = st && st.id === next.id && st.round === next.round ? structuredClone(st) : { ...next, phase: 'deal', rank: 0, group: null, landlord: -1, friends: [], calls: [], slots: [], trick: [], points: next.points.map(() => 0), voids: next.voids.map(() => []), handN: next.handN.map(() => 0), hand: [], decl: { Player: -1 } };
    bar.replaceChildren();
    if (d.trick.length === d.cfg.players) d.trick = [];
    drawSide();
    const say = t => logs.push(t);
    const dealTo = async dealt => {
      const n = next.cfg.players;
      const count = Math.min(next.mine.length, Math.max(0, Math.ceil((dealt - ((0 - next.first + n) % n)) / n)));
      while (known.length < count) {
        if (!alive) return;
        const c = next.mine[known.length];
        known.push(c);
        d.handN = d.handN.map(() => known.length);
        d.toAct = -1;
        drawTable(d); drawHand(known, d, [c]);
        await wait(70);
      }
    };
    for (const e of next.events) {
      if (!alive) { st = next; return; }
      if (e.phase === 'deal') {
        await dealTo(e.dealt);
        if (e.kind === 'declare') {
          d.decl = { Player: e.seat, Card: e.card, Count: e.count };
          say(`${name(e.seat)} declared ${cardHTML(e.card)}${e.count > 1 ? ' ×' + e.count : ''}`);
          drawTable(d); await wait(700);
        }
      } else if (e.kind === 'bury') {
        Object.assign(d, { rank: next.rank, suit: next.suit, group: next.group, order: next.order, landlord: e.seat, phase: 'play', calls: [], slots: [] });
        drawTable(d); drawHand(e.seat === 0 ? next.hand : d.hand.length ? d.hand : known, d);
        say(`${name(e.seat)} ${e.seat ? 'is' : 'are'} the landlord and buried ${next.cfg.kitty} cards`);
        seal(felt, d.cfg.players, e.seat, '庄', 'gold');
        if (e.seat) await wait(900);
      } else if (e.kind === 'call' || e.kind === 'solo') {
        d.calls = e.calls; d.slots = e.calls.map(() => -1); d.solo = e.kind === 'solo'; d.landlord = e.seat;
        say(e.kind === 'solo' ? `${name(e.seat)} went solo` : `${name(e.seat)} called ${e.calls.map(callText).join(', ')}`);
        drawTable(d); await wait(900);
      } else if (e.kind === 'play') {
        if (e.leads) d.trick = [];
        d.trick.push({ seat: e.seat, cards: e.cards, tag: e.attempted.length ? 'throw failed' : '' });
        if (e.attempted.length) say(`${name(e.seat)} tried to throw ${e.attempted.map(cardHTML).join(' ')}`);
        d.handN[e.seat] -= e.cards.length;
        d.best = e.best;
        if (e.seat === 0) { const h = [...d.hand]; e.cards.forEach(c => h.splice(h.indexOf(c), 1)); d.hand = h; drawHand(h, d); }
        drawTable(d, { turn: (e.seat + 1) % d.cfg.players, fresh: e.seat, best: e.best });
        await wait(e.seat === 0 ? 220 : 430);
        if (e.winner >= 0) {
          d.points[e.winner] += e.points;
          const fresh = e.friends.filter(f => !d.friends.includes(f));
          d.friends = e.friends;
          fresh.forEach(f => say(`${name(f)} ${f ? 'is' : 'are'} a friend`));
          say(`${name(e.winner)} took the trick${e.points ? ` with ${e.points} points` : ''}`);
          drawTable(d, { turn: e.winner, best: e.winner });
          fresh.forEach(f => seal(felt, d.cfg.players, f, '友', 'red'));
          await wait(fresh.length ? 1500 : 1100);
        }
      }
    }
    if (next.phase === 'deal') await dealTo(next.dealt);
    else if (!next.events.some(e => e.phase !== 'deal') && known.length < next.mine.length) await dealTo(next.dealt);
    busy = false; st = next; picked.clear();
    if (!alive) return;
    redraw();
    if (st.phase === 'done') result(); else ask();
  }

  // --- sheets --------------------------------------------------------------------

  function sheet(html) {
    felt.querySelector('.sheet')?.remove();
    const s = el(`<div class="sheet" role="dialog">${html}</div>`);
    felt.append(s);
    return s;
  }

  function setup() {
    const last = load('setup', { players: 7, bots: 'characters', level: 3 });
    let order = last.order ?? []; // every character, those at the table first
    const s = sheet(`<h2>New match</h2><div class="dim">You against bots, on your house rules. Win by defending A as landlord.</div>
      <form><div class="form">
      <label for="p">Players</label><select id="p"><option>7</option><option>8</option><option>9</option></select>
      <label for="b">Opponents</label><select id="b"><option value="characters">Characters, each with a style of their own</option><option value="greedy">Simple</option><option value="rules">Strong</option><option value="search20">Calculating: they simulate every move</option><option value="learned">Self-taught: a neural network</option><option value="think160">Self-taught and calculating, the toughest</option></select>
      <label for="l">Starting level</label><select id="l">${[3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14].map(r => `<option value="${r}">${rankName(r)}</option>`).join('')}</select>
      <label for="s">Seed</label><input id="s" inputmode="numeric" pattern="[0-9]*" placeholder="random; the same seed deals the same cards">
      </div><div class="meet"></div><div class="acts"></div></form>`);
    const company = () => (s.querySelector('#b').value === 'characters' ? order.slice(0, s.querySelector('#p').value - 1) : []);
    const meet = async () => {
      const box = s.querySelector('.meet'), all = await cast(), everybody = Object.keys(all);
      if (order.length !== everybody.length || everybody.some(n => !order.includes(n))) order = everybody;
      const here = company(), away = everybody.filter(n => !here.includes(n));
      const names = list => list.map(n => `<option value="${n}">${n} ${all[n].style}</option>`).join('');
      box.replaceChildren(...here.map((n, i) => {
        const cell = el(`<div><select aria-label="Seat ${i + 1}">${names([n])}<optgroup label="Not at the table">${names(away)}</optgroup><optgroup label="Swap seats with">${names(here.filter(x => x !== n))}</optgroup></select><div class="dim">${all[n].about}</div></div>`);
        cell.firstChild.onchange = async e => {
          const k = order.indexOf(e.target.value);
          [order[i], order[k]] = [order[k], n];
          await meet();
          box.querySelectorAll('select')[i].focus();
        };
        return cell;
      }));
      if (!here.length) return;
      const mix = button('Shuffle', () => { order = order.map(n => [Math.random(), n]).sort((a, b) => a[0] - b[0]).map(x => x[1]); meet(); });
      const head = el('<div class="mix"><span class="dim">Your company, clockwise from your left</span></div>');
      mix.type = 'button';
      head.append(mix);
      box.prepend(head);
    };
    s.querySelector('#p').onchange = s.querySelector('#b').onchange = meet;
    s.querySelector('#p').value = last.players; s.querySelector('#b').value = last.bots; s.querySelector('#l').value = last.level;
    meet().catch(e => toast(e.message));
    const acts = s.querySelector('.acts');
    if (st) { const c = button('Cancel', () => s.remove()); c.type = 'button'; acts.append(c); }
    acts.append(button('Deal', () => {}, true));
    s.querySelector('form').onsubmit = async e => {
      e.preventDefault();
      const q = { players: +s.querySelector('#p').value, bots: s.querySelector('#b').value, level: +s.querySelector('#l').value };
      save('setup', { ...q, order });
      try {
        const next = await api('new', { ...q, company: company(), seed: +s.querySelector('#s').value || 0 });
        s.remove(); logs = []; known = []; st = null; advice = null;
        await show(next);
      } catch (err) { toast(err.message); }
    };
  }

  function caller() {
    let suit = [0, 1, 2, 3].find(x => x !== st.suit);
    const lens = [0, 1, 2, 3].map(s => st.hand.filter(c => st.group[c] === s).length);
    const picks = new Set(); // "card:which copy"
    const have = c => [...st.hand, ...(st.buried || [])].filter(x => x === c).length;
    const s = sheet('<h2>Call your friends</h2><div class="dim"></div><div class="caller"></div><div class="acts"></div>');
    const nth = ['', '1st', '2nd', '3rd'];
    const says = (mine, dead) => (dead ? 'You hold the rest, so every other copy is a friend.' : mine.length > 1 ? 'The first two copies played join you.'
      : mine[0] === 1 ? 'The first copy played joins you.' : `Only the ${nth[mine[0]]} copy played joins you. Everybody who holds one will hope.`);
    const draw = () => {
      s.querySelector('.dim').textContent = `Pick ${st.cfg.friends} copies in one suit. Whoever plays them joins you.`;
      const body = s.querySelector('.caller');
      body.replaceChildren();
      const line = el('<div class="line"></div>');
      [0, 1, 2, 3].filter(x => x !== st.suit).forEach(x => line.append(button(`${SUITS[x]} you hold ${lens[x]}`, () => { suit = x; picks.clear(); draw(); }, x === suit)));
      body.append(line);
      const cards = [...Array(13).keys()].map(r => suit * 13 + 12 - r).filter(c => st.group[c] === suit).slice(0, 5);
      const calls = [];
      for (const c of cards) {
        const free = st.cfg.decks - have(c), mine = [1, 2, 3].filter(o => picks.has(c + ':' + o)), dead = mine.length > 0 && mine.length === free;
        mine.forEach(o => calls.push({ card: c, ordinal: o, alive: !dead }));
        const row = el(`<div class="line"><b style="width:40px">${cardHTML(c)}</b><span class="dim" style="width:84px">you have ${have(c)}</span></div>`);
        for (let o = 1; o <= free; o++) {
          const id = c + ':' + o, b = button(nth[o], () => { picks.has(id) ? picks.delete(id) : picks.add(id); draw(); }, picks.has(id), !picks.has(id) && picks.size >= st.cfg.friends);
          b.setAttribute('aria-pressed', picks.has(id));
          b.classList.add('nth');
          row.append(b);
        }
        body.append(row);
        if (mine.length) body.append(el(`<div class="dim say">${says(mine, dead)}</div>`));
      }
      const acts = s.querySelector('.acts');
      acts.replaceChildren();
      if (st.cfg.allowSolo) acts.append(button('Go solo', () => act({ kind: 'solo' })));
      acts.append(button('Call', () => act({ kind: 'call', calls }), true, picks.size !== st.cfg.friends));
    };
    draw();
  }

  function result() {
    const r = st.result, mine = r.team.includes(0), won = mine === r.landlordWon;
    const names = p => p.map(name).join(', ');
    const s = sheet(`<h2>${won ? 'Your side won' : 'Your side lost'}</h2>
      <div>${r.landlordWon ? `The landlord team held the peasants to ${r.points} points.` : `The peasants made ${r.points} points.`} Landlord team: ${names(r.team)}.</div>
      <table><tr><td>Points in tricks</td><td class="num">${r.trickPoints}</td></tr>
      <tr><td>Buried points</td><td class="num">${r.kittyPoints}${r.kittyMult ? ` × ${r.kittyMult}` : ', kept by the landlord'}</td></tr>
      <tr><td>Levels gained</td><td class="num">${r.gain}</td></tr></table>
      <table><tr>${st.levels.map((_, i) => `<th>${name(i)}</th>`).join('')}</tr><tr>${st.levels.map((l, i) => `<td class="num">${rankName(l)}${r.newLevels[i] !== l ? ' → <b>' + rankName(r.newLevels[i]) + '</b>' : ''}</td>`).join('')}</tr></table>
      ${r.gameWinner >= 0 ? `<h2>${name(r.gameWinner)} ${r.gameWinner ? 'wins' : 'win'} the match</h2>` : ''}<div class="same dim">Dealing the same cards to the self-taught bot in your seat…</div><div class="acts"></div>`);
    compare(s.querySelector('.same'));
    const acts = s.querySelector('.acts');
    acts.append(button('Close', () => s.remove()), button('See all hands', () => { location.hash = 'watch?id=' + st.id; }), button('Review my play', review));
    if (r.gameWinner < 0) acts.append(button('Next round', async () => {
      try {
        const next = await api('next?id=' + st.id, {});
        s.remove(); known = []; logs = []; advice = null;
        await show(next);
      } catch (e) { toast(e.message); }
    }, true));
    else acts.append(button('New match', setup, true));
  }

  // compare shows what the bot makes of the same cards in the same company, and
  // keeps count over all rounds ever played here.
  async function compare(box) {
    let d;
    try { d = await api('duplicate?id=' + st.id); } catch (e) { box.textContent = e.message; return; }
    const key = `${st.id}:${st.round}`, all = load('skill', { n: 0, sum: 0, sq: 0, last: '' }), gap = d.you.levels - d.bot.levels;
    if (all.last !== key) { all.n++; all.sum += gap; all.sq += gap * gap; all.last = key; save('skill', all); }
    const row = (n, x) => `<tr><td>${n}</td><td>${x.role}</td><td class="num">${x.points}</td><td class="num">${signed(x.levels, x.levels % 1 ? 1 : 0)}</td></tr>`;
    const mean = all.sum / all.n, ci = all.n > 4 ? 1.96 * Math.sqrt(Math.max(all.sq / all.n - mean * mean, 0) / (all.n - 1)) : 0;
    box.className = 'same';
    box.replaceChildren(el(`<table><tr><th>Same cards</th><th>Role</th><th>Peasant points</th><th>Levels</th></tr>${row('You', d.you)}${row('Self-taught bot in your seat', d.bot)}</table>`),
      el(`<div class="dim" title="A win that gains no level counts as half a level">${gap ? `You did ${Math.abs(gap)} level${Math.abs(gap) === 1 ? '' : 's'} ${gap > 0 ? 'better' : 'worse'} than the bot.` : 'You did as well as the bot.'} ${all.n > 1 ? `Over ${all.n} rounds: <b class="num">${signed(mean)}</b>${ci ? ` ± ${ci.toFixed(2)}` : ''} levels a round.` : ''}</div>`));
  }

  async function review() {
    const s = sheet('<h2>Round review</h2><div class="dim say">Playing out each of your decisions…</div><div class="meter"><i style="width:0"></i></div><div class="list"></div><div class="acts"></div>');
    s.querySelector('.acts').append(button('Back', result));
    const list = s.querySelector('.list');
    try {
      const ids = await api('review?id=' + st.id);
      let lost = 0, bad = 0;
      const rows = [];
      for (let k = 0; k < ids.length; k++) {
        const r = await api(`review?id=${st.id}&i=${ids[k]}&worlds=400`);
        if (!alive || !s.isConnected) return;
        s.querySelector('.meter i').style.width = ((k + 1) / ids.length) * 100 + '%';
        const a = r.advice, c = a.options[a.chosen];
        if (a.verdict === 'good') continue;
        bad++; lost += c.behind;
        const row = el(`<details><summary>${a.phase === 'play' ? 'Trick ' + r.trick : { deal: 'Declaring', bury: 'Burying', call: 'Calling friends' }[a.phase]}: <b>${a.verdict}</b>, cost about <span class="num">${c.behind.toFixed(2)}</span> levels</summary></details>`);
        if (r.seen.trick.length) {
          const t = el('<div class="line" style="display:flex;gap:10px;flex-wrap:wrap;margin:8px 0"></div>');
          r.seen.trick.forEach(p => { const x = el(`<div><div class="dim" style="font-size:12px">${name(p.seat)}</div></div>`); x.append(cardRow(p.cards, st, 'mini')); t.append(x); });
          row.append(t);
        }
        [a.options[0], c].forEach((o, i) => row.append(optionRow(o, i ? a.chosen : 0, a, () => {}, i ? 'You chose' : 'Better')));
        rows.push([c.behind, row]);
        rows.sort((x, y) => y[0] - x[0]);
        list.replaceChildren(...rows.map(x => x[1]));
      }
      s.querySelector('.say').textContent = bad ? `${ids.length} decisions, ${bad} worth a second look. Together they cost about ${lost.toFixed(1)} levels.` : `${ids.length} decisions and no clear mistakes. Well played.`;
    } catch (e) { toast(e.message); }
  }

  function optionRow(o, i, a, go, lead) {
    const b = el(`<button class="opt ${i === 0 ? 'best' : ''}"><span class="c"></span><span class="v"><b>${pct(o.win)}</b><small>${i === 0 ? 'best' : signed(-o.behind) + ' lv'}</small></span><span class="n"></span></button>`);
    const c = b.querySelector('.c'), k = o.action;
    if (lead) c.append(el(`<div class="dim" style="font-size:12px">${lead}</div>`));
    if (k.cards.length) c.append(cardRow(k.cards, st, 'mini'));
    else c.append(el(`<span>${k.kind === 'pass' ? 'Pass' : k.kind === 'solo' ? 'Go solo' : k.kind === 'declare' ? 'Declare ' + cardHTML(k.card) + (k.count > 1 ? ' ×' + k.count : '') : k.calls.map(callText).join(', ')}</span>`));
    b.querySelector('.n').textContent = fix(o.note);
    b.onclick = go;
    return b;
  }

  const onKey = e => {
    if (e.key === 'Enter' && !busy && st && st.phase === 'play' && picked.size && document.activeElement?.tagName !== 'BUTTON') act({ kind: 'play', cards: chosen() });
  };
  const onSize = () => { if (st && !busy) drawHand(st.hand, st); };
  addEventListener('keydown', onKey);
  addEventListener('resize', onSize);
  if (st) { known = st.mine.slice(); redraw(); st.phase === 'done' ? result() : ask(); } else { felt.append(el('<div class="mid"></div>')); setup(); }
  return () => { alive = false; hideTip(); removeEventListener('keydown', onKey); removeEventListener('resize', onSize); };
}
