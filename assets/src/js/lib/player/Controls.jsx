import { PlayIcon, PauseIcon, NextIcon, FullscreenIcon, ExitFullscreenIcon, CaptionsIcon, WideIcon, NarrowIcon, PipIcon } from './icons';
import { ProgressBar } from './ProgressBar';
import { TimeDisplay } from './TimeDisplay';
import { VolumeControl } from './VolumeControl';
import { SpeedControl } from './SpeedControl';
import { SettingsControl } from './SettingsControl';
import { t } from './i18n';

/**
 * Control bar component.
 * Assembled from sub-components. Features are toggled via props.
 */
export function Controls({
    playing, currentTime, duration, volume, muted, rate, fullscreen, wide, buffered, seeking,
    onTogglePlay, onSeek, onVolumeChange, onRateChange, onToggleMute, onToggleFullscreen, onToggleWide, pip, onTogglePip, subPos, onSubPos,
    onCaptionsClick, onNext, nextLabel, nextBusy, autoplayNext, onToggleAutoplayNext,
    onCompatMode, isVideo, features,
}) {
    return (
        <div class="wt-player-controls" onClick={(e) => e.stopPropagation()} onDblClick={(e) => e.stopPropagation()}>
            {/* Progress bar full-width on top */}
            {features.progress && (
                <ProgressBar
                    currentTime={currentTime}
                    duration={duration}
                    buffered={buffered}
                    onSeek={onSeek}
                    disabled={seeking}
                />
            )}

            {/* Controls row */}
            <div class="wt-player-controls-row">
                {/* Left group: play + time */}
                <div class="wt-player-controls-left">
                    {features.playpause && (
                        <button type="button" class="wt-player-btn wt-player-btn--play" onClick={seeking ? undefined : onTogglePlay} aria-label={playing ? t('player.pause') : t('player.play')} disabled={seeking}>
                            {playing ? <PauseIcon /> : <PlayIcon />}
                        </button>
                    )}

                    {/* Next episode / track, right after Play (owner). Present
                        only when the server named a next file. */}
                    {onNext && (
                        <button type="button" class="wt-player-btn wt-player-btn--next" onClick={seeking || nextBusy ? undefined : onNext} disabled={seeking || nextBusy}
                            aria-label={nextLabel ? `${t('player.next')}: ${nextLabel}` : t('player.next')} title={nextLabel ? `${t('player.next')}: ${nextLabel}` : t('player.next')}>
                            {nextBusy ? <span class="wt-player-btn-spinner" aria-hidden="true" /> : <NextIcon />}
                        </button>
                    )}

                    {features.duration && (
                        <TimeDisplay currentTime={currentTime} duration={duration} />
                    )}
                </div>

                {/* Right group: volume, speed, captions, fullscreen, more */}
                <div class="wt-player-controls-right">
                    {features.volume && (
                        <VolumeControl
                            volume={volume}
                            muted={muted}
                            onVolumeChange={onVolumeChange}
                            onToggleMute={onToggleMute}
                        />
                    )}

                    {features.speed && (
                        <SpeedControl rate={rate} onRateChange={onRateChange} menu={isVideo} />
                    )}

                    {features.advancedtracks && (
                        <button type="button" class="wt-player-btn" onClick={onCaptionsClick} aria-label={t('player.subtitlesAndAudio')}>
                            <CaptionsIcon />
                        </button>
                    )}

                    {features.fullscreen && isVideo && onTogglePip && (
                        <button type="button" class="wt-player-btn wt-player-btn--pip" onClick={onTogglePip} aria-pressed={pip ? 'true' : 'false'} aria-label={pip ? t('player.pipExit') : t('player.pip')} title={pip ? t('player.pipExit') : t('player.pip')}>
                            <PipIcon />
                        </button>
                    )}

                    {features.fullscreen && isVideo && onToggleWide && !pip && (
                        <button type="button" class="wt-player-btn wt-player-btn--wide" onClick={onToggleWide} aria-pressed={wide ? 'true' : 'false'} aria-label={wide ? t('player.normalWidth') : t('player.stretch')} title={wide ? t('player.normalWidth') : t('player.stretch')}>
                            {wide ? <NarrowIcon /> : <WideIcon />}
                        </button>
                    )}

                    {features.fullscreen && isVideo && !pip && (
                        <button type="button" class="wt-player-btn" onClick={onToggleFullscreen} aria-label={fullscreen ? t('player.exitFullscreen') : t('player.fullscreen')}>
                            {fullscreen ? <ExitFullscreenIcon /> : <FullscreenIcon />}
                        </button>
                    )}

                    {/* "More" (three dots): autoplay of the next file, at any time
                        and with its name on it; "Compatibility mode" on a stream
                        the transcoder passes through. Always the LAST thing on
                        the right (owner) -- after fullscreen, where a menu is
                        looked for. Only where it has something to hold. */}
                    {((onNext && onToggleAutoplayNext) || onCompatMode || onSubPos) && (
                        <SettingsControl
                            autoplayNext={autoplayNext}
                            onToggleAutoplayNext={onNext && onToggleAutoplayNext ? onToggleAutoplayNext : null}
                            onCompatMode={onCompatMode || null}
                            subPos={subPos}
                            onSubPos={onSubPos || null} />
                    )}
                </div>
            </div>
        </div>
    );
}
