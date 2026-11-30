// Picture-in-picture that keeps the subtitles. The browser's own PiP shows
// the bare <video>: the cues it draws itself are left behind on the page. The
// Document Picture-in-Picture API (Chromium) opens a small always-on-top
// window that holds ordinary page content, so the whole player container --
// the video, its cues and its control bar -- is moved in there, and moved
// back when the window closes. Where the API is missing (Firefox, Safari) the
// button is not drawn and the browser's own PiP is left alone.

export function supported(win = window) {
    return !!(win.documentPictureInPicture && typeof win.documentPictureInPicture.requestWindow === 'function');
}

// The page's styles, copied into the new window: it starts empty.
export function copyStyles(from, to) {
    for (const sheet of Array.from(from.styleSheets)) {
        try {
            const css = Array.from(sheet.cssRules).map((r) => r.cssText).join('\n');
            const style = to.createElement('style');
            style.textContent = css;
            to.head.appendChild(style);
        } catch (e) {
            // A cross-origin sheet whose rules cannot be read: link it.
            if (sheet.href) {
                const link = to.createElement('link');
                link.rel = 'stylesheet';
                link.href = sheet.href;
                to.head.appendChild(link);
            }
        }
    }
}

/**
 * Moves `container` into a PiP window. `onClose` runs when the window closes
 * (by its own X or by close()), after the container is back in `home`.
 * Returns { window, close } or null when it could not open.
 */
export async function open(container, home, { win = window, onClose } = {}) {
    if (!supported(win)) return null;
    const rect = container.getBoundingClientRect();
    const width = Math.max(320, Math.min(960, Math.round(rect.width || 640)));
    const height = Math.max(180, Math.min(540, Math.round(rect.height || 360)));
    let pip;
    try {
        pip = await win.documentPictureInPicture.requestWindow({ width, height });
    } catch (e) {
        return null;
    }
    copyStyles(win.document, pip.document);
    pip.document.documentElement.classList.add('wt-pip-window');
    pip.document.body.className = 'wt-pip-body';
    // The place keeps the height, so the page does not jump while it is away.
    home.style.minHeight = `${Math.round(rect.height)}px`;
    container.classList.add('wt-player--pip');
    pip.document.body.appendChild(container);

    let closed = false;
    const back = () => {
        if (closed) return;
        closed = true;
        container.classList.remove('wt-player--pip');
        home.style.minHeight = '';
        if (home.isConnected) home.appendChild(container);
        if (onClose) onClose();
    };
    pip.addEventListener('pagehide', back);
    return { window: pip, close: () => { try { pip.close(); } catch (e) { /* gone */ } back(); } };
}
