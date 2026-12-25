import { el, pct, signed } from './table.js';
import { bar, bars, diverge, dots, INK, lines } from './charts.js';
import { idea } from './odds.js';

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
  const note = (name, text) => out.at(-1).firstElementChild.append(idea(name, text)); // to the last fact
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

  if (r.overrules) {
    const NAMES = { show: 'Shows its called card earlier', keep: 'Keeps its called card longer', cash: 'Cashes a lone ace', call: 'Calls other friends', ruff: 'Discards instead of trumping', bury: 'Buries other cards', declare: 'Declares differently', rest: 'Plays any other card' };
    const o = r.overrules, sum = (list, f) => list.reduce((s, x) => s + f(x), 0), all = sum(o, x => x.gain.mean), rest = o.find(x => x.id === 'rest'), card = sum(o.filter(x => x.id === 'show' || x.id === 'keep'), x => x.gain.mean) / all, top = Math.max(...o.map(x => x.gain.mean));
    const t = el('<table class="edge"><thead><tr><th>What it does differently</th><th class="r">In 100 rounds</th><th class="r">Worth each time</th><th>Levels a round</th></tr></thead><tbody></tbody></table>');
    [...o].sort((a, b) => b.gain.mean - a.gain.mean).forEach(x => {
      const row = el(`<tr><td>${NAMES[x.id]}</td><td class="r">${Math.round(100 * x.times)}</td><td class="r">${plus(x.gain.mean / x.times)}</td><td></td></tr>`);
      row.lastChild.append(bar(x.gain.mean, top, `${NAMES[x.id]}: ${signed(x.gain.mean, 4)} ± ${x.gain.ci.toFixed(4)} levels a round`, { show: v => signed(v, 3), less: 6 }));
      t.lastChild.append(row);
    });
    fact('Where its edge comes from', [
      `The network and the tuned rules want different things ${sum(o, x => x.times).toFixed(1)} times a round. Each time, both ways can be played to the end to see what the difference is worth. Added up, that is all of the <b>${plus(all)}</b> levels a round the network gains.`,
      `<b>${pct(card)}</b> of it comes from one question: show the called card now, or keep it? Most of the time it simply plays another card, and that adds only ${plus(rest.gain.mean)}.`,
    ], t, cap('One player among the tuned rules, who follows the network whenever the two disagree'));
  }

  const HABITS = "The network's two habits on top of the tuned rules", habits = r.versus?.find(f => f.title === HABITS);
  if (habits && instinct && bigger && r.sizes[HABITS]) {
    const rows = [[7, habits, instinct], ...bigger.map((x, i) => [x.players, r.sizes[HABITS][i], x])].map(([players, two, all]) => ({ players, two: { mean: two.diff ?? two.mean, ci: two.ci }, all: { mean: all.diff ?? all.mean, ci: all.ci } }));
    const hi = Math.max(...rows.flatMap(x => [x.two, x.all]).map(x => x.mean + x.ci)) + 0.02, share = x => x.two.mean / x.all.mean, t = el('<table class="show"><thead><tr><th>Players</th><th class="r">Two habits get you</th><th>Levels a round</th></tr></thead><tbody></tbody></table>');
    rows.forEach(x => {
      const row = el(`<tr><td><b>${x.players}</b></td><td class="r">${pct(share(x))} of it</td><td></td></tr>`);
      row.lastChild.append(dots([{ ...x.two, color: INK.text, name: 'Two habits' }, { ...x.all, color: INK.gold, name: 'The whole network' }], [0, hi]));
      t.lastChild.append(row);
    });
    const link = title => `<a href="#playbook?see=${encodeURIComponent(title)}">`;
    fact('Two habits you can copy', [
      'You can’t play like a neural network, but most of what this one found out fits in two sentences:',
      `When your card is called, ${link('Join whoever is winning')}see who is winning before you show it</a>. When you are the landlord, ${link('Cash your lone aces first')}cash your lone aces</a> before anybody has led their suit.`,
      `Add these two to the tuned rules and you get <b>${pct(Math.min(...rows.map(share)))} to ${pct(Math.max(...rows.map(share)))}</b> of what the whole network gains. <a href="#lab?${new URLSearchParams({ scope: 'seat', field: 'rules', base: '', variant: 'count:Cash=50' })}">Check it yourself</a>`,
    ], t, cap('<i class="key you"></i> the tuned rules with the two habits <i class="key gold"></i> the whole network, both against the tuned rules alone'));
  }

  const holds = r.tells?.holders.filter(h => h.hidden && h.n > 500) ?? [];
  if (holds.length) {
    const worst = holds.reduce((a, b) => (b.fills < a.fills ? b : a));
    fact('A called card is no promise', [
      `The moment your card is called you feel like a friend. But with one copy in your hand and ${worst.hidden === 1 ? 'one more' : 'two more'} hidden, the call ends up yours only <b>${pct(worst.fills)}</b> of the time.`,
      'So count the copies before you give the landlord your tens and kings.',
    ], bars(holds.sort((a, b) => a.fills - b.fills).map(h => ({ name: `You hold ${h.have}`, note: `${h.hidden} more hidden`, value: h.fills, tip: `Out of ${h.n.toLocaleString('en')} times, the call went to the holder ${pct(h.fills)}` })), { label: 'How often a holder becomes the friend', show: v => pct(v), top: 1, left: 130 }), cap('How often you end up as the friend'));
    const [three, two, both] = [[1, 2], [1, 1], [2, 1]].map(([have, hidden]) => holds.find(h => h.have === have && h.hidden === hidden));
    if (three && two && both) note('Equally likely cases', `Take every copy as equally likely to come out first, and you can work it out in your head: 1 in 3 with one of three copies, 1 in 2 with one of two, 2 in 3 with two of three. Measured, it is ${pct(three.fills)}, ${pct(two.fills)} and ${pct(both.fills)}.`);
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
    if (rush.own.mean > rush.own.ci && -rush.team.mean > rush.team.ci) note('A social dilemma', 'Coming out early is good for each friend, but the team does better if they wait. What is best for everybody alone isn’t best for all together. The prisoner’s dilemma is the most famous case of this in game theory.');
  }

  if (r.timing && r.joining && r.showing?.length > 5) {
    const [, net] = r.joining, [, , , count, trial, best] = r.showing, at = (list, lead) => list.findIndex(x => x.lead === lead), behind = net.show[at(net.show, -60)], ahead = net.show[at(net.show, 120)];
    const tables = r.timing.map((t, i) => ({ ...t, color: [INK.gold, INK.text, INK.grey][i] })), leads = tables[0].worth, top = Math.ceil(Math.max(...tables.flatMap(t => t.worth.map(x => Math.abs(x.mean)))) * 2) / 2;
    const [seven, eight, nine] = tables.map(t => t.mark), everyone = r.versus?.find(f => f.scope === 'friend' && f.with === 'count');
    fact('Join whoever is winning', [
      `Until you show your called card you can still end up on either side, so look at the score first. Take the points of the landlord and everybody who has joined, and subtract those of everybody else. Leave out your own, and count the points on the table for whoever is winning them.`,
      `With 7 players, show your card once that lead is about <b>${seven}</b>. With 9 players <b>${nine}</b> will do, and with 8 the landlord’s side only ${eight ? `needs ${eight}` : 'mustn’t be behind'}. This is worth <b>${plus(count.own.mean)}</b> levels in every round in which your card is called${Math.abs(count.own.mean - trial.own.mean) < Math.hypot(count.own.ci, trial.own.ci) ? ', as much as playing the round out 40 times before each decision' : `, playing the round out 40 times before each decision ${plus(trial.own.mean)}`}.`,
      `The network does it too, and nobody told it to: it shows its card <b>${pct(behind.mean)}</b> of the time when the landlord’s side trails by ${-behind.lead}, and <b>${pct(ahead.mean)}</b> when that side leads by ${ahead.lead}. That gets it ${plus(best.own.mean)}.${everyone ? ` If every friend did it, landlords would win ${pct(everyone.winTo)} of the rounds instead of ${pct(everyone.winFrom)}.` : ''}`,
    ], lines(tables.map(t => ({ name: `${t.players} players`, end: `${t.players} players`, color: t.color, points: t.worth.map((x, i) => ({ at: i, v: x.mean })) })), {
      label: 'What showing a called card is worth, by the lead of the landlord’s side', width: 640, height: 300, right: 76, low: -top, high: top, count: leads.length, show: v => (v ? plus(v) : '0'),
      marks: tables.map(t => ({ at: at(leads, t.mark), v: t.worth[at(leads, t.mark)].mean, color: t.color })),
      ticks: leads.map((x, i) => ({ at: i, text: i === 0 ? `≤ −${-x.lead}` : i === leads.length - 1 ? `${x.lead}+` : x.lead < 0 ? `−${-x.lead}` : x.lead })).filter((_, i) => i % 2 === 0),
      tip: i => `The landlord’s side <b>${leads[i].lead ? `leads by ${leads[i].lead}` : 'is level'}</b>. Showing the card now is worth<br>`.replace('leads by -', 'trails by ') + tables.map(t => `${t.players} players: <b>${plus(t.worth[i].mean)}</b> ± ${t.worth[i].ci.toFixed(2)}`).join('<br>'),
    }), cap('What it is worth to show the card now instead of keeping it, in levels, by how many points the landlord’s side leads. The dots are the rule of thumb.'));
  }

  if (r.cashing) {
    const NAMES = { 0: 'Nobody has led its suit yet', 1: 'Its suit was led once', 2: 'Twice', 3: 'More often', pair: 'You hold a second one', called: 'Its suit is called' };
    const [fresh, once, twice] = r.cashing, cash = r.findings?.find(f => f.title === 'As landlord, cash lone aces first'), top = Math.max(...r.cashing.map(x => Math.abs(x.mean)));
    const t = el('<table class="edge both"><thead><tr><th>Your ace</th><th class="r">Takes its trick</th><th>Leading it now is worth</th></tr></thead><tbody></tbody></table>');
    r.cashing.forEach(x => {
      const row = el(`<tr><td>${NAMES[x.id]}</td><td class="r"><b>${pct(x.takes)}</b></td><td></td></tr>`);
      row.lastChild.append(bar(x.mean, top, `${signed(x.mean, 3)} ± ${x.ci.toFixed(3)} levels, from ${x.n.toLocaleString('en')} leads`));
      t.lastChild.append(row);
    });
    if (fresh.mean > fresh.ci) {
      fact('Cash your lone aces first', [
        `While nobody has led its suit, an ace takes the trick <b>${pct(fresh.takes)}</b> of the time. After one lead of the suit it is ${pct(once.takes)}, after two ${pct(twice.takes)}: more and more players are out of it and trump in.`,
        `So as landlord, lead your lone aces before anybody else gets to their suits. That is worth <b>${plus(fresh.mean)}</b> levels each time.${cash ? ` A landlord who sticks to it wins <b>${pct(cash.winTo)}</b> of the rounds instead of ${pct(cash.winFrom)}.` : ''}`,
        'It is too late once the suit has been led, and too early while you can lead two of the same ace together or your friends still have to come out in that suit.',
      ], t, cap('Levels a landlord gains by leading a sure off-suit ace now, against the lead the tuned rules prefer'));
      note('Conditional probability', `There is no such thing as the chance of an ace. It is ${pct(fresh.takes)} given that nobody has led its suit, and ${pct(once.takes)} given that somebody has. Whenever you hear a percentage, ask: given what?`);
    }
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
    const trump = Math.exp(r.tells.tells.find(t => t.name === 'ledTrump').weight), chance = x => pct(x / (x + 2));
    note('Bayes’ rule', `Say the odds that somebody is a friend are 1 to 2, a chance of ${chance(1)}. As measured, leading trumps multiplies them by ${trump.toFixed(2)}. That makes ${trump.toFixed(2)} to 2, or ${chance(trump)}, and doing it again ${(trump * trump).toFixed(2)} to 2, or ${chance(trump * trump)}. With odds, every clue is one multiplication.`);
  }

  if (r.calling) {
    const [trust, doubt] = r.calling;
    fact('The call that fools everybody', [
      'Nobody taught the network this one. Its favourite call is the 1st ace and the <i>2nd</i> king. Now everyone with a king thinks they may be a friend and helps, though most of them never become one.',
      `It gains <b>${plus(trust.diff)}</b> levels a round while people trust their card. Once they know the odds it is worth ${Math.abs(doubt.diff) <= doubt.ci ? 'nothing' : plus(doubt.diff)}, and landlords win ${pct(doubt.winFrom)} instead of ${pct(trust.winFrom)}.`,
    ], diverge(r.calling.map(f => ({ name: f.title.replace('When holders', 'Holders'), value: f.diff, ci: f.ci, tip: `${plus(f.diff)} ± ${f.ci.toFixed(2)} levels a round for the landlord's team<br>wins ${pct(f.winFrom)} → ${pct(f.winTo)}` })), { label: 'What the network’s calls are worth', show: plus, left: 290, whole: true }), cap('Levels a round for the landlord, with the network’s calls instead of the usual two 1st copies'));
    note('Bluffs and equilibria', 'A bluff is only worth something while it is believed. Game theory looks for plans that need no secret: in a Nash equilibrium everybody may know what the others do, and still nobody gains by changing their own plan.');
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
    note('The value of information', 'Information is worth as much as it improves your decisions, and no more. Being told who the friends are sounds like a lot. But if you would play the same cards anyway, it is worth nothing.');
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
    note('The square root law', 'The error of an average shrinks with the square root of the number of tries: four times as many deals only cut it in half. So every further deal brings a little less than the one before.');
  }

  if (r.habits) {
    const t = el('<table class="habits"><thead><tr><th></th><th class="r">Tuned rules</th><th class="r">Network</th></tr></thead><tbody></tbody></table>');
    const show = (h, k) => (h.unit === '%' ? Math.round(h.mean[k]) + '%' : h.mean[k].toFixed(1));
    r.habits.rows.map(h => ({ h, d: Math.abs(h.mean[1] - h.mean[0]), ci: Math.hypot(...h.ci) })).filter(x => x.d > 2 * x.ci && x.d > (x.h.unit === '%' ? 3 : 0.08 * Math.max(...x.h.mean))).sort((a, b) => b.d / Math.max(...b.h.mean) - a.d / Math.max(...a.h.mean))
      .forEach(({ h }) => t.lastChild.append(el(`<tr><td>${h.name}</td><td class="r dim">${show(h, 0)}</td><td class="r"><b>${show(h, 1)}</b></td></tr>`)));
    const lord = r.versus?.find(f => f.scope === 'landlord' && f.with === 'learned');
    const habit = name => r.habits.rows.find(h => h.name === name)?.mean, buried = habit('Points buried'), last = habit('Its side wins the last trick'), alone = r.versus?.find(f => f.with === 'learned:bury');
    if (buried && last && alone && buried[1] > buried[0] + 2 && last[1] > last[0] + 5 && alone.diff < alone.ci) {
      fact('Only bury points you can defend', [
        `The network buries <b>${buried[1].toFixed(1)}</b> points where the rules bury ${buried[0].toFixed(1)}. It can afford to: it keeps more trumps for the end, and its side wins the last trick <b>${Math.round(last[1])}%</b> of the time instead of ${Math.round(last[0])}%.`,
        `Copying only the bury ${alone.diff < -alone.ci ? `costs the rules <b>${size(alone.diff)}</b> levels a round` : 'gains the rules nothing'}. The parts of a strategy have to fit together.`,
      ], bars([{ name: 'Network', value: last[1] / 100, tip: `Buries ${buried[1].toFixed(1)} points` }, { name: 'Tuned rules', value: last[0] / 100, on: false, tip: `Bury ${buried[0].toFixed(1)} points` }], { label: 'How often the landlord’s side wins the last trick', show: v => pct(v), top: 1, left: 130 }), cap('How often the landlord’s side wins the last trick'));
    }
    fact('What the network does differently', [
      'It knows what the tuned rules would do and learned by itself when something else ends better. These are the habits it came up with.', ...(lord && lord.diff > lord.ci ? [`As landlord it wins <b>${pct(lord.winTo)}</b> of its rounds where the rules win ${pct(lord.winFrom)}.`] : []),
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
