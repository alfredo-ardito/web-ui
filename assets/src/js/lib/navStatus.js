// The torrent status in the navbar (owner, 2026-12-08: the sticky bar under
// the navbar was too much).
//
// A chip, hidden until something moves: speed, seeders and cache in a line
// (a phone keeps the icon and the dot), the dot amber while the swarm is what
// holds the transfer back and pink while the plan's cap does. A press opens a
// panel with the whole status block -- the very one the card shows, copied
// into [data-nav-status-host] and kept current by app/resource/status.js, the
// owner of the stream. This module carries no state of the transfer: it reads
// the `torrent-status` event that view dispatches (`moving`, `chip`) and
// decides what is on screen.

// chipFromView is what the chip says of a status view (services/statusview):
// the speed of the last link that shows, the swarm's and the cache's own
// words, and the tone of the links (the cause: swarm/pause amber, plan pink).
export function chipFromView(view) {
    if (!view) return null;
    const nodes = view.nodes || [];
    const segs = (view.segs || []).filter((s) => s && s.show);
    const last = segs[segs.length - 1];
    const tones = segs.map((s) => s.tone);
    let tone = 'flow';
    if (tones.some((t) => t === 'swarm' || t === 'pause')) tone = 'warn';
    else if (tones.includes('plan')) tone = 'plan';
    const word = (n) => (n && n.show && n.value && n.value !== '?' ? n.value : '');
    return {
        speed: last && last.speed ? last.speed : '',
        seeders: word(nodes[0]),
        cache: word(nodes[1]),
        tone,
    };
}

export function initNavStatus(root = document) {
    const el = root.querySelector('#nav-status');
    if (!el) return null;
    const toggle = el.querySelector('[data-nav-status-toggle]');
    const panel = el.querySelector('#nav-status-panel');
    const put = (sel, value) => {
        const n = el.querySelector(sel);
        if (n && n.textContent !== value) n.textContent = value;
        if (n) n.hidden = !value;
    };
    const close = () => {
        if (panel.hidden) return;
        panel.hidden = true;
        toggle.setAttribute('aria-expanded', 'false');
    };
    const open = () => {
        panel.hidden = false;
        toggle.setAttribute('aria-expanded', 'true');
    };
    const onToggle = () => (panel.hidden ? open() : close());
    const onDoc = (e) => { if (!panel.hidden && !el.contains(e.target)) close(); };
    const onKey = (e) => {
        if (e.key === 'Escape' && !panel.hidden) { close(); toggle.focus(); }
    };
    const onStatus = (e) => {
        const d = e.detail;
        if (!d) return;
        const show = !!d.moving;
        if (el.hidden === show) el.hidden = !show;
        if (!show) { close(); return; }
        const chip = d.chip;
        if (!chip) return;
        put('[data-nav-status-speed]', chip.speed);
        put('[data-nav-status-seeders]', chip.seeders);
        put('[data-nav-status-cache]', chip.cache);
        el.dataset.tone = chip.tone;
    };
    toggle.addEventListener('click', onToggle);
    document.addEventListener('click', onDoc);
    document.addEventListener('keydown', onKey);
    document.addEventListener('torrent-status', onStatus);
    return () => {
        toggle.removeEventListener('click', onToggle);
        document.removeEventListener('click', onDoc);
        document.removeEventListener('keydown', onKey);
        document.removeEventListener('torrent-status', onStatus);
        close();
        el.hidden = true;
    };
}
