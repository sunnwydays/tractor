import { play } from './play.js';
import { watch } from './watch.js';
import { lab, playbook } from './lab.js';

const pages = { play, watch, lab, playbook };
let leave = null;

function route() {
  const [name, query] = (location.hash.slice(1) || 'play').split('?');
  const page = pages[name] ? name : 'play';
  if (leave) leave();
  document.querySelectorAll('nav a').forEach(a => a.classList.toggle('on', a.hash === '#' + page));
  const root = document.getElementById('page');
  root.replaceChildren();
  root.scrollTop = 0;
  leave = pages[page](root, new URLSearchParams(query)) || null;
}
addEventListener('hashchange', route);
route();
