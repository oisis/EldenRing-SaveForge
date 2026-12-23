import {useEffect, useId, useRef, useState} from 'react';
import toast from '../lib/toast';
import type {core} from '../../wailsjs/go/models';

// Shared by the tabs that edit regulation settings.

export const CUSTOM_NOTE = 'Custom value in this save';

export const ACTIVATION_STEPS = [
    'Apply the settings and save the file (Save As).',
    'Copy the save to your console.',
    'Start Elden Ring and load any character.',
    'Exit to the main menu without closing the game.',
    'Load any character again. The settings are now active.',
];

export const message = (text: string) => (
    <div className="flex items-center justify-center h-full text-muted-foreground text-sm">{text}</div>
);

export const heading = (text: string) => (
    <h3 className="text-xs font-black uppercase tracking-[0.15em] text-foreground/80 mb-1">{text}</h3>
);

// Reads the settings of a PS4 save and holds the player's unapplied changes.
export function useRegulationSettings<Settings, Draft>(
    platform: string | null, read: () => Promise<Settings>, emptyDraft: Draft,
) {
    const [saved, setSaved] = useState<Settings | null>(null);
    const [draft, setDraft] = useState(emptyDraft);
    const [error, setError] = useState('');
    const [applying, setApplying] = useState(false);
    // Bumped on platform change and unmount, so late async results are dropped.
    const session = useRef(0);

    const showSaved = (settings: Settings | null) => {
        setSaved(settings);
        setDraft(emptyDraft);
    };

    useEffect(() => {
        const current = ++session.current;
        showSaved(null);
        setError('');
        setApplying(false);
        if (!platform || platform === 'PC') return;
        read()
            .then(settings => {
                if (session.current === current) showSaved(settings);
            })
            .catch(e => {
                if (session.current === current) setError(String(e));
            });
        return () => { session.current++; };
    }, [platform]);

    const applyChanges = async (write: () => Promise<void>, successText: string) => {
        const current = session.current;
        setApplying(true);
        try {
            await write();
            const settings = await read();
            if (session.current !== current) return;
            showSaved(settings);
            toast.success(successText);
        } catch (e) {
            if (session.current === current) toast.error(String(e));
        } finally {
            if (session.current === current) setApplying(false);
        }
    };

    return {saved, draft, setDraft, error, applying, applyChanges};
}

// The touched switches that differ from what the save holds.
export function changedSwitches(switches: core.QualityOfLifeSwitch[], draft: Record<string, boolean>) {
    const changes: Record<string, boolean> = {};
    for (const {id, state} of switches) {
        const on = draft[id];
        if (on !== undefined && (state === 'custom' || on !== (state === 'on'))) changes[id] = on;
    }
    return changes;
}

export const allSwitchesOff = (switches: core.QualityOfLifeSwitch[], draft: Record<string, boolean>) =>
    switches.every(s => !(draft[s.id] ?? s.state !== 'off'));

export const switchesOff = (switches: core.QualityOfLifeSwitch[]) =>
    Object.fromEntries(switches.map(s => [s.id, false]));

interface SwitchListProps {
    switches: core.QualityOfLifeSwitch[];
    draft: Record<string, boolean>;
    disabled: boolean;
    onToggle: (id: string, on: boolean) => void;
}

export function SwitchList({switches, draft, disabled, onToggle}: SwitchListProps) {
    return (
        <div className="space-y-2.5">
            {switches.map(s => (
                <SettingSwitch key={s.id} setting={s}
                    on={draft[s.id] ?? s.state === 'on'}
                    custom={s.state === 'custom' && draft[s.id] === undefined}
                    disabled={disabled}
                    onToggle={on => onToggle(s.id, on)} />
            ))}
        </div>
    );
}

interface SettingSwitchProps {
    setting: core.QualityOfLifeSwitch;
    on: boolean;
    custom: boolean;
    disabled: boolean;
    onToggle: (on: boolean) => void;
}

function SettingSwitch({setting, on, custom, disabled, onToggle}: SettingSwitchProps) {
    const id = useId();
    return (
        <button type="button" role="switch" aria-checked={on} disabled={disabled} onClick={() => onToggle(!on)}
            aria-labelledby={`${id}-label`} aria-describedby={`${id}-description`}
            className="w-full flex items-center gap-3 p-3 text-left rounded-lg bg-card border border-border/50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-50 disabled:pointer-events-none">
            <span className="flex-1">
                <span id={`${id}-label`} className="block text-xs font-bold text-foreground">{setting.label}</span>
                <span id={`${id}-description`} className="block text-[11px] text-muted-foreground mt-0.5">
                    {setting.description}
                    {custom && <span className="block font-bold text-warning-foreground">{CUSTOM_NOTE}</span>}
                </span>
            </span>
            <span className={`relative w-9 h-5 shrink-0 rounded-full border ${on ? 'bg-primary border-primary' : 'bg-muted border-border'}`}>
                <span className={`absolute top-[2px] w-3.5 h-3.5 rounded-full transition-all ${on ? 'left-[18px] bg-white' : 'left-[2px] bg-muted-foreground'}`} />
            </span>
        </button>
    );
}

interface SettingsActionsProps {
    dirty: boolean;
    applying: boolean;
    allDefault: boolean;
    onApply: () => void;
    onReset: () => void;
}

export function SettingsActions({dirty, applying, allDefault, onApply, onReset}: SettingsActionsProps) {
    return (
        <div className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-muted/10 px-4 py-3">
            <button type="button" onClick={onApply} disabled={applying || !dirty}
                className="px-4 py-1.5 rounded-md text-[10px] font-bold uppercase tracking-wider bg-primary text-primary-foreground shadow-sm hover:brightness-110 active:scale-95 disabled:opacity-50 disabled:pointer-events-none transition-all">
                Apply
            </button>
            <button type="button" onClick={onReset} disabled={applying || allDefault}
                className="px-4 py-1.5 rounded-md text-[10px] font-bold uppercase tracking-wider bg-muted text-foreground border border-border hover:bg-muted/70 active:scale-95 disabled:opacity-50 disabled:pointer-events-none transition-all">
                Reset all to default
            </button>
            {dirty && <span className="text-[10px] font-bold text-warning-foreground">Unsaved changes</span>}
        </div>
    );
}
