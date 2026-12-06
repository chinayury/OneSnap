import { useEffect, useState } from 'react';
import { X, Download, ExternalLink, SkipForward, RefreshCw, CheckCircle2, AlertTriangle } from 'lucide-react';
import ReactMarkdown from 'react-markdown';
import { OpenURL, SetSkippedVersion, DownloadUpdate, CancelUpdate, RestartForUpdate } from '../../wailsjs/go/main/App';
import { EventsOn, EventsOff } from '../../wailsjs/runtime/runtime';
import { updater } from '../../wailsjs/go/models';
import { useT } from '../i18n';

interface UpdateModalProps {
  onClose: () => void;
  updateInfo: updater.UpdateInfo;
}

type UpdatePhase =
  | 'idle'          // Not downloading yet
  | 'downloading'   // Downloading + staging
  | 'cancelling'    // Waiting for backend cancellation cleanup
  | 'staged'        // Downloaded and staged; restarting automatically
  | 'restarting'    // Restart script launched
  | 'failed';       // Download/staging failed

export function UpdateModal({ onClose, updateInfo }: UpdateModalProps) {
  const t = useT();
  const [skipState, setSkipState] = useState<'idle' | 'saving' | 'failed'>('idle');
  const saving = skipState === 'saving';

  const [phase, setPhase] = useState<UpdatePhase>('idle');
  const [progress, setProgress] = useState<{ downloaded: number; total: number } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const busy = phase === 'downloading' || phase === 'cancelling' || phase === 'staged' || phase === 'restarting';

  // Wire up backend update progress/staging events once.
  useEffect(() => {
    const onProgress = (data: unknown) => {
      setProgress(data as { downloaded: number; total: number });
    };
    const onStaged = async (token: unknown) => {
      // Ready to replace. Per the user's choice, restart automatically.
      setPhase('staged');
      try {
        setPhase('restarting');
        await RestartForUpdate(String(token ?? ''));
      } catch (err) {
        console.error('Restart for update failed:', err);
        setPhase('failed');
        setError(t('update.failed'));
      }
    };
    const onCancelled = () => {
      setPhase('idle');
      setProgress(null);
      setError(null);
    };
    const onFailed = (reason: unknown) => {
      console.error('Update failed:', reason);
      setPhase('failed');
      setError(t('update.failed'));
    };

    EventsOn('update:progress', onProgress);
    EventsOn('update:staged', onStaged);
    EventsOn('update:cancelled', onCancelled);
    EventsOn('update:failed', onFailed);
    return () => {
      EventsOff('update:progress');
      EventsOff('update:staged');
      EventsOff('update:cancelled');
      EventsOff('update:failed');
    };
  }, [t]);

  const handleDownload = async () => {
    // Kick off the backend download + staging flow.
    setError(null);
    setPhase('downloading');
    setProgress({ downloaded: 0, total: 0 });
    try {
      await DownloadUpdate(updateInfo);
    } catch (err) {
      console.error('Failed to start download:', err);
      setPhase('failed');
      setError(t('update.failed'));
    }
  };

  const handleCancelDownload = async () => {
    setPhase('cancelling');
    try {
      await CancelUpdate();
    } catch (err) {
      console.error('Failed to cancel update:', err);
      setPhase('failed');
      setError(t('update.failed'));
    }
  };

  const handleManualDownload = () => {
    if (updateInfo.downloadUrl) {
      OpenURL(updateInfo.downloadUrl);
    }
    onClose();
  };

  const handleViewRelease = () => {
    if (updateInfo.releaseUrl) {
      OpenURL(updateInfo.releaseUrl);
    }
  };

  const handleSkip = async () => {
    setSkipState('saving');
    try {
      await SetSkippedVersion(updateInfo.latestVersion);
    } catch {
      setSkipState('failed');
      return;
    }
    onClose();
  };

  // Parse release notes - take first 500 chars
  const releaseNotes = updateInfo.releaseNotes
    ? updateInfo.releaseNotes.substring(0, 500) + (updateInfo.releaseNotes.length > 500 ? '...' : '')
    : t('update.no.notes');

  // Progress bar percent
  const pct =
    progress && progress.total > 0
      ? Math.min(100, Math.round((progress.downloaded / progress.total) * 100))
      : phase === 'downloading'
        ? 0
        : 100;

  const downloading = phase === 'downloading' || phase === 'cancelling' || phase === 'staged';
  const fmtMB = (n: number) => (n / (1024 * 1024)).toFixed(1);

  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm flex items-center justify-center z-50">
      <div className="glass-card rounded-2xl w-full max-w-md max-h-[calc(100vh-2rem)] flex flex-col overflow-hidden">
        {/* Header */}
        <div className="flex items-center justify-between p-5 border-b border-white/10">
          <div className="flex items-center gap-3">
            <div className={`w-10 h-10 rounded-xl flex items-center justify-center ${
              phase === 'failed'
                ? 'bg-gradient-to-br from-rose-500 to-red-600'
                : phase === 'restarting' || phase === 'staged'
                  ? 'bg-gradient-to-br from-emerald-500 to-green-600'
                  : 'bg-gradient-to-br from-emerald-500 to-green-600'
            }`}>
              {phase === 'failed' ? (
                <AlertTriangle className="w-5 h-5 text-white" />
              ) : phase === 'restarting' || phase === 'staged' ? (
                <CheckCircle2 className="w-5 h-5 text-white" />
              ) : (
                <Download className="w-5 h-5 text-white" />
              )}
            </div>
            <div>
              <h2 className="text-lg font-bold text-gradient">{t('update.title')}</h2>
              <p className="text-xs text-slate-400">
                {phase === 'downloading' && t('update.downloading', { percent: pct })}
                {phase === 'cancelling' && t('update.cancelling')}
                {phase === 'staged' && t('update.downloaded')}
                {phase === 'restarting' && t('update.restarting')}
                {phase === 'failed' && t('update.failed.manual')}
                {phase === 'idle' && t('update.desc')}
              </p>
            </div>
          </div>
          <button
            onClick={onClose}
            disabled={saving || busy}
            className="p-2 disabled:opacity-50 rounded-lg text-slate-400 hover:text-white hover:bg-white/10 transition-all duration-200"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        {/* Content */}
        <div className="flex min-h-0 flex-col gap-4 p-5">
          {/* Version info */}
          <div className="flex items-center justify-between p-4 rounded-xl bg-white/5 border border-white/10">
            <div>
              <p className="text-xs text-slate-400 mb-1">{t('update.current')}</p>
              <p className="text-slate-200 font-mono">{updateInfo.currentVersion}</p>
            </div>
            <div className="text-2xl text-slate-500">→</div>
            <div className="text-right">
              <p className="text-xs text-slate-400 mb-1">{t('update.new')}</p>
              <p className="text-emerald-400 font-mono font-semibold">{updateInfo.latestVersion}</p>
            </div>
          </div>

          {/* Progress bar while downloading/staging */}
          {(phase === 'downloading' || phase === 'cancelling' || phase === 'staged' || phase === 'restarting') && (
            <div className="rounded-xl bg-white/5 border border-white/10 p-4">
              <div className="flex justify-between text-xs text-slate-400 mb-2">
                <span>{phase === 'restarting' ? t('update.restarting') : t('update.downloading', { percent: pct })}</span>
                {progress && progress.total > 0 && (
                  <span>{fmtMB(progress.downloaded)} / {fmtMB(progress.total)} MB</span>
                )}
              </div>
              <div className="h-2 rounded-full bg-white/10 overflow-hidden">
                <div
                  className="h-full rounded-full bg-gradient-to-r from-emerald-500 to-green-600 transition-all duration-300"
                  style={{ width: `${pct}%` }}
                />
              </div>
              {phase === 'downloading' && (
                <button
                  onClick={handleCancelDownload}
                  className="mt-3 w-full rounded-lg border border-white/10 bg-white/5 px-3 py-2 text-xs text-slate-300 transition-colors hover:bg-white/10 hover:text-white"
                >
                  {t('update.cancel')}
                </button>
              )}
            </div>
          )}

          {/* Error banner */}
          {phase === 'failed' && (
            <div className="rounded-xl bg-rose-500/10 border border-rose-500/30 p-3 text-sm text-rose-200" role="alert">
              {error ?? t('update.failed')}
            </div>
          )}

          {/* Release notes */}
          <div className="flex min-h-0 flex-col">
            <div className="flex items-center justify-between mb-2">
              <p className="text-sm text-slate-300 font-medium">{t('update.whats.new')}</p>
              <button
                onClick={handleViewRelease}
                className="text-xs text-violet-400 hover:text-violet-300 flex items-center gap-1 transition-colors"
              >
                <ExternalLink className="w-3 h-3" />
                {t('update.view.github')}
              </button>
            </div>
            <div className="p-3 rounded-xl bg-white/5 border border-white/10 max-h-48 overflow-y-auto prose-changelog">
              <ReactMarkdown
                components={{
                  h1: ({ children }) => <h1 className="text-base font-bold text-slate-200 mb-2 mt-0">{children}</h1>,
                  h2: ({ children }) => <h2 className="text-sm font-semibold text-slate-300 mb-2 mt-3 first:mt-0">{children}</h2>,
                  h3: ({ children }) => <h3 className="text-sm font-medium text-slate-300 mb-1 mt-2">{children}</h3>,
                  p: ({ children }) => <p className="text-sm text-slate-400 mb-2 last:mb-0">{children}</p>,
                  ul: ({ children }) => <ul className="text-sm text-slate-400 mb-2 pl-4 space-y-1">{children}</ul>,
                  ol: ({ children }) => <ol className="text-sm text-slate-400 mb-2 pl-4 space-y-1 list-decimal">{children}</ol>,
                  li: ({ children }) => <li className="text-sm text-slate-400 list-disc">{children}</li>,
                  strong: ({ children }) => <strong className="font-semibold text-slate-300">{children}</strong>,
                  em: ({ children }) => <em className="italic text-slate-400">{children}</em>,
                  code: ({ children }) => <code className="px-1.5 py-0.5 rounded bg-white/10 text-xs font-mono text-violet-300">{children}</code>,
                  a: ({ href, children }) => (
                    <a href={href} className="text-violet-400 hover:text-violet-300 underline" onClick={(e) => { e.preventDefault(); if (href) OpenURL(href); }}>
                      {children}
                    </a>
                  ),
                  blockquote: ({ children }) => <blockquote className="border-l-2 border-violet-500/50 pl-3 my-2 text-slate-400 italic">{children}</blockquote>,
                  hr: () => <hr className="border-white/10 my-3" />,
                }}
              >
                {releaseNotes}
              </ReactMarkdown>
            </div>
          </div>
        </div>

        {skipState === 'failed' && (
          <p role="alert" className="px-5 pb-4 text-sm text-red-300">
            {t('update.skip.failed')}
          </p>
        )}

        {/* Footer */}
        <div className="flex justify-between gap-3 p-5 border-t border-white/10">
          {phase === 'failed' ? (
            <>
              <button
                onClick={handleDownload}
                className="px-4 py-2.5 rounded-xl font-medium transition-all duration-200
                           bg-white/5 hover:bg-white/10 border border-white/10 hover:border-white/20
                           text-slate-300 hover:text-white"
              >
                <RefreshCw className="w-4 h-4 inline mr-1.5 -mt-0.5" />
                {t('update.retry')}
              </button>
              <button
                onClick={handleManualDownload}
                className="px-4 py-2.5 rounded-xl font-medium transition-all duration-200
                           bg-gradient-to-r from-violet-500 to-purple-600 hover:from-violet-400 hover:to-purple-500
                           text-white shadow-lg shadow-violet-500/25 flex items-center gap-2"
              >
                <ExternalLink className="w-4 h-4" />
                {t('update.go.github')}
              </button>
            </>
          ) : (
            <>
              <button
                onClick={handleSkip}
                disabled={saving || busy}
                className="disabled:opacity-50 flex items-center gap-2 px-3 py-2.5 rounded-xl font-medium transition-all duration-200
                           bg-white/5 hover:bg-white/10 border border-white/10 hover:border-white/20
                           text-slate-400 hover:text-slate-200"
              >
                <SkipForward className="w-4 h-4" />
                {saving ? t('status.saving') : t('update.skip')}
              </button>
              <div className="flex gap-3">
                <button
                  onClick={onClose}
                  disabled={saving || busy}
                  className="disabled:opacity-50 px-4 py-2.5 rounded-xl font-medium transition-all duration-200
                             bg-white/5 hover:bg-white/10 border border-white/10 hover:border-white/20
                             text-slate-300 hover:text-white"
                >
                  {t('update.later')}
                </button>
                <button
                  onClick={handleDownload}
                  disabled={saving || busy}
                  className="disabled:opacity-50 flex items-center gap-2 px-4 py-2.5 rounded-xl font-medium transition-all duration-200
                             bg-gradient-to-r from-emerald-500 to-green-600 hover:from-emerald-400 hover:to-green-500
                             text-white shadow-lg shadow-emerald-500/25 hover:shadow-emerald-500/40"
                >
                  <Download className="w-4 h-4" />
                  {downloading ? t('update.downloading', { percent: pct }) : t('update.download.install')}
                </button>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}