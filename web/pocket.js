import { el, pct, signed } from './table.js';

// leaves puts the Playbook on four cards: landlord, friend, peasant, and a joker
// for every seat. Each line says what it is worth and leads to its evidence. A
// line that a new report no longer supports is left out.
export function leaves(r) {
  const idea = (text, title, note) => {
    const f = r.findings?.find(x => x.title === title), weak = (r.sizes?.[title] ?? []).filter(x => x.mean <= x.ci).map(x => x.players);
    return f && f.diff > f.ci && { text, note: note ?? (weak.length ? `No help with ${weak.join(' or ')} players.` : ''), worth: f.diff, to: title };
  };
  const [hide, , rush, join] = r.showing ?? [], marks = r.timing?.map(t => t.mark), doubt = r.tells?.holders.find(h => h.have === 1 && h.hidden === 2);
  const clue = name => r.tells?.tells.find(t => t.name === name) ?? { weight: 0, ci: 0 };
  const lost = r.solo?.filter(s => s.gain.mean + s.gain.ci < 0).at(-1);
  const few = r.thinking?.[0].rules, [waits] = r.atJ ?? [], equal = 1 / (r.atJ?.length || 1), exact = v => (v * 100).toFixed(1) + '%';

  const cards = [
    ['庄', 'gold', 'Landlord', [
      idea('Call alive, never dead', 'Call alive, not dead'),
      idea('Call aces and kings', 'Call aces and kings, not lower cards'),
      idea('Call in your shortest suit', 'Call in your shortest suit'),
      idea('Call two different cards', 'Call two different cards'),
      idea('Make one a 1st copy', 'Call at least one 1st copy'),
      idea('Don’t go solo', "Don't go solo, even with strong trumps", lost && `Not even with ${lost.trumps} trumps.`),
      idea('Never bury an off-suit ace', 'Never bury an off-suit ace'),
      idea('Bury no points', 'Keep points out of the kitty'),
      idea('Lead trumps often', 'As landlord, lead trumps often'),
      idea('Cash lone aces first', 'As landlord, cash lone aces first', 'Before anybody has led their suit.'),
    ]],
    ['友', 'red', 'Your card is called', [
      doubt && { text: 'Count the copies first', note: `With two more hidden, the call ends up yours ${pct(doubt.fills)} of the time.`, to: 'A called card is no promise' },
      marks && join?.own.mean > join.own.ci && { text: `Show it once the landlord’s side leads by ${marks[0]} points`, note: `By ${marks[2]} with 9 players. With 8 it only ${marks[1] ? `needs ${marks[1]}` : 'mustn’t be behind'}. Leave out your own points.`, worth: join.own.mean, who: 'you', to: 'Join whoever is winning' },
      hide && -hide.own.mean > hide.own.ci && { text: 'Don’t hide it to the end', worth: -hide.own.mean, who: 'you', to: 'The friend’s dilemma' },
      rush && -rush.team.mean > rush.team.ci && { text: 'For the team, wait until it wins something', worth: -rush.team.mean, who: 'team', to: 'The friend’s dilemma' },
    ]],
    ['闲', 'blue', 'Peasant', [
      idea('Leave trumps alone', 'As a peasant, leave trumps alone'),
      idea('Guess the friends from how they play', 'Guess the friends from how they play'),
      clue('ledTrump').weight > clue('ledTrump').ci && { text: 'Suspect whoever leads trumps', to: 'What gives a hidden friend away' },
      -clue('ledOther').weight > clue('ledOther').ci && { text: 'Trust whoever leads a suit nobody called', to: 'What gives a hidden friend away' },
    ]],
    ['★', 'ink', 'Every seat', [
      few && few.diff > few.ci && { text: 'Before a big move, picture a few ways the cards could lie', note: `Trying ${r.thinking[0].worlds} before every move is worth ${signed(few.diff)} to a bot.`, to: 'Think before you play' },
      idea('Declare early, even with ordinary trumps', 'Declare early, even with ordinary trumps'),
      idea('Keep pairs together', 'Keep pairs together'),
      waits && waits.win.mean - waits.win.ci > equal && { text: 'At J, let others go first', note: `Wins ${exact(waits.win.mean)} of whole matches instead of ${exact(equal)}.`, to: 'At J, let others go first' },
    ]],
  ];

  return cards.map(([pip, color, title, lines]) => {
    const leaf = el(`<div class="leaf ${color}"><h3><span class="pip">${pip}</span>${title}</h3><span class="pip foot" aria-hidden="true">${pip}</span></div>`);
    lines.filter(Boolean).forEach(l => {
      const b = el(`<button><span>${l.text}${l.note ? `<small>${l.note}</small>` : ''}</span>${l.worth ? `<b>${signed(l.worth)}${l.who ? `<small>${l.who}</small>` : ''}</b>` : ''}</button>`);
      b.onclick = () => evidence(l.to) || (location.hash = 'playbook?see=' + encodeURIComponent(l.to));
      leaf.append(b);
    });
    return leaf;
  });
}

export function pocket(r) {
  const out = el(`<section class="take"><h2 class="big">Four cards for your pocket</h2><p>All of it in short, by role. The numbers are the levels a round it is worth to you, or to your side. Click a line for the evidence.</p>
    <div class="pocket"></div><button class="print">Print the cards</button></section>`);
  out.querySelector('.pocket').append(...leaves(r));
  out.querySelector('.print').onclick = () => print();
  return out;
}

// evidence scrolls to the fact or the idea with this title, if it is on the page.
export function evidence(title) {
  const at = [...document.querySelectorAll('[data-id]')].find(e => e.dataset.id === title);
  if (!at) return false;
  at.scrollIntoView({ block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  at.animate([{ background: '#d9b25f55' }, { background: '#d9b25f55', offset: 0.5 }, { background: 'transparent' }], 2600);
  return true;
}
