// Where the subtitles sit, as a share of the picture's height from its bottom
// edge. Per browser (it depends on the screen and on the viewer's habits), so
// it rides in the player prefs (player-prefs.js, `subPos`); null is the
// player's own place, just above the control bar. The player and the profile
// page write the same value and tell each other by the event below.
//
// Chromium draws a video's cues in a box that player.css places with
// `bottom: var(--wt-sub-bottom)`; the variable is set on the player container
// (so it follows the player into a picture-in-picture window).

import { loadPrefs, savePrefs } from './player-prefs';

export const MIN_POS = 0;
export const MAX_POS = 40;
export const SHOWN_DEFAULT = 8; // where the slider rests while nothing is set
export const CHANGED = 'wt-subpos-changed';

export function normalizePos(v) {
    if (typeof v !== 'number' || !isFinite(v)) return null;
    return Math.max(MIN_POS, Math.min(MAX_POS, Math.round(v)));
}

export function cssValue(pos) {
    const p = normalizePos(pos);
    return p === null ? null : `${p}%`;
}

export function applyTo(el, pos) {
    if (!el) return;
    const v = cssValue(pos);
    if (v === null) el.style.removeProperty('--wt-sub-bottom');
    else el.style.setProperty('--wt-sub-bottom', v);
}

export function readPos() {
    return normalizePos(loadPrefs().subPos);
}

export function writePos(pos, win = window) {
    const p = normalizePos(pos);
    savePrefs({ subPos: p });
    try { win.dispatchEvent(new win.CustomEvent(CHANGED, { detail: p })); } catch (e) { /* no window */ }
    return p;
}
