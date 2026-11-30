import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { supported, open } from './doc-pip.js';

function fakeWin() {
    const main = new JSDOM('<!doctype html><body><div id="home"><div id="c" class="wt-player"></div></div></body>').window;
    const pip = new JSDOM('<!doctype html><body></body>').window;
    main.documentPictureInPicture = { requestWindow: async () => pip };
    return { main, pip };
}

test('supported only with the API', () => {
    assert.equal(supported({}), false);
    assert.equal(supported(fakeWin().main), true);
});

test('open moves the container into the window and pagehide brings it back', async () => {
    const { main, pip } = fakeWin();
    const home = main.document.getElementById('home');
    const c = main.document.getElementById('c');
    let closed = 0;
    const h = await open(c, home, { win: main, onClose: () => closed++ });
    assert.ok(h);
    assert.equal(c.ownerDocument, pip.document);
    assert.equal(c.classList.contains('wt-player--pip'), true);
    pip.dispatchEvent(new pip.Event('pagehide'));
    assert.equal(c.parentNode, home);
    assert.equal(c.classList.contains('wt-player--pip'), false);
    assert.equal(closed, 1);
    h.close();
    assert.equal(closed, 1);
});

test('open returns null without the API or when refused', async () => {
    assert.equal(await open({}, {}, { win: {} }), null);
    const { main } = fakeWin();
    main.documentPictureInPicture.requestWindow = async () => { throw new Error('no'); };
    const c = main.document.getElementById('c');
    assert.equal(await open(c, main.document.getElementById('home'), { win: main }), null);
});
