// The Trailer button in the film's modal: only for a title with a trailer;
// nothing contacts YouTube until it is pressed; the embed goes with the
// dialog. Real: TrailerButton, trailerClient, preact, the DOM. Faked: fetch
// (Cinemeta), <dialog>.
import { test, after } from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';

const dom = new JSDOM('<!doctype html><html lang="en"><body><div id="root"></div></body></html>', { url: 'https://webtor.io/', pretendToBeVisual: true });
const w = dom.window;
globalThis.window = w;
globalThis.document = w.document;
Object.defineProperty(globalThis, 'navigator', { configurable: true, value: w.navigator });
for (const k of ['HTMLElement', 'Event', 'CustomEvent', 'MouseEvent', 'localStorage', 'sessionStorage']) globalThis[k] = w[k];
globalThis.requestAnimationFrame = w.requestAnimationFrame.bind(w);
globalThis.cancelAnimationFrame = w.cancelAnimationFrame.bind(w);
globalThis.__SUPPORTED_LOCALES__ = ['en'];
w.HTMLDialogElement.prototype.showModal = function showModal() { this.open = true; };
w.HTMLDialogElement.prototype.close = function close() { this.open = false; this.dispatchEvent(new w.Event('close')); };

const metas = {
    'tt1': { meta: { trailers: [{ source: '7xfqITrMDcI', type: 'Trailer' }] } },
    'tt2': { meta: {} },
    'tt3': { meta: { trailerStreams: [{ ytId: 'd0XTFAMmhrE' }] } },
};
let asked = [];
globalThis.fetch = async (url) => {
    asked.push(String(url));
    const id = String(url).match(/(tt\d+)\.json/)?.[1];
    return new Response(JSON.stringify(metas[id] || {}), { status: 200 });
};

after(() => { render(null, document.getElementById('root')); w.close(); });
const { h, render } = await import('preact');
const { init } = await import('../i18n.js');
const { TrailerButton } = await import('./StreamModal.jsx');
const { TrailerBadge } = await import('./ItemGrid.jsx');
await init();

const until = async (cond, what, ms = 2000) => {
    const t0 = Date.now();
    while (!cond()) {
        if (Date.now() - t0 > ms) throw new Error(`timed out waiting for ${what}`);
        await new Promise((r) => setTimeout(r, 10));
    }
};
const root = () => document.getElementById('root');
const show = (id) => { render(null, root()); render(h(TrailerButton, { id, type: 'movie', title: 'Matchbox' }), root()); };

test('a title with a trailer gets a button, and nothing is framed until it is pressed', async () => {
    show('tt1');
    await until(() => root().querySelector('[data-trailer-button]'), 'the button');
    assert.equal(root().querySelector('iframe'), null, 'no YouTube contact before the press');
    root().querySelector('[data-trailer-button]').dispatchEvent(new w.MouseEvent('click', { bubbles: true }));
    await until(() => root().querySelector('iframe'), 'the embed');
    const src = root().querySelector('iframe').getAttribute('src');
    assert.match(src, /^https:\/\/www\.youtube-nocookie\.com\/embed\/7xfqITrMDcI\?/);
    await until(() => root().querySelector('[data-trailer-dialog]').open, 'the dialog opened modally');
});

test('closing the dialog removes the embed', async () => {
    root().querySelector('[data-trailer-dialog]').close();
    await until(() => !root().querySelector('iframe'), 'the embed gone');
});

test('a title without a trailer has no button', async () => {
    show('tt2');
    await until(() => asked.some((u) => u.includes('tt2')), 'the lookup');
    await new Promise((r) => setTimeout(r, 50));
    assert.equal(root().querySelector('[data-trailer-button]'), null);
});

const click = (el) => el.dispatchEvent(new w.MouseEvent('click', { bubbles: true }));
const badge = (item) => { render(null, root()); render(h(TrailerBadge, { item, type: 'movie' }), root()); };

test('a catalog item that lists its trailer gets the badge at once, with nothing asked', async () => {
    asked = [];
    badge({ id: 'tt9', name: 'Matchbox', trailers: [{ source: 'FVI84Dfx2-I', type: 'Trailer' }] });
    await until(() => root().querySelector('[data-trailer-badge]'), 'the badge');
    assert.equal(asked.length, 0);
    assert.equal(root().querySelector('iframe'), null, 'no YouTube contact before the press');
    click(root().querySelector('[data-trailer-badge]'));
    await until(() => root().querySelector('iframe'), 'the embed');
    assert.match(root().querySelector('iframe').getAttribute('src'), /youtube-nocookie\.com\/embed\/FVI84Dfx2-I/);
    assert.match(root().querySelector('[data-trailer-dialog]').className, /trailer-dim/, 'the page is dimmed');
    root().querySelector('[data-trailer-dialog]').close();
    await until(() => !root().querySelector('iframe'), 'the embed gone');
});

test('an item that does not list one is looked up; the badge shows only if the title has a trailer', async () => {
    asked = [];
    badge({ id: 'tt3', name: 'Matchbox' });
    await until(() => root().querySelector('[data-trailer-badge]'), 'the badge after the lookup');
    assert.ok(asked.some((u) => u.includes('tt3')));
    badge({ id: 'tt2', name: 'No trailer' });
    await until(() => asked.some((u) => u.includes('tt2')), 'the lookup');
    await new Promise((r) => setTimeout(r, 50));
    assert.equal(root().querySelector('[data-trailer-badge]'), null, 'no trailer, no badge');
});

test('closing a card\'s trailer does not open the film behind it', async () => {
    let opened = 0;
    render(null, root());
    render(h('div', { onClick: () => { opened++; } }, h(TrailerBadge, { item: { id: 'tt9', name: 'M', trailers: [{ source: 'FVI84Dfx2-I', type: 'Trailer' }] }, type: 'movie' })), root());
    await until(() => root().querySelector('[data-trailer-badge]'), 'the badge');
    click(root().querySelector('[data-trailer-badge]'));
    await until(() => root().querySelector('iframe'), 'the embed');
    assert.equal(opened, 0, 'the badge press itself opens nothing');
    click(root().querySelector('[data-trailer-dialog] button[aria-label]'));
    click(root().querySelector('[data-trailer-dialog]'));
    click(root().querySelector('.modal-backdrop button'));
    assert.equal(opened, 0, 'closing and the backdrop do not reach the card');
});
