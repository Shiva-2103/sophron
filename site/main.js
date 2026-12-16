{
  const still = matchMedia('(prefers-reduced-motion: reduce)').matches;

  // Copy the install command (the hero button and the closing card)
  const cmd = document.getElementById('cmd').textContent.trim();
  document.querySelectorAll('[data-copy]').forEach((b) => {
    const label = b.querySelector('span');
    b.addEventListener('click', async () => {
      let ok = true;
      try { await navigator.clipboard.writeText(cmd); } catch { ok = false; }
      if (label) label.textContent = ok ? 'Copied' : 'Copy failed';
      b.classList.add('copied');
      setTimeout(() => { if (label) label.textContent = b.dataset.label; b.classList.remove('copied'); }, 1800);
    });
  });

  // The dashboard card tilts up and settles as it scrolls into view
  const stage = document.getElementById('stage'), board = document.getElementById('board');
  let ticking = false;
  const tilt = () => {
    ticking = false;
    const r = stage.getBoundingClientRect(), vh = innerHeight;
    const p = still ? 1 : Math.min(1, Math.max(0, (vh - r.top) / (vh * 0.7)));
    board.style.setProperty('--tilt', (24 * (1 - p)).toFixed(2) + 'deg');
    board.style.setProperty('--rise', (40 * (1 - p)).toFixed(1) + 'px');
    board.style.setProperty('--sc', (0.92 + 0.08 * p).toFixed(3));
  };
  addEventListener('scroll', () => { if (!ticking) { ticking = true; requestAnimationFrame(tilt); } }, { passive: true });
  addEventListener('resize', tilt);
  tilt();

  // Loop the platform strip without a gap
  const ul = document.querySelector('.marquee ul');
  ul.innerHTML += ul.innerHTML.replace(/<li>/g, '<li aria-hidden="true">');

  // How it works: three scenes played like a screen recording
  const scenes = [...document.querySelectorAll('.scene')];
  const tabs = [...document.querySelectorAll('.steps button')];
  const screen = document.getElementById('screen'), cursor = document.getElementById('cursor');
  const approve = document.getElementById('approve'), done = document.getElementById('done');
  const LEN = [3800, 5200, 4200];
  let cur = 0, timers = [], playing = false;
  const later = (ms, fn) => timers.push(setTimeout(fn, ms));
  const clear = () => { timers.forEach(clearTimeout); timers = []; };
  const at = (el, dx, dy) => {
    const s = screen.getBoundingClientRect(), r = el.getBoundingClientRect();
    cursor.style.left = (r.left - s.left + r.width * dx) + 'px';
    cursor.style.top = (r.top - s.top + r.height * dy) + 'px';
  };
  const show = (i, auto) => {
    clear(); cur = i;
    scenes.forEach((s, k) => s.classList.toggle('on', k === i));
    tabs.forEach((t, k) => {
      t.classList.toggle('on', k === i); t.classList.toggle('past', k < i);
      t.setAttribute('aria-selected', String(k === i));
      const bar = t.querySelector('b'); bar.style.transition = 'none'; bar.style.width = k < i ? '100%' : '0';
    });
    approve.classList.remove('press'); done.classList.remove('show'); cursor.classList.remove('show');
    if (i === 1) {
      if (auto) {
        cursor.style.transition = 'none'; at(screen, .82, .9); void cursor.offsetWidth; cursor.style.transition = '';
        later(500, () => { cursor.classList.add('show'); at(approve, .55, .6); });
        later(1900, () => approve.classList.add('press'));
        later(2200, () => { approve.classList.remove('press'); done.classList.add('show'); });
        later(3400, () => cursor.classList.remove('show'));
      } else done.classList.add('show');
    }
    if (auto) {
      const bar = tabs[i].querySelector('b');
      requestAnimationFrame(() => { bar.style.transition = `width ${LEN[i]}ms linear`; bar.style.width = '100%'; });
      later(LEN[i], () => show((i + 1) % scenes.length, true));
    }
  };
  tabs.forEach((t) => t.addEventListener('click', () => show(+t.dataset.go, playing)));
  if (still) show(0, false);
  else {
    const io = new IntersectionObserver((es) => es.forEach((e) => {
      if (e.isIntersecting && !playing) { playing = true; show(cur, true); }
      else if (!e.isIntersecting && playing) { playing = false; clear(); }
    }), { threshold: 0.35 });
    io.observe(document.getElementById('player'));
  }
}
