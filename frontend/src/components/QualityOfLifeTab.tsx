import {GetQualityOfLife, SetQualityOfLife} from '../../wailsjs/go/main/App';
import type {core} from '../../wailsjs/go/models';
import {RegulationNotes} from './RegulationNotes';
import {
    ACTIVATION_STEPS, CUSTOM_NOTE, SettingsActions, SwitchList, allSwitchesOff, changedSwitches, heading,
    message, switchesOff, useRegulationSettings,
} from './RegulationSettings';

interface QualityOfLifeTabProps {
    platform: string | null;
}

// Only the settings the player touched.
interface Draft {
    switches: Record<string, boolean>;
    sliders: Record<string, number>;
}

const EMPTY_DRAFT: Draft = {switches: {}, sliders: {}};
// Values are float32 in the save, so equal settings can differ slightly.
const FLOAT_NOISE = 1e-4;

const BAN_RISK = 'These settings edit the same game data file as the Network tab and could be detected. Use them at your own risk.';

const same = (a: number, b: number) => Math.abs(a - b) < FLOAT_NOISE;
const inRange = (s: core.QualityOfLifeSlider, value: number) =>
    value > s.min - FLOAT_NOISE && value < s.max + FLOAT_NOISE;
const clean = (value: number) => Number(value.toFixed(4));

// The settings in the draft that differ from what the save holds.
function changesOf(saved: core.QualityOfLife, draft: Draft): Draft {
    const changes: Draft = {switches: changedSwitches(saved.switches, draft.switches), sliders: {}};
    for (const {id, value} of saved.sliders) {
        const next = draft.sliders[id];
        if (next !== undefined && !same(next, value)) changes.sliders[id] = next;
    }
    return changes;
}

export function QualityOfLifeTab({platform}: QualityOfLifeTabProps) {
    const {saved, draft, setDraft, error, applying, applyChanges} =
        useRegulationSettings(platform, GetQualityOfLife, EMPTY_DRAFT);

    if (!platform) return message('Load a save file first');
    if (platform === 'PC') return message('Quality of life settings are available for PS4 / PS5 saves only.');
    if (error) return message(error);
    if (!saved) return message('Loading regulation data...');

    const changes = changesOf(saved, draft);
    const dirty = Object.keys(changes.switches).length + Object.keys(changes.sliders).length > 0;

    const valueOf = (s: core.QualityOfLifeSlider) => draft.sliders[s.id] ?? s.value;
    const isDefault = (s: core.QualityOfLifeSlider) => same(valueOf(s), s.default);
    const allDefault = saved.sliders.every(isDefault)
        && allSwitchesOff(saved.switches, draft.switches);

    const setSwitch = (id: string, on: boolean) =>
        setDraft(d => ({...d, switches: {...d.switches, [id]: on}}));
    const setSliders = (values: Record<string, number>) =>
        setDraft(d => ({...d, sliders: {...d.sliders, ...values}}));
    const defaultsOf = (sliders: core.QualityOfLifeSlider[]) =>
        Object.fromEntries(sliders.map(s => [s.id, s.default]));

    const resetAll = () => setDraft({
        switches: switchesOff(saved.switches),
        sliders: defaultsOf(saved.sliders),
    });

    const apply = () => applyChanges(() => SetQualityOfLife(changes),
        'Quality of life settings applied. Use Save As, then load a character, exit to the main menu and load again.');

    const groups = [...new Set(saved.sliders.map(s => s.group))];

    return (
        <div className="space-y-3 animate-in fade-in duration-200">
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                <section className="rounded-lg border border-border bg-muted/10 p-4">
                    {heading('Comfort')}
                    <p className="text-xs text-muted-foreground mb-3.5">Each option is separate. Off means the game default.</p>
                    <SwitchList switches={saved.switches} draft={draft.switches} disabled={applying}
                        onToggle={setSwitch} />
                </section>
                <section className="rounded-lg border border-border bg-muted/10 p-4">
                    {heading('Camera')}
                    <p className="text-xs text-muted-foreground mb-3.5">On foot also moves the camera in boss fights.</p>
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

            <SettingsActions dirty={dirty} applying={applying} allDefault={allDefault}
                onApply={apply} onReset={resetAll} />

            <RegulationNotes banRisk={BAN_RISK} activationSteps={ACTIVATION_STEPS} />
        </div>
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
    const text = `${clean(value)}${unit}`;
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
