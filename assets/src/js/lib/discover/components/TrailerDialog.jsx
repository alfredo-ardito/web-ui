import { useRef, useEffect } from 'preact/hooks';
import { embedUrl } from '../trailerClient';
import { t } from '../i18n';

// The trailer's window: a modal <dialog> (top layer, so it sits over the
// film's own modal and the navbar) with the page dimmed behind it
// (style.css .trailer-dim). The YouTube <iframe> exists only while it is
// mounted: closing removes it and the sound stops with it. Nothing contacts
// YouTube before it is mounted.
export function TrailerDialog({ ytId, title, onClose }) {
    const ref = useRef(null);
    useEffect(() => {
        const d = ref.current;
        if (d && !d.open) d.showModal();
    }, []);
    // Inside a catalog card the dialog is a child of the card, and a click on
    // its close button or backdrop would bubble to the card and open the
    // film: the press ends here (onClick below).
    return (
        <dialog ref={ref} class="modal trailer-dim" data-trailer-dialog onClose={onClose} onClick={(e) => e.stopPropagation()}>
            <div class="modal-box w-full max-w-3xl p-0 bg-black overflow-hidden relative">
                <button
                    type="button"
                    class="btn btn-sm btn-circle btn-ghost absolute right-2 top-2 z-10 text-white bg-black/50"
                    aria-label={t('resource.close')}
                    onClick={() => ref.current && ref.current.close()}
                >&#10005;</button>
                <div class="aspect-video w-full">
                    <iframe
                        class="w-full h-full"
                        src={embedUrl(ytId)}
                        title={`${title || ''} — ${t('discover.trailer')}`}
                        allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
                        allowFullScreen
                        referrerPolicy="strict-origin-when-cross-origin"
                    />
                </div>
            </div>
            <form method="dialog" class="modal-backdrop">
                <button tabindex="-1" aria-hidden="true">close</button>
            </form>
        </dialog>
    );
}
