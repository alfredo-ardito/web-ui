// The film's YouTube trailer, from the catalog's own meta (Cinemeta lists
// `trailers: [{source: <youtube id>, type: 'Trailer'}]` and the older
// `trailerStreams: [{ytId}]`). The browser already talks to Cinemeta for the
// catalog; nothing here contacts YouTube -- the id only builds the embed the
// viewer asks for (components/TrailerButton.jsx).
import { CINEMETA_BASE } from './client';

const YT_ID = /^[\w-]{11}$/;
const cache = new Map();

// trailerId picks the first well-formed YouTube id out of a meta object.
export function trailerId(meta) {
    const ids = [
        ...(meta?.trailers || []).filter((x) => !x.type || /trailer/i.test(x.type)).map((x) => x.source),
        ...(meta?.trailerStreams || []).map((x) => x.ytId),
    ];
    return ids.find((id) => typeof id === 'string' && YT_ID.test(id)) || '';
}

// embedUrl is the privacy-enhanced embed (no cookies until it is played).
export function embedUrl(id) {
    return `https://www.youtube-nocookie.com/embed/${id}?autoplay=1&rel=0&modestbranding=1`;
}

export function peekTrailer(type, id) {
    return cache.get(`${type}:${id}`) || '';
}

// fetchTrailer resolves to a YouTube id, or '' when the title has none (or
// the lookup failed -- not cached, so a later open tries again).
export async function fetchTrailer(type, id) {
    const key = `${type}:${id}`;
    if (cache.has(key)) return cache.get(key);
    try {
        const res = await fetch(`${CINEMETA_BASE}/meta/${type}/${id}.json`);
        if (!res.ok) return '';
        const found = trailerId((await res.json()).meta);
        if (found) cache.set(key, found);
        return found;
    } catch (e) {
        return '';
    }
}

// lookupTrailer is fetchTrailer for the catalog's cards: at most POOL
// lookups at a time, so a page of cards scrolling past is a trickle of
// requests, not a burst.
const POOL = 4;
let running = 0;
const waiting = [];
function pump() {
    while (running < POOL && waiting.length) {
        const job = waiting.shift();
        running++;
        fetchTrailer(job.type, job.id).then(job.resolve).finally(() => { running--; pump(); });
    }
}
export function lookupTrailer(type, id) {
    if (cache.has(`${type}:${id}`)) return Promise.resolve(cache.get(`${type}:${id}`));
    return new Promise((resolve) => { waiting.push({ type, id, resolve }); pump(); });
}
