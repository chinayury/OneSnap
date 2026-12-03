import { useState } from 'react';
import { X, Download, ExternalLink, SkipForward } from 'lucide-react';
import ReactMarkdown from 'react-markdown';
import { OpenURL, SetSkippedVersion } from '../../wailsjs/go/main/App';
import { updater } from '../../wailsjs/go/models';
import { useT } from '../i18n';

interface UpdateModalProps {
  onClose: () => void;
  updateInfo: updater.UpdateInfo;
}

export function UpdateModal({ onClose, updateInfo }: UpdateModalProps) {
  const t = useT();
  const [skipState, setSkipState] = useState<'idle' | 'saving' | 'failed'>('idle');
  const saving = skipState === 'saving';

  const handleDownload = () => {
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

  return (
    <div className="fixed inset-0 bg-black/60 backdrop-blur-sm flex items-center justify-center z-50">
      <div className="glass-card rounded-2xl w-full max-w-md max-h-[calc(100vh-2rem)] flex flex-col overflow-hidden">
        {/* Header */}
        <div className="flex items-center justify-between p-5 border-b border-white/10">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-emerald-500 to-green-600 flex items-center justify-center">
              <Download className="w-5 h-5 text-white" />
            </div>
            <div>
              <h2 className="text-lg font-bold text-gradient">{t('update.title')}</h2>
              <p className="text-xs text-slate-400">{t('update.desc')}</p>
            </div>
          </div>
          <button
            onClick={onClose}
            disabled={saving}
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
          <button
            onClick={handleSkip}
            disabled={saving}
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
              disabled={saving}
              className="disabled:opacity-50 px-4 py-2.5 rounded-xl font-medium transition-all duration-200
                         bg-white/5 hover:bg-white/10 border border-white/10 hover:border-white/20
                         text-slate-300 hover:text-white"
            >
              {t('update.later')}
            </button>
            <button
              onClick={handleDownload}
              disabled={saving}
              className="disabled:opacity-50 flex items-center gap-2 px-4 py-2.5 rounded-xl font-medium transition-all duration-200
                         bg-gradient-to-r from-emerald-500 to-green-600 hover:from-emerald-400 hover:to-green-500
                         text-white shadow-lg shadow-emerald-500/25 hover:shadow-emerald-500/40"
            >
              <Download className="w-4 h-4" />
              {t('update.download')}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
