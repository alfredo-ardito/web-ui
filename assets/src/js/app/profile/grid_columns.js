import av from '../../lib/av';
import { readCols, writeCols, CHANGED } from '../../lib/discover/gridCols';

// The choice of cards per row is per browser (lib/discover/gridCols.js): no
// form, no round-trip. The Discover grids follow it by the same event.
av(function () {
    const root = document.getElementById('grid-columns');
    if (!root) return;
    const radios = [...root.querySelectorAll('input[name="grid-cols"]')];
    const show = () => {
        const cur = String(readCols());
        for (const r of radios) r.checked = r.value === cur;
    };
    for (const r of radios) r.addEventListener('change', () => { if (r.checked) writeCols(r.value); });
    window.addEventListener(CHANGED, show);
    window.addEventListener('storage', show);
    show();
});

export {};
