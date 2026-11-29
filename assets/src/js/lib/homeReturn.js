// "Back to the list": where on the home page a title was picked, so the
// player page can take the viewer back to the very same spot.
//
// The point is saved when the viewer leaves the home page for a title -- a
// Discover release started, a Continue Watching card -- as the home page's
// own address (its type, catalog, filters and loaded pages are all in the
// query) plus how far it was scrolled. The player page offers the way back
// only for that same title (resourceId), and the home page applies the
// scroll once its list is loaded, only after that button was pressed.
//
// sessionStorage, not module state: the home page and the player page are
// separate bundles (webpack.config.js, splitChunks), and a tab keeps its own
// point.

const KEY = 'home-return';

// The press and the list it leads to are one trip: a press left unused (no
// list on that page) must not scroll a later visit.
const ARMED_FOR_MS = 2 * 60 * 1000;

// The query without what describes the open title: the way back is to the
// list, not to a window over it.
const MODAL_PARAMS = ['id', 'season', 'episode', 'tab'];

function homeAddress() {
    const q = new URLSearchParams(window.location.search);
    for (const k of MODAL_PARAMS) q.delete(k);
    const s = q.toString();
    return window.location.pathname + (s ? `?${s}` : '');
}

function read() {
    try { return JSON.parse(sessionStorage.getItem(KEY)); } catch { return null; }
}

function write(point) {
    try { sessionStorage.setItem(KEY, JSON.stringify(point)); } catch { /* storage refused: no way back */ }
}

export function saveHomeReturn(resourceId) {
    if (!resourceId) return;
    write({ resourceId: String(resourceId).toLowerCase(), url: homeAddress(), y: Math.round(window.scrollY) });
}

// The point for this title, or null when the viewer did not come from the
// home page to it.
export function homeReturnFor(resourceId) {
    const p = read();
    if (!p || !p.url || !resourceId || p.resourceId !== String(resourceId).toLowerCase()) return null;
    return p;
}

// The button was pressed: the home page may now scroll to where the viewer was.
export function armHomeReturn() {
    const p = read();
    if (p) write({ ...p, armedAt: Date.now() });
}

// For the home page: the scroll to apply, once, or null.
export function takeHomeScroll() {
    const p = read();
    if (!p || !(Date.now() - p.armedAt < ARMED_FOR_MS)) return null;
    try { sessionStorage.removeItem(KEY); } catch { /* nothing to remove */ }
    return Number.isFinite(p.y) ? p.y : null;
}

// The title's id out of a link to its page ("/<hash>?file=..."; a language
// prefix is skipped), for the cards that are plain links.
export function resourceIdOf(href) {
    const m = /\/([0-9a-f]{40})(?:[/?#]|$)/i.exec(href || '');
    return m ? m[1] : null;
}
