import {GetOnlineWorld, SetOnlineWorld} from '../../wailsjs/go/main/App';
import {RegulationNotes} from './RegulationNotes';
import {
    ACTIVATION_STEPS, SettingsActions, SwitchList, allSwitchesOff, changedSwitches, heading, message,
    switchesOff, useRegulationSettings,
} from './RegulationSettings';

interface OnlineWorldTabProps {
    platform: string | null;
}

// Only the switches the player touched.
const EMPTY_DRAFT: Record<string, boolean> = {};
const INVASION_SWITCH_ID = 'breaks';

const BAN_RISK = 'These settings edit the same game data file as the Network tab and could be detected. Shorter breaks also change how often other players can invade you. Use them at your own risk.';

export function OnlineWorldTab({platform}: OnlineWorldTabProps) {
    const {saved, draft, setDraft, error, applying, applyChanges} =
        useRegulationSettings(platform, GetOnlineWorld, EMPTY_DRAFT);

    if (!platform) return message('Load a save file first');
    if (platform === 'PC') return message('Online world settings are available for PS4 / PS5 saves only.');
    if (error) return message(error);
    if (!saved) return message('Loading regulation data...');

    const changes = changedSwitches(saved, draft);
    const sections = [
        {
            title: 'Invasions',
            note: 'Works in your own world, when you are the host.',
            switches: saved.filter(s => s.id === INVASION_SWITCH_ID),
        },
        {
            title: 'Traces of other players',
            note: 'Each option is separate. Summon signs stay visible.',
            switches: saved.filter(s => s.id !== INVASION_SWITCH_ID),
        },
    ];

    const apply = () => applyChanges(() => SetOnlineWorld(changes),
        'Online world settings applied. Use Save As, then load a character, exit to the main menu and load again.');

    return (
        <div className="space-y-3 animate-in fade-in duration-200">
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
                {sections.map(({title, note, switches}) => (
                    <section key={title} className="rounded-lg border border-border bg-muted/10 p-4">
                        {heading(title)}
                        <p className="text-xs text-muted-foreground mb-3.5">{note}</p>
                        <SwitchList switches={switches} draft={draft} disabled={applying}
                            onToggle={(id, on) => setDraft(d => ({...d, [id]: on}))} />
                    </section>
                ))}
            </div>

            <SettingsActions dirty={Object.keys(changes).length > 0} applying={applying}
                allDefault={allSwitchesOff(saved, draft)}
                onApply={apply} onReset={() => setDraft(switchesOff(saved))} />

            <RegulationNotes banRisk={BAN_RISK} activationSteps={ACTIVATION_STEPS} />
        </div>
    );
}
