import {createPortal} from 'react-dom';
import {db} from '../../wailsjs/go/models';
import {useModalEscape} from './templates/useModalEscape';

// Asks before a kill that changes the world permanently. State and the save
// mutation stay in WorldTab.
interface WorldChangeConfirmModalProps {
    // Bosses about to be killed that carry a worldChange.
    bosses: db.BossEntry[];
    onCancel: () => void;
    onConfirm: () => void;
}

export function WorldChangeConfirmModal({bosses, onCancel, onConfirm}: WorldChangeConfirmModalProps) {
    const onDialogKeyDown = useModalEscape(onCancel);
    return createPortal(
        <div className="fixed inset-0 z-[120] flex items-center justify-center bg-background/80 backdrop-blur-sm animate-in fade-in duration-200">
            <div role="dialog" aria-modal="true" aria-label="Permanent world change" onKeyDown={onDialogKeyDown}
                className="bg-card p-6 rounded-2xl border-2 border-amber-500/40 w-full max-w-md mx-4 shadow-2xl space-y-4 animate-in zoom-in-95 duration-200">
                <h3 className="text-sm font-black uppercase tracking-[0.15em] text-amber-800 dark:text-amber-300">⚠ Permanent world change</h3>
                <ul className="space-y-1 text-[11px] leading-relaxed text-foreground">
                    {bosses.map(b => <li key={b.id}><strong>{b.name}</strong>: {b.worldChange}</li>)}
                </ul>
                <p className="text-[11px] leading-relaxed text-muted-foreground">Respawning the boss does not undo this change.</p>
                <div className="flex gap-2">
                    <button type="button" autoFocus onClick={onCancel}
                        className="flex-1 px-4 py-2.5 bg-muted/30 text-muted-foreground rounded-md text-[10px] font-black uppercase tracking-widest border border-border hover:bg-muted/50 transition-all">
                        Cancel
                    </button>
                    <button type="button" onClick={onConfirm}
                        className="flex-1 px-4 py-2.5 bg-foreground text-background rounded-md text-[10px] font-black uppercase tracking-widest hover:brightness-110 active:scale-95 transition-all">
                        Kill
                    </button>
                </div>
            </div>
        </div>,
        document.body,
    );
}
