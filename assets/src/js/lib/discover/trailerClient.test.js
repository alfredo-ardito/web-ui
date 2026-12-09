import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.__SUPPORTED_LOCALES__ = ['en'];
globalThis.document = { documentElement: { lang: 'en' } };
globalThis.window = { _CSRF: 'csrf-token' };
let calls = [];
let reply = { meta: { trailers: [{ source: '7xfqITrMDcI', type: 'Trailer' }] } };
globalThis.fetch = async (url) => { calls.push(String(url)); return new Response(JSON.stringify(reply), { status: 200 }); };
const { trailerId, embedUrl, fetchTrailer, peekTrailer } = await import('./trailerClient.js');

test('the first well-formed YouTube id of the meta, from trailers or the older trailerStreams', () => {
    assert.equal(trailerId({ trailers: [{ source: '7xfqITrMDcI', type: 'Trailer' }] }), '7xfqITrMDcI');
    assert.equal(trailerId({ trailerStreams: [{ ytId: 'FVI84Dfx2-I' }] }), 'FVI84Dfx2-I');
    assert.equal(trailerId({ trailers: [{ source: 'x', type: 'Trailer' }, { source: 'd0XTFAMmhrE', type: 'Trailer' }] }), 'd0XTFAMmhrE', 'a malformed id is skipped');
    assert.equal(trailerId({ trailers: [{ source: '7xfqITrMDcI', type: 'Clip' }] }), '');
    assert.equal(trailerId({}), '');
    assert.equal(trailerId(null), '');
});

test('the embed is the privacy-enhanced domain', () => {
    assert.match(embedUrl('abc_DEF-123'), /^https:\/\/www\.youtube-nocookie\.com\/embed\/abc_DEF-123\?/);
});

test('a found trailer is fetched once; a miss is not remembered', async () => {
    assert.equal(await fetchTrailer('movie', 'tt1'), '7xfqITrMDcI');
    assert.equal(await fetchTrailer('movie', 'tt1'), '7xfqITrMDcI');
    assert.equal(calls.length, 1);
    assert.equal(peekTrailer('movie', 'tt1'), '7xfqITrMDcI');
    reply = { meta: {} };
    assert.equal(await fetchTrailer('movie', 'tt2'), '');
    assert.equal(await fetchTrailer('movie', 'tt2'), '');
    assert.equal(calls.length, 3, 'a title without one is asked again next time');
});
