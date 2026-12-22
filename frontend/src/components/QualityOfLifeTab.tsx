import {useEffect, useId, useRef, useState} from 'react';
import toast from '../lib/toast';
import {GetQualityOfLife, SetQualityOfLife} from '../../wailsjs/go/main/App';
import type {core} from '../../wailsjs/go/models';
import {RegulationNotes} from './RegulationNotes';

interface QualityOfLifeTabProps {
    platform: string | null;
}

// Only the settings the player touched.
interface Draft {
    switches: Record<string, boolean>;
    sliders: Record<string, number>;
}

const EMPTY_DRAFT: Draft = {switches: {}, sliders: {}};
const CUSTOM_NOTE = 'Custom value in this save';
// Values are float32 in the save, so equal settings can differ slightly.
const FLOAT_NOISE = 1e-4;

const BAN_RISK = 'These settings edit the same game data file as the Network tab and could be detected. Use them at your own risk.';

const ACTIVATION_STEPS = [
    'Apply the settings and save the file (Save As).',
    'Copy the save to your console.',
    'Start Elden Ring and load any character.',
    'Exit to the main menu without closing the game.',
    'Load any character again. The settings are now active.',
];

const same = (a: number, b: number) => Math.abs(a - b) < FLOAT_NOISE;
const inRange = (s: core.QualityOfLifeSlider, value: number) =>
    value > s.min - FLOAT_NOISE && value < s.max + FLOAT_NOISE;
const clean = (value: number) => Number(value.toFixed(4));
// A value outside the range is shown as it is, not rounded to the step.
const shownValue = (s: core.QualityOfLifeSlider, value: number) =>
    clean(inRange(s, value) ? Math.round(value / s.step) * s.step : value);

// The settings in the draft that differ from what the save holds.
function changesOf(saved: core.QualityOfLife, draft: Draft): Draft {
    const changes: Draft = {switches: {}, sliders: {}};
    for (const {id, state} of saved.switches) {
        const on = draft.switches[id];
        if (on !== undefined && (state === 'custom' || on !== (state === 'on'))) changes.switches[id] = on;
    }
    for (const {id, value} of saved.sliders) {
        const next = draft.sliders[id];
        if (next !== undefined && !same(next, value)) changes.sliders[id] = next;
    }
    return changes;
}

const message = (text: string) => (
    <div className="flex items-center justify-center h-full text-muted-foreground text-sm">{text}</div>
);

const heading = (text: string) => (
    <h3 className="text-xs font-black uppercase tracking-[0.15em] text-foreground/80 mb-1">{text}</h3>
);

export function QualityOfLifeTab({platform}: QualityOfLifeTabProps) {
    const [saved, setSaved] = useState<core.QualityOfLife | null>(null);
    const [draft, setDraft] = useState(EMPTY_DRAFT);
    const [error, setError] = useState('');
    const [applying, setApplying] = useState(false);
    // Bumped on platform change and unmount, so late async results are dropped.
    const session = useRef(0);

    const showSaved = (settings: core.QualityOfLife | null) => {
        setSaved(settings);
        setDraft(EMPTY_DRAFT);
    };

    useEffect(() => {
        const current = ++session.current;
        showSaved(null);
        setError('');
        setApplying(false);
        if (!platform || platform === 'PC') return;
        GetQualityOfLife()
            .then(settings => {
                if (session.current === current) showSaved(settings);
            })
            .catch(e => {
                if (session.current === current) setError(String(e));
            });
        return () => { session.current++; };
    }, [platform]);

    if (!platform) return message('Load a save file first');
    if (platform === 'PC') return message('Quality of life settings are available for PS4 / PS5 saves only.');
    if (error) return message(error);
    if (!saved) return message('Loading regulation data...');

    const changes = changesOf(saved, draft);
    const dirty = Object.keys(changes.switches).length + Object.keys(changes.sliders).length > 0;

    const valueOf = (s: core.QualityOfLifeSlider) => draft.sliders[s.id] ?? s.value;
    const isDefault = (s: core.QualityOfLifeSlider) => same(valueOf(s), s.default);
    const allDefault = saved.sliders.every(isDefault)
        && saved.switches.every(s => !(draft.switches[s.id] ?? s.state !== 'off'));

    const setSwitch = (id: string, on: boolean) =>
        setDraft(d => ({...d, switches: {...d.switches, [id]: on}}));
    const setSliders = (values: Record<string, number>) =>
        setDraft(d => ({...d, sliders: {...d.sliders, ...values}}));
    const defaultsOf = (sliders: core.QualityOfLifeSlider[]) =>
        Object.fromEntries(sliders.map(s => [s.id, s.default]));

    const resetAll = () => setDraft({
        switches: Object.fromEntries(saved.switches.map(s => [s.id, false])),
        sliders: defaultsOf(saved.sliders),
    });

    const apply = async () => {
        const current = session.current;
        setApplying(true);
        try {
            await SetQualityOfLife(changes);
            const settings = await GetQualityOfLife();
            if (session.current !== current) return;
            showSaved(settings);
            toast.success('Quality of life settings applied. Use Save As, then load a character, exit to the main menu and load again.');
        } catch (e) {
            if (session.current === current) toast.error(String(e));
        } finally {
            if (session.current === current) setApplying(false);
        }
    };

    const groups = [...new Set(saved.sliders.map(s => s.group))];

    return (
        <div className="space-y-3 animate-in fade-in duration-200">
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                <section className="rounded-lg border border-border bg-muted/10 p-4">
                    {heading('Less waiting')}
                    <p className="text-xs text-muted-foreground mb-3.5">Each option is separate. Off means the game default.</p>
                    <div className="space-y-2.5">
                        {saved.switches.map(s => (
                            <SettingSwitch key={s.id} setting={s}
                                on={draft.switches[s.id] ?? s.state === 'on'}
                                custom={s.state === 'custom' && draft.switches[s.id] === undefined}
                                disabled={applying}
                                onToggle={on => setSwitch(s.id, on)} />
                        ))}
                    </div>
                </section>
                <section className="rounded-lg border border-border bg-muted/10 p-4">
                    {heading('Camera')}
                    <p className="text-xs text-muted-foreground mb-3.5">Some bosses use their own camera and are not affected.</p>
                    <div className="space-y-2.5">
                        {groups.map(group => {
                            const sliders = saved.sliders.filter(s => s.group === group);
                            return (
                                <div key={group} role="group" aria-label={group}
                                    className="rounded-lg border border-border/50 bg-card p-3 space-y-3">
                                    <div className="flex items-center justify-between">
                                        <span className="text-xs font-bold text-foreground">{group}</span>
                                        <button type="button" onClick={() => setSliders(defaultsOf(sliders))}
                                            disabled={applying || sliders.every(isDefault)}
                                            className="text-[10px] font-bold text-muted-foreground hover:text-foreground disabled:opacity-40 disabled:pointer-events-none">
                                            Default
                                        </button>
                                    </div>
                                    {sliders.map(s => (
                                        <SettingSlider key={s.id} setting={s} value={valueOf(s)} disabled={applying}
                                            onChange={value => setSliders({[s.id]: value})} />
                                    ))}
                                </div>
                            );
                        })}
                    </div>
                </section>
            </div>

            <div className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-muted/10 px-4 py-3">
                <button type="button" onClick={apply} disabled={applying || !dirty}
                    className="px-4 py-1.5 rounded-md text-[10px] font-bold uppercase tracking-wider bg-primary text-primary-foreground shadow-sm hover:brightness-110 active:scale-95 disabled:opacity-50 disabled:pointer-events-none transition-all">
                    Apply
                </button>
                <button type="button" onClick={resetAll} disabled={applying || allDefault}
                    className="px-4 py-1.5 rounded-md text-[10px] font-bold uppercase tracking-wider bg-muted text-foreground border border-border hover:bg-muted/70 active:scale-95 disabled:opacity-50 disabled:pointer-events-none transition-all">
                    Reset all to default
                </button>
                {dirty && <span className="text-[10px] font-bold text-warning-foreground">Unsaved changes</span>}
            </div>

            <RegulationNotes banRisk={BAN_RISK} activationSteps={ACTIVATION_STEPS} />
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

interface SettingSliderProps {
    setting: core.QualityOfLifeSlider;
    value: number;
    disabled: boolean;
    onChange: (value: number) => void;
}

// A value outside the range leaves the thumb at the end of the track.
function SettingSlider({setting, value, disabled, onChange}: SettingSliderProps) {
    const {group, label, unit, min, max, step} = setting;
    const text = `${shownValue(setting, value)}${unit}`;
    return (
        <div className="space-y-1.5">
            <div className="flex items-baseline justify-between">
                <span className="text-xs font-bold text-foreground">{label}</span>
                <span className="text-xs font-mono font-black text-primary tabular-nums">{text}</span>
            </div>
            <input type="range" min={clean(min)} max={clean(max)} step={clean(step)} value={value}
                disabled={disabled}
                onChange={e => onChange(Number(e.target.value))}
                aria-label={`${group} ${label.toLowerCase()}`}
                aria-valuetext={text}
                className="block w-full h-1.5 rounded-full appearance-none bg-border accent-primary cursor-pointer disabled:opacity-50 disabled:cursor-default [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:w-3.5 [&::-webkit-slider-thumb]:h-3.5 [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:bg-primary" />
            <div className="flex justify-between text-[10px] text-muted-foreground tabular-nums">
                <span>{clean(min)}{unit}</span>
                <span>Default {clean(setting.default)}{unit}</span>
                <span>{clean(max)}{unit}</span>
            </div>
            {!inRange(setting, value) && <p className="text-[10px] font-bold text-warning-foreground">{CUSTOM_NOTE}</p>}
        </div>
    );
}
