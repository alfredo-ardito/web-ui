import av from '../../lib/av';
import { readPos, writePos, SHOWN_DEFAULT, CHANGED } from '../../lib/player/subtitle-position';

// The slider on the profile page and the player's own menu write the same
// per-browser value (lib/player/subtitle-position.js).
av(function () {
    const root = document.getElementById('subtitle-position');
    if (!root) return;
    const range = root.querySelector('[data-subpos-range]');
    const reset = root.querySelector('[data-subpos-reset]');
    const sample = root.querySelector('[data-subpos-sample]');
    const show = () => {
        const pos = readPos();
        const v = pos === null ? SHOWN_DEFAULT : pos;
        range.value = String(v);
        sample.style.bottom = `${v}%`;
        reset.hidden = pos === null;
    };
    range.addEventListener('input', () => { writePos(Number(range.value)); });
    reset.addEventListener('click', () => { writePos(null); });
    window.addEventListener(CHANGED, show);
    window.addEventListener('storage', show);
    show();
});

export {};
