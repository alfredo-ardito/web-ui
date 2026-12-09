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
    // The word of the link that says something: the last one moving, else
    // one that rests (the swarm's "buffer full", "paused"), else the last
    // one's own -- not the viewer's bare dash between two HLS segments, which
    // hid "buffer full" from the chip.
    const moving = segs.filter((x) => x.on);
    const resting = segs.filter((x) => x.tone === 'pause');
    const last = moving[moving.length - 1] || resting[0] || segs[segs.length - 1];
    const tones = segs.map((s) => s.tone);
    let tone = 'flow';
    if (tones.some((t) => t === 'swarm' || t === 'pause')) tone = 'warn';
    else if (tones.includes('plan')) tone = 'plan';
    const word = (n) => (n && n.show && n.value && n.value !== '?' ? n.value : '');
    return {
        // A bare dash is no reading: the chip leaves the speed out rather
        // than say "— Mbps" (nobody's receiving, or between two segments).
        speed: last && last.speed && !/^[—–-]/.test(last.speed.trim()) ? last.speed : '',
        seeders: word(nodes[0]),
        cache: word(nodes[1]),
        tone,
    };
}

// The navbar is drawn again from every swap of the page (data-async-update-
// nav: a file picked, a film opened from Continue Watching), so the chip is
// looked up each time it is needed, never kept; the last word is kept and
// drawn into the new one by the next message (status.js sends one a second
// while something moves).
export function initNavStatus(root = document) {
    if (!root.querySelector('#nav-status')) return null;
    const doc = root;
    const chipEl = () => doc.querySelector('#nav-status');
    const part = (sel) => { const e = chipEl(); return e && e.querySelector(sel); };
    const put = (sel, value) => {
        const n = part(sel);
        if (!n) return;
        if (n.textContent !== value) n.textContent = value;
        n.hidden = !value;
    };
    const setOpen = (open) => {
        const panel = part('#nav-status-panel');
        const toggle = part('[data-nav-status-toggle]');
        if (!panel || !toggle || panel.hidden === !open) return;
        panel.hidden = !open;
        toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
    };
    const onClick = (e) => {
        const el = chipEl();
        if (!el) return;
        if (e.target.closest && e.target.closest('[data-nav-status-toggle]')) {
            setOpen(el.querySelector('#nav-status-panel').hidden);
        } else if (!el.contains(e.target)) {
            setOpen(false);
        }
    };
    const onKey = (e) => {
        if (e.key !== 'Escape') return;
        const panel = part('#nav-status-panel');
        if (panel && !panel.hidden) { setOpen(false); part('[data-nav-status-toggle]').focus(); }
    };
    const onStatus = (e) => {
        const d = e.detail;
        const el = chipEl();
        if (!d || !el) return;
        const show = !!d.moving;
        if (el.hidden === show) el.hidden = !show;
        if (!show) { setOpen(false); return; }
        const chip = d.chip;
        if (!chip) return;
        put('[data-nav-status-speed]', chip.speed);
        put('[data-nav-status-seeders]', chip.seeders);
        put('[data-nav-status-cache]', chip.cache);
        el.dataset.tone = chip.tone;
    };
    doc.addEventListener('click', onClick);
    doc.addEventListener('keydown', onKey);
    doc.addEventListener('torrent-status', onStatus);
    return () => {
        doc.removeEventListener('click', onClick);
        doc.removeEventListener('keydown', onKey);
        doc.removeEventListener('torrent-status', onStatus);
        setOpen(false);
        const el = chipEl();
        if (el) el.hidden = true;
    };
}
