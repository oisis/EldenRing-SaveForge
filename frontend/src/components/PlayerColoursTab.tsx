import {useState} from 'react';
import {GetPlayerColour, GetPlayerColourPalette, SetPlayerColour} from '../../wailsjs/go/main/App';
import {SummonColourTab, type ColourRole} from './SummonColourTab';

interface PlayerColoursTabProps {
    platform: string | null;
}

const roleBindings = (role: string) => ({
    getPalette: () => GetPlayerColourPalette(role),
    getColour: () => GetPlayerColour(role),
    setColour: (id: string) => SetPlayerColour(role, id),
});

// `dot` is the role's default colour. A role without `colours` is the panel's
// own cooperator role.
const ROLES: {id: string; label: string; dot: string; colours?: ColourRole}[] = [
    {id: 'cooperators', label: 'Cooperators', dot: 'rgb(200, 120, 80)'},
    {
        id: 'invaders', label: 'Invaders', dot: 'rgb(255, 40, 40)',
        colours: {
            heading: 'Invader colour',
            description: 'Sets the glow of invaders, recusants and duelists from red signs.',
            defaultColourId: 'red',
            subject: 'Invader colour',
            ...roleBindings('invaders'),
        },
    },
    {
        id: 'hunters', label: 'Hunters', dot: 'rgb(112, 118, 255)',
        colours: {
            heading: 'Hunter colour',
            description: 'Sets the glow of Hunters who come to help you.',
            defaultColourId: 'blue',
            subject: 'Hunter colour',
            ...roleBindings('hunters'),
        },
    },
    {
        id: 'own', label: 'Your character', dot: 'rgb(170, 170, 170)',
        colours: {
            heading: 'Your character',
            description: 'Sets the glow of your own character on your screen.',
            defaultColourId: 'none',
            subject: 'Character colour',
            ...roleBindings('own'),
        },
    },
];

export function PlayerColoursTab({platform}: PlayerColoursTabProps) {
    const [role, setRole] = useState(ROLES[0]);
    // The panel is remounted per role, so the chosen radio takes the focus back.
    const [switched, setSwitched] = useState(false);

    if (!platform || platform === 'PC') return <SummonColourTab platform={platform} />;

    const roleSwitch = (
        <div role="radiogroup" aria-label="Player role"
            className="flex gap-1 p-1 rounded-lg border border-border/50 bg-muted/30">
            {ROLES.map(r => (
                <label key={r.id}
                    className={`flex items-center gap-2 px-3 py-1.5 rounded-md border text-xs font-bold cursor-pointer has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-ring has-[:disabled]:opacity-50 has-[:disabled]:cursor-default ${
                        r === role ? 'bg-card text-foreground border-border shadow-sm' : 'text-muted-foreground border-transparent'
                    }`}>
                    <input type="radio" name="player-colour-role" className="sr-only"
                        checked={r === role}
                        autoFocus={switched && r === role}
                        onChange={() => { setRole(r); setSwitched(true); }} />
                    <span className="w-2.5 h-2.5 rounded-full" style={{background: r.dot}} />
                    {r.label}
                </label>
            ))}
        </div>
    );

    return <SummonColourTab key={role.id} platform={platform} role={role.colours} roleSwitch={roleSwitch} />;
}
