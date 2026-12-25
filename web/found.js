import { el, pct, signed } from './table.js';
import { bars, diverge, dots, INK, lines } from './charts.js';

// found is the first part of the Playbook: what the studies in the report say,
// one fact with one picture each.
export function found(r, people) {
  const out = [];
  const fact = (title, text, ...pictures) => {
    const s = el(`<section class="fact"><div><h2>${title}</h2>${text.map(t => `<p>${t}</p>`).join('')}</div><div class="pic"></div></section>`);
    s.dataset.id = title;
    s.querySelector('.pic').append(...pictures);
    out.push(s);
  };
  const cap = text => el(`<div class="dim cap">${text}</div>`);
  const plus = v => signed(v, 2), size = v => Math.abs(v).toFixed(2);
  const instinct = r.versus?.find(f => f.scope === 'seat' && f.without === 'rules' && f.with === 'learned'), bigger = r.sizes?.[instinct?.title];
  const style = name => { const c = people.find(x => x.name === name); return c ? `${name} ${c.style}` : name; };

  if (r.fields) {
    const f = r.fields, rows = f.who.map((name, k) => ({ name, ...f.gain[0][k] })).filter((_, k) => k).sort((a, b) => b.mean - a.mean), best = rows[0], k = f.who.indexOf(best.name);
    const tables = f.gain.filter((row, t) => t !== k && row.every((g, i) => i === k || i === t || g.mean < row[k].mean) && row[k].mean > row[k].ci).length;
    const champ = r.champs?.find(c => c.name === best.name), fair = r.champs && 1 / r.champs.length;
    const safe = f.gain[k].every((g, i) => i === k || g.mean < g.ci), deep = r.thinking?.at(-1).network;
    fact(`The best player so far: ${best.name}`, [
      `${style(best.name)} is a neural network. It chooses among the moves the tuned rules suggest, and taught itself when to overrule them by playing the options out. One of them at a table of regulars gains <b>${size(best.mean)}</b> levels a round${bigger ? `, and ${bigger.map(x => `${size(x.mean)} with ${x.players} players`).join(' or ')}` : ''}.${champ && fair ? ` Among ${r.champs.length} different characters it wins <b>${pct(champ.win.mean)}</b> of whole matches, where an equal share is ${pct(fair)}.` : ''}`,
      `It is also the best answer at <b>${tables} of ${f.who.length - 1}</b> other tables, whatever style the rest of the table plays${safe ? ', and nobody else does better at a table full of them' : ''}. <a href="#town">Watch it take over a town</a>`,
      ...(deep?.diff > deep?.ci ? [`With time to think each move through it gains another <b>${size(deep.diff)}</b>. That version is the coach on the <a href="#play">Play</a> page, and the toughest opponent there.`] : []),
    ], diverge(rows.map(x => ({ name: style(x.name), value: x.mean, ci: x.ci, tip: `<b>${style(x.name)}</b>, ${plus(x.mean)} ± ${x.ci.toFixed(2)} levels a round<br>${people.find(p => p.name === x.name)?.about ?? ''}` })), { label: 'What one player gains by style', show: plus, left: 170 }), cap(`Levels a round for one player who switches to this style, when everybody else plays like ${style(f.who[0])}`));
  }

  const holds = r.tells?.holders.filter(h => h.hidden && h.n > 500) ?? [];
  if (holds.length) {
    const worst = holds.reduce((a, b) => (b.fills < a.fills ? b : a));
    fact('A called card is no promise', [
      `The moment your card is called you feel like a friend. But with one copy in your hand and ${worst.hidden === 1 ? 'one more' : 'two more'} hidden, the call ends up yours only <b>${pct(worst.fills)}</b> of the time.`,
      'So count the copies before you give the landlord your tens and kings.',
    ], bars(holds.sort((a, b) => a.fills - b.fills).map(h => ({ name: `You hold ${h.have}`, note: `${h.hidden} more hidden`, value: h.fills, tip: `Out of ${h.n.toLocaleString('en')} times, the call went to the holder ${pct(h.fills)}` })), { label: 'How often a holder becomes the friend', show: v => pct(v), top: 1, left: 130 }), cap('How often you end up as the friend'));
  }

  if (r.showing) {
    const rows = r.showing.slice(0, 4), [hide, wait, rush, join] = rows, ends = rows.flatMap(s => [s.own, s.team]);
    const lo = Math.min(...ends.map(x => x.mean - x.ci)) - 0.03, hi = Math.max(...ends.map(x => x.mean + x.ci)) + 0.03;
    const t = el('<table class="show"><thead><tr><th>Your called card</th><th class="r">You become the friend</th><th>Levels a round</th></tr></thead><tbody></tbody></table>');
    rows.forEach(s => {
      const row = el(`<tr><td><b>${s.name}</b></td><td class="r">${pct(s.friend)}</td><td></td></tr>`);
      row.lastChild.append(dots([{ ...s.own, color: INK.text, name: 'You' }, { ...s.team, color: INK.gold, name: "The landlord's team" }], [lo, hi]));
      t.lastChild.append(row);
    });
    fact('The friend’s dilemma', [
      `Playing your called card at the first chance makes you the friend ${pct(rush.friend)} of the time instead of ${pct(wait.friend)}. That is worth <b>${plus(rush.own.mean)}</b> levels a round to you, and costs the landlord's team <b>${size(rush.team.mean)}</b>.`,
      `Hiding it is the worst choice for yourself: <b>${plus(hide.own.mean)}</b>.${join?.own.mean - join?.own.ci > rush.own.mean ? ` The best is to look at the score first: <b>${plus(join.own.mean)}</b>, and the landlord's team loses only ${size(join.team.mean)}.` : ''}`,
    ], t, cap('<i class="key you"></i> you <i class="key gold"></i> the landlord’s team, both against waiting for a good moment'));
  }

  if (r.joining && r.showing?.length > 5) {
    const [rules, net] = r.joining, [, wait, , count, trial, best] = r.showing, all = net.show, step = all[1].lead - all[0].lead, at = lead => (lead - all[0].lead) / step;
    const behind = all[at(-60)], ahead = all[at(120)], flat = rules.show.map(x => x.mean), everyone = r.versus?.find(f => f.scope === 'friend' && f.with === 'count50');
    const line = (j, name, color) => ({ name, end: name, color, points: j.show.map((x, i) => ({ at: i, v: x.mean, ci: x.ci })) });
    const score = lead => (lead ? `leads by ${lead}` : 'is level').replace('leads by -', 'trails by ');
    fact('Join whoever is winning', [
      `Nobody told the network to look at the score. But while its called card is open, it shows it only <b>${pct(behind.mean)}</b> of the time when the landlord’s side trails by ${-behind.lead}, and <b>${pct(ahead.mean)}</b> when that side leads by ${ahead.lead}. The tuned rules don’t care. So the network wins ${pct(best.asFriend)} of these rounds as a friend and ${pct(best.asPeasant)} as a peasant, the rules ${pct(wait.asFriend)} and ${pct(wait.asPeasant)}.`,
      `You can do it by counting: keep your card until the landlord’s side has <b>50 points more</b> than everybody else, leaving out your own, and then show it. That is worth <b>${plus(count.own.mean)}</b> levels in every round in which your card is called. Playing the round out 40 times before each decision gets ${plus(trial.own.mean)}, and playing like the network all the way ${plus(best.own.mean)}.`,
      ...(everyone ? [`If every friend does this, landlords win ${pct(everyone.winTo)} of the rounds instead of ${pct(everyone.winFrom)}.`] : []),
    ], lines([line(net, 'Network', INK.gold), line(rules, 'Tuned rules', INK.grey)], {
      label: 'How often a player shows a called card, by the lead of the landlord’s side', width: 640, height: 270, right: 96, count: all.length, now: at(50),
      ticks: all.map((x, i) => ({ at: i, text: i === 0 ? `≤ −${-x.lead}` : i === all.length - 1 ? `${x.lead}+` : x.lead < 0 ? `−${-x.lead}` : x.lead })).filter((_, i) => i % 2 === 0),
      tip: i => `The landlord’s side <b>${score(all[i].lead)}</b> and wins ${pct(all[i].chance)} of the time from here<br>The network shows its card ${pct(all[i].mean)} of the time, the tuned rules ${pct(rules.show[i].mean)}`,
    }), cap('How often a player shows a called card, by how many points the landlord’s side leads. The dashed line is a lead of 50.'));
  }

  if (r.tells) {
    const CLUES = { ledTrump: ['Leads trumps', 1], passed: ['Follows the called suit with another card', 1], fed: ['Gives 10 points to the landlord’s side', 10], tookOther: ['Takes a trick from somebody unknown', 1], took: ['Takes a trick from the landlord’s side', 1],
      starved: ['Gives the landlord’s side no points', 1], fedOther: ['Gives 10 points to somebody unknown', 10], ledOther: ['Leads an off suit nobody called', 1], ledCalled: ['Leads the called suit, but not the card', 1] };
    const rows = r.tells.tells.map(t => ({ name: CLUES[t.name][0], value: t.weight * CLUES[t.name][1], ci: t.ci * CLUES[t.name][1] })).sort((a, b) => b.value - a.value);
    rows.forEach(x => { x.tip = `<b>${x.name}</b><br>the odds of being a hidden friend change by ×${Math.exp(x.value).toFixed(2)} (95% interval ×${Math.exp(x.value - x.ci).toFixed(2)} to ×${Math.exp(x.value + x.ci).toFixed(2)})`; });
    fact('What gives a hidden friend away', [
      `Every clue shifts the odds a little. Put together, the first suspect is a friend <b>${pct(r.tells.read.right)}</b> of the time, against ${pct(r.tells.flat.right)} for a blind guess.`,
      'The clearest sign works the other way round: whoever leads an off suit is probably a peasant. <a href="#train">Practise on real positions</a>',
    ], diverge(rows, { label: 'How much each clue changes the odds of being a friend', show: v => '×' + Math.exp(v).toFixed(2), left: 290, colors: [INK.red, INK.blue] }), cap('<i class="key red"></i> more likely a friend <i class="key blue"></i> less likely'));
  }

  if (r.calling) {
    const [trust, doubt] = r.calling;
    fact('The call that fools everybody', [
      'Nobody taught the network this one. Its favourite call is the 1st ace and the <i>2nd</i> king. Now everyone with a king thinks they may be a friend and helps, though most of them never become one.',
      `It gains <b>${plus(trust.diff)}</b> levels a round while people trust their card. Once they know the odds it is worth ${Math.abs(doubt.diff) <= doubt.ci ? 'nothing' : plus(doubt.diff)}, and landlords win ${pct(doubt.winFrom)} instead of ${pct(trust.winFrom)}.`,
    ], diverge(r.calling.map(f => ({ name: f.title.replace('When holders', 'Holders'), value: f.diff, ci: f.ci, tip: `${plus(f.diff)} ± ${f.ci.toFixed(2)} levels a round for the landlord's team<br>wins ${pct(f.winFrom)} → ${pct(f.winTo)}` })), { label: 'What the network’s calls are worth', show: plus, left: 290, whole: true }), cap('Levels a round for the landlord, with the network’s calls instead of the usual two 1st copies'));
  }

  if (r.solo) {
    const last = r.solo.at(-1), first = r.solo[0].trumps, one = Math.round(1 / last.share);
    const point = (s, v) => ({ at: s.trumps - first, v });
    fact('Don’t go solo', [
      `Winning alone counts double, but it hardly ever works. ${last.gain.mean + last.gain.ci < 0 ? 'Even with' : 'It takes'} <b>${last.trumps} or more trumps</b>${last.gain.mean + last.gain.ci < 0 ? '' : ' to break even'}, which happens to one landlord in ${one}: you win ${pct(last.alone)} alone and ${pct(last.called)} with friends.`,
      `With an ordinary hand it costs about <b>${size(r.solo.find(s => s.trumps === 12)?.gain.mean ?? r.solo[0].gain.mean)}</b> levels a round.`,
    ], lines([{ name: 'With friends', color: INK.gold, end: 'With friends', points: r.solo.map(s => point(s, s.called)) }, { name: 'Alone', color: INK.red, end: 'Alone', points: r.solo.map(s => point(s, s.alone)) }], {
      label: 'How often the landlord wins by trumps in hand', width: 640, height: 250, right: 96, count: r.solo.length,
      ticks: r.solo.filter((s, i) => i % 2 === 0 || s === last).map(s => ({ at: s.trumps - first, text: s === last ? s.trumps + '+' : s === r.solo[0] ? '≤' + s.trumps : s.trumps })).filter((t, i, a) => i === a.length - 1 || a.at(-1).at - t.at > 1),
      tip: at => { const s = r.solo[at]; return `<b>${s.trumps}${s === last ? ' or more' : s === r.solo[0] ? ' or fewer' : ''} trumps</b>, ${pct(s.share)} of the hands<br>with friends ${pct(s.called)}, alone ${pct(s.alone)}<br>going solo: ${plus(s.gain.mean)} ± ${s.gain.ci.toFixed(2)} levels`; },
    }), cap('How often the landlord wins, by trumps in hand after the bury'));
  }

  if (r.atJ) {
    const [one, ...rest] = r.atJ, equal = 1 / r.atJ.length, others = rest.reduce((a, c) => a + c.win.mean, 0) / rest.length, big = one.win.mean - one.win.ci > equal, exact = v => (v * 100).toFixed(1) + '%';
    if (big) fact('At J, let others go first', [
      `A landlord who loses at J falls back to the start, and the friends lose half their levels. Somebody who declares at J only when nobody else will, and otherwise plays like everyone, wins <b>${exact(one.win.mean)}</b> of whole matches instead of ${exact(equal)}.`,
    ], bars([{ name: 'Waits at J', value: one.win.mean, tip: `${exact(one.win.mean)} ± ${(one.win.ci * 100).toFixed(1)} of ${one.n.toLocaleString('en')} matches` }, { name: 'The six others', value: others, on: false, tip: `${exact(others)} each` }], { label: 'Matches won by waiting at J', show: exact, top: 0.2, left: 130, mark: { at: equal, text: 'equal share' } }), cap('Share of whole matches won'));
  }

  if (r.knowing) {
    // The one who sees every hand also tries every move, so the one who only does
    // that belongs in between.
    const rows = [...r.knowing], think = r.thinking?.find(d => d.worlds === 40)?.rules;
    if (think) rows.splice(-1, 0, { ...think, title: 'Try every move on 40 possible deals' });
    const memory = rows[0], all = rows.at(-1);
    fact('What you can’t see is most of the game', [
      `Remembering every card is worth only <b>${size(memory.diff)}</b> levels a round to the tuned player, and being told who the friends are changes next to nothing.`,
      `${think ? `Trying out every move on possible deals is worth <b>${size(think.diff)}</b>. ` : ''}Doing that with all hands open is worth <b>${size(all.diff)}</b>, so guess who holds what before you guess who is on whose side.`,
    ], bars(rows.map(f => ({ name: f.title, value: Math.max(0, f.diff), shown: f.diff, tip: `${signed(f.diff, 3)} ± ${f.ci.toFixed(3)} levels a round<br>wins ${pct(f.winFrom)} → ${pct(f.winTo)}` })), { label: 'What information is worth in levels a round', show: (v, x) => plus(x ? x.shown : v), left: 290 }), cap('Levels a round for one player'));
  }

  if (r.thinking && instinct) {
    const t = r.thinking, last = t.at(-1), off = d => Math.abs(d.rules.diff - instinct.diff), same = t.filter(d => off(d) < d.rules.ci).sort((a, b) => off(a) - off(b))[0];
    const start = { rules: { diff: 0, ci: 0 }, network: instinct }, from = { rules: 0, network: instinct.diff };
    const line = (key, name, color) => ({ name, end: name, color, points: [start[key], ...t.map(d => ({ ...d[key], diff: from[key] + d[key].diff }))].map((f, i) => ({ at: i, v: f.diff, ci: f.ci })) });
    const both = [line('network', 'Network', INK.gold), line('rules', 'Tuned rules', INK.grey)], all = both.flatMap(l => l.points);
    const adds = (f, name) => `${name} gains ${plus(f.diff)} ± ${f.ci.toFixed(2)} on its instinct, wins ${pct(f.winFrom)} → ${pct(f.winTo)}`;
    fact('Think before you play', [
      `The calculating players deal the hidden cards in ${last.worlds} ways that fit what they know, play their best ideas out on all of them, and choose what does best on average. That is worth <b>${size(last.rules.diff)}</b> levels a round to somebody who otherwise follows the tuned rules${last.network.diff > last.network.ci ? `, and another <b>${size(last.network.diff)}</b> to the network` : '. The network hardly gains by it: its instinct already says the same'}.`,
      `${same ? `The instinct of the network is about as good as working out ${same.worlds} deals a move by the rules. ` : ''}You can do a little of this yourself: picture two or three ways the big cards could lie, and choose the play that works in most of them.`,
    ], lines(both, {
      label: 'Levels a round by deals played out before every move', width: 640, height: 260, right: 96, low: Math.min(0, ...all.map(p => p.v - p.ci)), high: Math.ceil(Math.max(...all.map(p => p.v + p.ci)) * 10) / 10, count: t.length + 1, show: plus,
      ticks: [{ at: 0, text: 'instinct' }, ...t.map((d, i) => ({ at: i + 1, text: d.worlds }))],
      tip: i => (i ? `<b>${t[i - 1].worlds} deals a move</b><br>${adds(t[i - 1].network, 'The network')}<br>${adds(t[i - 1].rules, 'A player by the rules')}` : `<b>On instinct</b><br>The network is ${plus(instinct.diff)} ± ${instinct.ci.toFixed(2)} levels a round better than the tuned rules`),
    }), cap('Levels a round for one player among the tuned rules, by the deals played out before every move'));
  }

  if (r.habits) {
    const t = el('<table class="habits"><thead><tr><th></th><th class="r">Tuned rules</th><th class="r">Network</th></tr></thead><tbody></tbody></table>');
    const show = (h, k) => (h.unit === '%' ? Math.round(h.mean[k]) + '%' : h.mean[k].toFixed(1));
    r.habits.rows.map(h => ({ h, d: Math.abs(h.mean[1] - h.mean[0]), ci: Math.hypot(...h.ci) })).filter(x => x.d > 2 * x.ci && x.d > (x.h.unit === '%' ? 3 : 0.08 * Math.max(...x.h.mean))).sort((a, b) => b.d / Math.max(...b.h.mean) - a.d / Math.max(...a.h.mean))
      .forEach(({ h }) => t.lastChild.append(el(`<tr><td>${h.name}</td><td class="r dim">${show(h, 0)}</td><td class="r"><b>${show(h, 1)}</b></td></tr>`)));
    const as = scope => r.versus?.find(f => f.scope === scope && f.with === 'learned'), lord = as('landlord'), friend = as('friend'), held = r.versus?.find(f => f.with === 'learned@friend');
    const roles = [held && instinct && held.diff > 0.5 * instinct.diff ? `Most of what it gains, <b>${size(held.diff)}</b> of ${size(instinct.diff)} levels a round, comes from the rounds in which its card is called. It <a href="#playbook?see=${encodeURIComponent('Join whoever is winning')}">joins whoever is winning</a>${friend?.diff < -friend?.ci ? `, which costs the landlord’s team ${size(friend.diff)}` : ''}.` : '',
      lord && lord.diff > lord.ci ? `As landlord it wins <b>${pct(lord.winTo)}</b> of its rounds where the rules win ${pct(lord.winFrom)}.` : ''].filter(Boolean);
    const habit = name => r.habits.rows.find(h => h.name === name)?.mean, buried = habit('Points buried'), last = habit('Its side wins the last trick'), alone = r.versus?.find(f => f.with === 'learned:bury');
    if (buried && last && alone && buried[1] > buried[0] + 2 && last[1] > last[0] + 5 && alone.diff < alone.ci) {
      fact('Only bury points you can defend', [
        `The network buries <b>${buried[1].toFixed(1)}</b> points where the rules bury ${buried[0].toFixed(1)}. It can afford to: it keeps more trumps for the end, and its side wins the last trick <b>${Math.round(last[1])}%</b> of the time instead of ${Math.round(last[0])}%.`,
        `Copying only the bury ${alone.diff < -alone.ci ? `costs the rules <b>${size(alone.diff)}</b> levels a round` : 'gains the rules nothing'}. The parts of a strategy have to fit together.`,
      ], bars([{ name: 'Network', value: last[1] / 100, tip: `Buries ${buried[1].toFixed(1)} points` }, { name: 'Tuned rules', value: last[0] / 100, on: false, tip: `Bury ${buried[0].toFixed(1)} points` }], { label: 'How often the landlord’s side wins the last trick', show: v => pct(v), top: 1, left: 130 }), cap('How often the landlord’s side wins the last trick'));
    }
    fact('What the network does differently', [
      'It knows what the tuned rules would do and learned by itself when something else ends better. These are the habits it came up with.', ...(roles.length ? [roles.join(' ')] : []),
    ], t);
  }

  if (r.sizes && r.findings && r.balance) {
    const win = [7, 8, 9].map(n => r.balance.find(b => b.players === n)?.landlord), clear = x => Math.abs(x.mean) > x.ci;
    const ideas = r.findings.map(f => ({ name: f.title, at: [{ mean: f.diff, ci: f.ci }, ...(r.sizes[f.title] ?? [])] })).filter(x => x.at.length === 3 && x.at.some(clear));
    const moved = x => Math.max(...x.at.slice(1).map(y => Math.abs(y.mean - x.at[0].mean) - Math.hypot(y.ci, x.at[0].ci)));
    const firm = ideas.filter(x => x.at.every(y => y.mean > y.ci)), turned = ideas.filter(x => x.at[0].mean > -x.at[0].ci && x.at.slice(1).every(y => y.mean < -y.ci));
    const t = el(`<table class="habits"><thead><tr><th>Players</th>${[7, 8, 9].map(n => `<th class="r">${n}</th>`).join('')}</tr></thead><tbody><tr><td>Landlords win</td>${win.map(v => `<td class="r"><b>${pct(v)}</b></td>`).join('')}</tr></tbody></table>`);
    ideas.sort((a, b) => moved(b) - moved(a)).filter(x => moved(x) > 0.02).slice(0, 6)
      .forEach(x => t.lastChild.append(el(`<tr><td>${x.name}</td>${x.at.map(y => `<td class="r ${clear(y) ? '' : 'dim'}" title="± ${y.ci.toFixed(3)}">${plus(y.mean)}</td>`).join('')}</tr>`)));
    fact('Eight players play a different game', [
      `Three friends instead of two make it four against four, and landlords win <b>${pct(win[1])}</b> of the rounds.`,
      `${firm.length} of the ideas below help at every table. These here change the most.${turned.length ? ` ${turned.map(x => `“${x.name}”`).join(' and ')} even turns into a mistake with 8 or 9 players.` : ''}`,
    ], t, cap('Levels a round for whoever follows the idea; grey means no clear effect'));
  }
  return out;
}
