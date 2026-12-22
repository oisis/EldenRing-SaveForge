import {createPortal} from 'react-dom';
import type {HostKeyChange} from '../lib/hostKey';

interface HostKeyModalProps {
    target: string;
    change: HostKeyChange;
    onTrust: () => void;
    onCancel: () => void;
}

// Shown when an SSH target presents another host key than the remembered one.
export function HostKeyModal({target, change, onTrust, onCancel}: HostKeyModalProps) {
    return createPortal(
        <div role="dialog" aria-label="SSH host key changed" className="fixed inset-0 z-[120] flex items-center justify-center bg-background/80 backdrop-blur-sm animate-in fade-in duration-200">
            <div className="bg-card p-8 rounded-2xl border border-amber-500/40 flex flex-col space-y-5 max-w-lg w-full mx-4 shadow-2xl animate-in zoom-in-95 duration-200">
                <div className="flex items-center space-x-3">
                    <span className="text-2xl">⚠</span>
                    <h2 className="text-sm font-black uppercase tracking-widest text-amber-500">Is this still your device?</h2>
                </div>
                <div className="space-y-3 text-[11px] leading-relaxed text-muted-foreground">
                    <p>
                        <strong className="text-foreground">{target}</strong> identifies itself with a different SSH key than
                        before. The connection was stopped and nothing was sent.
                    </p>
                    <p>
                        This is expected after you reinstall the system on the device, or when another device got its address.
                        If you did neither, someone on the network may be posing as it.
                    </p>
                    <dl className="space-y-1 text-[10px] font-mono break-all">
                        <div><dt className="inline">Before: </dt><dd className="inline">{change.known}</dd></div>
                        <div><dt className="inline">Now: </dt><dd className="inline text-foreground">{change.presented}</dd></div>
                    </dl>
                </div>
                <div className="flex justify-end space-x-3 pt-1">
                    <button autoFocus onClick={onCancel}
                        className="px-4 py-2 rounded text-[11px] font-black uppercase tracking-widest text-muted-foreground border border-border/50 hover:bg-muted/30 transition-all">
                        Cancel
                    </button>
                    <button onClick={onTrust}
                        className="px-4 py-2 rounded text-[11px] font-black uppercase tracking-widest text-white bg-amber-600 hover:bg-amber-700 transition-all">
                        Trust new key
                    </button>
                </div>
            </div>
        </div>,
        document.body,
    );
}
