import { test } from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { install, apply } from './showPassword.js';

function page() {
    const dom = new JSDOM(`<form><input data-password-field type="password" name="a"><input data-password-field type="password" name="b"><input data-show-password type="checkbox"></form><form><input data-password-field type="password" name="c"></form>`);
    return dom.window.document;
}

test('checking shows the form\'s password fields, unchecking hides them', () => {
    const doc = page();
    const off = install(doc);
    const box = doc.querySelector('[data-show-password]');
    box.checked = true;
    box.dispatchEvent(new doc.defaultView.Event('change', { bubbles: true }));
    assert.deepEqual([...doc.querySelectorAll('input[name=a],input[name=b]')].map((i) => i.type), ['text', 'text']);
    assert.equal(doc.querySelector('input[name=c]').type, 'password', 'another form is left alone');
    box.checked = false;
    box.dispatchEvent(new doc.defaultView.Event('change', { bubbles: true }));
    assert.equal(doc.querySelector('input[name=a]').type, 'password');
    off();
});

test('apply without a form does nothing', () => {
    const dom = new JSDOM('<input data-show-password type="checkbox">');
    apply(dom.window.document.querySelector('input'));
});
