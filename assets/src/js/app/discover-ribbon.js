import av from '../lib/av';
import { rebindAsync } from '../lib/async';
import { CINEMETA_BASE } from '../lib/discover/client';
import { langPath } from '../lib/i18n';

const CATALOG_URL = `${CINEMETA_BASE}/catalog/movie/top.json`;
// Cinemeta serves 50 titles a page. The ribbon loads the first page and, when
// the reader nears the end, one more.
const PAGE_SIZE = 50;
const MAX_PAGES = 2;

function esc(s) {
    return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function renderCard(item) {
    const poster = item.poster || '';
    const name = item.name || 'Unknown';
    const year = item.releaseInfo || item.year || '';
    const type = item.type || 'movie';
    const href = langPath('/discover') + '?id=' + encodeURIComponent(item.id) + '&type=' + encodeURIComponent(type);

    const a = document.createElement('a');
    a.href = href;
    a.setAttribute('data-async-target', 'main');
    a.setAttribute('data-umami-event', 'discover-ribbon-click');
    a.className = 'shrink-0 w-[140px] group cursor-pointer';
    a.innerHTML =
        '<div class="aspect-[2/3] rounded-xl overflow-hidden border border-w-line group-hover:border-w-cyan/30 group-hover:shadow-[0_0_20px_rgba(0,206,201,0.1)] transition-all duration-300">' +
            (poster
                ? '<img src="' + esc(poster) + '" alt="' + esc(name) + '" class="w-full h-full object-cover group-hover:scale-105 transition-transform duration-300" loading="lazy" />'
                : '<div class="w-full h-full bg-gradient-to-br from-w-purple/20 via-w-pink/10 to-w-cyan/15 flex items-center justify-center"><div class="text-center font-bold text-sm p-2 text-w-purpleL/60 line-clamp-3">' + esc(name) + '</div></div>') +
        '</div>' +
        '<p class="mt-2 text-sm font-medium text-w-text truncate group-hover:text-w-cyan transition-colors">' + esc(name) + '</p>' +
        (year ? '<p class="text-xs text-w-muted">' + esc(year) + '</p>' : '');

    return a;
}

av(async function () {
    const container = this.querySelector('#discover-ribbon-cards');
    if (!container) return;

    let page = 0;
    let loading = false;
    let done = false;

    const loadPage = async () => {
        if (loading || done) return;
        loading = true;
        try {
            const skip = page * PAGE_SIZE;
            const res = await fetch(skip ? `${CATALOG_URL.replace(/\.json$/, '')}/skip=${skip}.json` : CATALOG_URL);
            if (!res.ok) { done = true; return; }
            const items = (await res.json()).metas || [];
            if (!items.length) { done = true; return; }
            if (page === 0) container.innerHTML = '';
            for (const item of items) container.appendChild(renderCard(item));
            rebindAsync(container);
            page++;
            if (page >= MAX_PAGES) done = true;
        } catch (e) {
            // On error keep what is shown (or the skeleton) — not critical
            done = page === 0 ? done : true;
        } finally {
            loading = false;
        }
    };

    this.addEventListener('click', (e) => {
        const arrow = e.target.closest('[data-dr-scroll]');
        if (!arrow) return;
        container.scrollBy({ left: Number(arrow.dataset.drScroll) * container.clientWidth * 0.8, behavior: 'smooth' });
    });
    container.addEventListener('scroll', () => {
        if (container.scrollLeft + container.clientWidth * 2 >= container.scrollWidth) loadPage();
    }, { passive: true });

    await loadPage();
});

export {};
