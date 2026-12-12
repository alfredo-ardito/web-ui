// How many cards a row of the Discover grid holds on a wide screen: 4 (the
// default), 5 or 6. Per browser (it depends on the screen), in the discover
// prefs; the profile page writes it and the grids follow by the event below.
// Phones and tablets keep their own 2-3 columns; the choice applies from the
// `lg` breakpoint up (5 and 6 sit in 4 columns on a medium window, where
// they would be too narrow to read).

import { loadPrefs, savePrefs } from './prefs';

export const COLS = [4, 5, 6];
export const DEFAULT_COLS = 4;
export const CHANGED = 'wt-grid-cols-changed';

export function normalizeCols(v) {
    const n = Number(v);
    return COLS.includes(n) ? n : DEFAULT_COLS;
}

export function readCols() {
    return normalizeCols(loadPrefs().gridCols);
}

export function writeCols(v, win = window) {
    const n = normalizeCols(v);
    savePrefs({ gridCols: n === DEFAULT_COLS ? null : n });
    try { win.dispatchEvent(new win.CustomEvent(CHANGED, { detail: n })); } catch (e) { /* no window */ }
    return n;
}

// Whole class names, so Tailwind sees them.
const CLASSES = {
    4: 'grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-4',
    5: 'grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4',
    6: 'grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6 gap-4',
};

export function gridClass(cols) {
    return CLASSES[normalizeCols(cols)];
}
