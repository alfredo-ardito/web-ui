// Where the page's fixed top ends, and bringing what a job start produced
// into view.
//
// (This file held the sticky status bar until 2026-12-08; the status now sits
// in the navbar, lib/navStatus.js, so nothing but the navbar is fixed at the
// top and the functions below say so.)

// The navbar's height (`h-[72px]` in partials/nav.html). A plain constant:
// several bundles import it (two bundles, no state).
export const NAVBAR_H = 72;

// A phone on its side, where the player's stage takes the whole window
// (player.css, lib/landscapeFocus.js). The same query in both: a window that
// matches one and not the other would get a full-window stage without
// focus, or focus without the stage. The aspect ratio because orientation is
// the window's, not the phone's: an upright phone whose keyboard shrinks the
// window (an in-app browser that resizes for it) reads ~360x330, "landscape";
// a phone really on its side is 1.78-2.5.
export const FOCUS_MEDIA = '(orientation: landscape) and (max-height: 500px) and (pointer: coarse) and (min-aspect-ratio: 3/2)';

// stickyBottom is where what is fixed at the top of the page ends: the
// navbar. Kept as a function so its callers (reveal, landscapeFocus, the file
// swap in app/resource/get.js) need not know that nothing sits under it.
export function stickyBottom() {
    return NAVBAR_H;
}

// fixedBottom is the same, for what is fixed at the top right now.
export function fixedBottom() {
    return NAVBAR_H;
}

// reveal brings what a job start just produced into view: the Turnstile step,
// the job's log, its card, the player (app/action.js, lib/turnstileAction.js).
// Measured on prod 2026-10-14: the buttons sit at y=640-680 on every screen
// from 390x844 to 1920x1080 and all of that rendered below them, under the
// fold at 768-844 px, with nothing moving the page toward it.
//
// As little as possible, and never against the viewer:
//   - nothing when it is already wholly in view (between what is fixed at
//     the top -- stickyBottom: the navbar -- and the window's bottom);
//   - otherwise its bottom to the fold, but its top never under the bars: a
//     player taller than the space shows from its top;
//   - nothing inside a <dialog> (its own box scrolls; TAR/ZIP);
//   - nothing once the viewer has scrolled themselves since the press
//     (wheel, touch, scroll keys): they went somewhere on purpose. Not seen:
//     dragging the scrollbar, Tab moving focus, a wheel over the Turnstile
//     iframe -- and a press anywhere on the page counts for every job on it.
//   - a player that takes the window (a phone on its side, FOCUS_MEDIA):
//     its stage to the very top, under nothing -- the navbar slides away
//     once it is there (lib/landscapeFocus.js).
// Smooth, unless the viewer asked for reduced motion: then 'instant' -- not
// 'auto', which defers to <html class="scroll-smooth"> and animates anyway.
const GAP = 12;
const SCROLL_KEYS = new Set(['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp', 'Home', 'End', ' ']);

// One record per page, on window: this module is in more than one bundle.
// Order, not time: a press and a wheel in the same millisecond still have a
// "before".
function record(w) {
    if (w.__reveal) return w.__reveal;
    const r = w.__reveal = { seq: 0, pressAt: 0, scrollAt: 0 };
    const mark = () => { r.scrollAt = ++r.seq; };
    w.addEventListener('wheel', mark, { passive: true, capture: true });
    w.addEventListener('touchmove', mark, { passive: true, capture: true });
    w.addEventListener('keydown', (e) => {
        if (!SCROLL_KEYS.has(e.key)) return;
        const t = e.target;
        if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return;
        // Space on a button presses it -- the busy Watch pressed again -- and
        // scrolls nothing. Not on a link: Space there scrolls the page.
        if (e.key === ' ' && t && t.closest && t.closest('button, summary, [role=button]')) return;
        mark();
    }, { capture: true });
    return r;
}

// notePress: a job start was pressed now (lib/actionBusy.js markBusy).
export function notePress(w = window) {
    const r = record(w);
    r.pressAt = ++r.seq;
}

// stillAtPress: the viewer has not scrolled away since the last press.
export function stillAtPress(w = window) {
    const r = record(w);
    return r.scrollAt <= r.pressAt;
}

export function reveal(el, root = document) {
    if (!el || !el.isConnected || el.closest('dialog')) return false;
    const w = el.ownerDocument.defaultView;
    if (!stillAtPress(w)) return false;
    const stage = focusStage(el, w);
    // The stretched player (html.wt-wide): its stage is centred between the
    // navbar and the window's bottom, even when it is already in view -- the
    // film is what the viewer came for, and it fills the window.
    const wide = stage ? null : wideStage(el, w);
    const box = (stage || wide || el).getBoundingClientRect();
    if (!box.height) return false;
    let dy = 0;
    if (wide) {
        const top = stickyBottom(root);
        const room = w.innerHeight - top;
        dy = box.top - (top + Math.max(0, (room - box.height) / 2));
    } else if (stage) {
        dy = box.top;
        stage.dataset.focusVia = 'reveal';
    } else {
        const top = stickyBottom(root) + GAP;
        const bottom = w.innerHeight - GAP;
        if (box.bottom > bottom) dy = box.bottom - bottom;
        if (box.top - dy < top) dy = box.top - top;
    }
    if (Math.abs(dy) < 1) return false;
    const reduce = typeof w.matchMedia === 'function' && w.matchMedia('(prefers-reduced-motion: reduce)').matches;
    w.scrollTo({ top: w.scrollY + dy, behavior: reduce ? 'instant' : 'smooth' });
    return true;
}

// wideStage: the video player's stage in (or at) el while the picture is
// stretched to the window (html.wt-wide, player.css) -- else null. Not in an
// embed and not in fullscreen.
function wideStage(el, w) {
    const doc = el.ownerDocument;
    if (!doc.documentElement.classList.contains('wt-wide') || doc.body.hasAttribute('data-iframe-height')) return null;
    if (doc.fullscreenElement) return null;
    const stage = el.closest('.wt-player-stage') || el.querySelector('.wt-player-stage');
    return stage && stage.querySelector('.wt-player--video') ? stage : null;
}

// focusStage: the video player's stage in (or at) el, when the window is a
// phone on its side and the stage has the window (player.css) -- else null.
function focusStage(el, w) {
    if (typeof w.matchMedia !== 'function' || !w.matchMedia(FOCUS_MEDIA).matches) return null;
    if (el.ownerDocument.body.hasAttribute('data-iframe-height')) return null;
    const stage = el.closest('.wt-player-stage') || el.querySelector('.wt-player-stage');
    return stage && stage.querySelector('.wt-player--video') ? stage : null;
}
