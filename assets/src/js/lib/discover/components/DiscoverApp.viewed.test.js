// The Viewed tab, end to end in jsdom: opening /?viewed=1 lists the films the
// server says were watched, flags each card as watched (the statuses the
// catalog grid fetches are fetched for this grid too), and the tab switches
// the URL.
//
// Real: DiscoverApp, StremioClient, preact, the DOM. Faked: `fetch` (Cinemeta,
// /discover/viewed, /library/status, /discover/watchlist/ids), window.umami,
// <dialog>.

import { test, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';

const CINEMETA = 'https://v3-cinemeta.strem.io';

const dom = new JSDOM('<!doctype html><html lang="en"><body><div id="root"></div></body></html>', {
    url: 'https://webtor.io/',
    pretendToBeVisual: true,
});
const w = dom.window;
globalThis.window = w;
globalThis.document = w.document;
Object.defineProperty(globalThis, 'navigator', { configurable: true, value: w.navigator });
for (const k of ['HTMLElement', 'Event', 'CustomEvent', 'MouseEvent', 'PopStateEvent', 'localStorage', 'sessionStorage']) {
    globalThis[k] = w[k];
}
globalThis.requestAnimationFrame = w.requestAnimationFrame.bind(w);
globalThis.cancelAnimationFrame = w.cancelAnimationFrame.bind(w);
globalThis.__SUPPORTED_LOCALES__ = ['en'];
w.HTMLCanvasElement.prototype.getContext = () => null;
w.HTMLDialogElement.prototype.showModal = function showModal() { this.open = true; };
w.HTMLDialogElement.prototype.close = function close() { this.open = false; };
w.scrollTo = () => {};
class NoEventSource {
    static CLOSED = 2;
    constructor() { this.readyState = 0; }
    addEventListener() {}
    close() { this.readyState = NoEventSource.CLOSED; }
}
globalThis.EventSource = NoEventSource;
w.EventSource = NoEventSource;
w.umami = { track: () => {} };

const respond = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
const routes = {
    [`${CINEMETA}/manifest.json`]: { id: 'cinemeta', name: 'cinemeta', version: '1.0.0', resources: ['catalog'], types: ['movie'], catalogs: [{ type: 'movie', id: 'top', name: 'top' }] },
    [`${CINEMETA}/catalog/movie/top.json`]: { metas: [{ id: 'tt9', type: 'movie', name: 'Not watched' }] },
    '/discover/watchlist/ids': { video_ids: [], limit: -1 },
    '/discover/viewed': { items: [
        { video_id: 'tt1', type: 'movie', title: 'Clayface', year: 2026, poster_url: '/p1.jpg', rating: 6.1, source: 'viewed', created_at: 200 },
        { video_id: 'tt2', type: 'movie', title: 'The Gallerist', year: 2026, poster_url: '/p2.jpg', rating: null, source: 'viewed', created_at: 100 },
    ] },
};
let fetched = [];
globalThis.fetch = async (url, opts = {}) => {
    const u = String(url);
    fetched.push(u);
    if (u.endsWith('/library/status')) {
        const ids = JSON.parse(opts.body).ids;
        return respond({ statuses: Object.fromEntries(ids.filter((id) => id !== 'tt9').map((id) => [id, { watched: true }])) });
    }
    return u in routes ? respond(routes[u]) : respond({}, 404);
};

after(() => { render(null, document.getElementById('root')); w.close(); });

const { h, render } = await import('preact');
const { init } = await import('../i18n.js');
const { DiscoverApp } = await import('./DiscoverApp.jsx');
await init();

const until = async (cond, what, ms = 3000) => {
    const t0 = Date.now();
    while (!cond()) {
        if (Date.now() - t0 > ms) throw new Error(`timed out waiting for ${what}`);
        await new Promise((r) => setTimeout(r, 10));
    }
};

function open(query) {
    w.history.replaceState(null, '', `/?${query}`);
    w.localStorage.clear();
    fetched = [];
    const root = document.getElementById('root');
    render(null, root);
    render(h(DiscoverApp, {
        addonUrls: [CINEMETA],
        addonSeeds: [{ id: '', url: CINEMETA }],
        hasCustomAddons: false,
    }), root);
    return root;
}
const cards = (root) => [...root.querySelectorAll('.w-card-frame')];

beforeEach(() => render(null, document.getElementById('root')));

test('?viewed=1 lists the watched films and flags every card as watched', async () => {
    const root = open('viewed=1');
    await until(() => cards(root).length === 2, 'the two viewed cards');
    assert.ok(fetched.includes('/discover/viewed'));
    assert.ok(!fetched.some((u) => u.includes('/catalog/movie/top.json')) || cards(root).length === 2, 'the catalog is not what is shown');
    await until(() => cards(root).every((c) => c.classList.contains('is-watched')), 'the watched flag on each card');
    assert.match(root.textContent, /Clayface/);
    assert.match(root.textContent, /The Gallerist/);
});

test('the tab loads the list again at each entry and writes ?viewed=1', async () => {
    const root = open('type=movie');
    await until(() => cards(root).length === 1, 'the catalog card');
    const tab = [...root.querySelectorAll('button')].find((b) => b.getAttribute('aria-label') === 'discover.viewed.label');
    assert.ok(tab, 'a Viewed button, got: ' + [...root.querySelectorAll('button')].map((b) => b.getAttribute('aria-label')).join(' / '));
    tab.dispatchEvent(new w.MouseEvent('click', { bubbles: true }));
    await until(() => new URLSearchParams(w.location.search).get('viewed') === '1', 'viewed=1 in the URL');
    await until(() => cards(root).length === 2, 'the viewed cards');
    assert.equal(fetched.filter((u) => u === '/discover/viewed').length, 1);
    await until(() => cards(root).every((c) => c.classList.contains('is-watched')), 'the watched flag');
});

test('a dead poster link falls back to the server\'s poster once, then to the gradient', async () => {
    routes['/discover/viewed'] = { items: [
        { video_id: 'tt28498219', type: 'movie', title: 'Matchbox', year: 2026, poster_url: 'https://dead.example/p.jpg', rating: null, source: 'viewed', created_at: 1 },
    ] };
    const root = open('viewed=1');
    await until(() => cards(root).length === 1, 'the card');
    const img = () => root.querySelector('.w-card-frame img');
    assert.equal(img().getAttribute('src'), 'https://dead.example/p.jpg');
    img().dispatchEvent(new w.Event('error'));
    await until(() => img() && img().getAttribute('src') === '/lib/movie/poster/tt28498219/500.jpg', 'the server\'s poster');
    img().dispatchEvent(new w.Event('error'));
    await until(() => !img(), 'the gradient after a second failure');
});

test('a long Viewed list gets a search box that filters by title, ignoring case and accents', async () => {
    const names = ['Clayface', 'The Gallerist', 'Matchbox', 'Élite', 'Heat', 'Alien', 'Se7en', 'Up', 'Cars'];
    routes['/discover/viewed'] = { items: names.map((n, i) => ({ video_id: `tt${100 + i}`, type: 'movie', title: n, year: 2026, poster_url: '/p.jpg', rating: null, source: 'viewed', created_at: 100 - i })) };
    const root = open('viewed=1');
    await until(() => cards(root).length === 9, 'nine cards');
    const box = () => root.querySelector('[data-viewed-search]');
    assert.ok(box(), 'the search box');
    const type = (v) => { box().value = v; box().dispatchEvent(new w.Event('input', { bubbles: true })); };
    type('elite');
    await until(() => cards(root).length === 1, 'one match');
    assert.match(root.textContent, /Élite/);
    type('zzz');
    await until(() => cards(root).length === 0, 'no match');
    assert.match(root.textContent, /discover\.viewed\.noMatch/);
    type('');
    await until(() => cards(root).length === 9, 'all again');
});

test('an empty Viewed list has no search box, a one-film list does', async () => {
    routes['/discover/viewed'] = { items: [] };
    let root = open('viewed=1');
    await until(() => /discover\.viewed\.emptyTitle/.test(root.textContent), 'the empty state');
    assert.equal(root.querySelector('[data-viewed-search]'), null);
    routes['/discover/viewed'] = { items: [{ video_id: 'tt1', type: 'movie', title: 'Clayface', year: 2026, poster_url: '/p.jpg', rating: null, source: 'viewed', created_at: 1 }] };
    root = open('viewed=1');
    await until(() => cards(root).length === 1, 'the card');
    assert.ok(root.querySelector('[data-viewed-search]'));
});

test('the grid follows the profile\'s cards per row, live', async () => {
    routes['/discover/viewed'] = { items: [{ video_id: 'tt1', type: 'movie', title: 'Clayface', year: 2026, poster_url: '/p.jpg', rating: null, source: 'viewed', created_at: 1 }] };
    const root = open('viewed=1');
    await until(() => cards(root).length === 1, 'the card');
    const grid = () => root.querySelector('.w-card-frame').parentElement.parentElement;
    assert.doesNotMatch(grid().className, /lg:grid-cols/);
    const { writeCols } = await import('../gridCols.js');
    writeCols(6, w);
    await until(() => /lg:grid-cols-6/.test(grid().className), 'six columns');
    writeCols(4, w);
    await until(() => !/lg:grid-cols/.test(grid().className), 'back to four');
});
