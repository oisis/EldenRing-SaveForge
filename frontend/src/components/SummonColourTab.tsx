import {useEffect, useRef, useState} from 'react';
import toast from '../lib/toast';
import {GetSummonColour, GetSummonColourPalette, SetSummonColour} from '../../wailsjs/go/main/App';
import type {core} from '../../wailsjs/go/models';

interface SummonColourTabProps {
    platform: string | null;
}

const DEFAULT_COLOUR_ID = 'orange';
const DEFAULT_LABEL_SUFFIX = ' (default)';
const NEUTRAL_FIGURE_STROKE = '#6b6f7a';

const ACTIVATION_STEPS = [
    'Apply the colour and save the file (Save As).',
    'Copy the save to your console.',
    'Start Elden Ring and load any character.',
    'Exit to the main menu without closing the game.',
    'Load any character again. The new colour is now active.',
];

const FIGURE = (
    <>
        <circle cx="60" cy="28" r="15" />
        <path d="M42 48h36l12 14 6 42-11 2-6-28-2 36 5 46H66l-6-40-6 40H38l5-46-2-36-6 28-11-2 6-42z" />
    </>
);

const rgb = ([r, g, b]: number[]) => `rgb(${r}, ${g}, ${b})`;

const message = (text: string) => (
    <div className="flex items-center justify-center h-full text-muted-foreground text-sm">{text}</div>
);

export function SummonColourTab({platform}: SummonColourTabProps) {
    const [palette, setPalette] = useState<core.SummonColour[]>([]);
    const [saved, setSaved] = useState('');
    const [selected, setSelected] = useState('');
    const [error, setError] = useState('');
    const [applying, setApplying] = useState(false);
    // Bumped on platform change and unmount, so late async results are dropped.
    const session = useRef(0);

    const showSavedColour = (id: string) => {
        setSaved(id);
        setSelected(id === 'custom' ? '' : id);
    };

    useEffect(() => {
        const current = ++session.current;
        setPalette([]);
        setError('');
        setApplying(false);
        showSavedColour('');
        if (!platform || platform === 'PC') return;
        Promise.all([GetSummonColourPalette(), GetSummonColour()])
            .then(([colours, id]) => {
                if (session.current !== current) return;
                setPalette(colours);
                showSavedColour(id);
            })
            .catch(e => {
                if (session.current === current) setError(String(e));
            });
        return () => { session.current++; };
    }, [platform]);

    const apply = async () => {
        const current = session.current;
        setApplying(true);
        try {
            await SetSummonColour(selected);
            const id = await GetSummonColour();
            if (session.current !== current) return;
            showSavedColour(id);
            toast.success('Summon colour applied. Use Save As, then load a character, exit to the main menu and load again.');
        } catch (e) {
            if (session.current === current) toast.error(String(e));
        } finally {
            if (session.current === current) setApplying(false);
        }
    };

    if (!platform) return message('Load a save file first');
    if (platform === 'PC') return message('Summon colour is available for PS4 / PS5 saves only.');
    if (error) return message(error);
    if (!saved) return message('Loading regulation data...');

    const dirty = selected !== '' && selected !== saved;
    const selectedColour = palette.find(c => c.id === selected);

    return (
        <div className="space-y-3 animate-in fade-in duration-200">
            <div className="grid grid-cols-1 lg:grid-cols-[minmax(0,1fr)_240px] gap-3">
                <section className="rounded-lg border border-border bg-muted/10 p-4">
                    <h3 className="text-xs font-black uppercase tracking-[0.15em] text-foreground/80 mb-1">Cooperator colour</h3>
                    <p className="text-xs text-muted-foreground mb-3.5">
                        Sets the glow of players you summon. Invaders stay red and Hunters stay blue.
                    </p>
                    {saved === 'custom' && (
                        <p className="text-xs text-foreground mb-3.5">This save holds a custom colour that is not in this list.</p>
                    )}
                    <div className="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
                        {palette.map(colour => {
                            const notes = [
                                colour.id === DEFAULT_COLOUR_ID && 'Default',
                                colour.id === saved && 'In this save',
                            ].filter(Boolean).join(' · ');
                            return (
                                <button
                                    key={colour.id}
                                    type="button"
                                    aria-pressed={colour.id === selected}
                                    onClick={() => setSelected(colour.id)}
                                    disabled={applying}
                                    className={`flex items-center gap-3 p-3 min-h-[60px] text-left rounded-lg bg-card border transition-all focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring disabled:opacity-50 disabled:pointer-events-none ${
                                        colour.id === selected ? 'border-primary ring-1 ring-primary' : 'border-border/50'
                                    }`}>
                                    <span className="w-[34px] h-[34px] shrink-0 rounded-full border border-border"
                                        style={{background: rgb(colour.edge)}} />
                                    <span>
                                        <span className="block text-xs font-bold text-foreground">
                                            {colour.label.replace(DEFAULT_LABEL_SUFFIX, '')}
                                        </span>
                                        {notes && <span className="block text-[10px] text-muted-foreground">{notes}</span>}
                                    </span>
                                </button>
                            );
                        })}
                    </div>
                    <div className="flex flex-wrap items-center gap-2 border-t border-border/50 mt-4 pt-3.5">
                        <button type="button" onClick={apply} disabled={applying || !dirty}
                            className="px-4 py-1.5 rounded-md text-[10px] font-bold uppercase tracking-wider bg-primary text-primary-foreground shadow-sm hover:brightness-110 active:scale-95 disabled:opacity-50 disabled:pointer-events-none transition-all">
                            Apply
                        </button>
                        <button type="button" onClick={() => setSelected(DEFAULT_COLOUR_ID)}
                            disabled={applying || selected === DEFAULT_COLOUR_ID}
                            className="px-4 py-1.5 rounded-md text-[10px] font-bold uppercase tracking-wider bg-muted text-foreground border border-border hover:bg-muted/70 active:scale-95 disabled:opacity-50 disabled:pointer-events-none transition-all">
                            Reset to orange
                        </button>
                        {dirty && <span className="text-[10px] font-bold text-warning-foreground">Unsaved changes</span>}
                    </div>
                </section>

                <section className="flex flex-col rounded-lg border border-border bg-muted/10 p-4">
                    <h3 className="text-xs font-black uppercase tracking-[0.15em] text-foreground/80 mb-2.5">Preview</h3>
                    <div className="flex-1 flex items-center justify-center rounded-lg bg-[#14161c] p-2.5">
                        <FigurePreview colour={selectedColour ? rgb(selectedColour.edge) : null} />
                    </div>
                    <p className="text-[10px] text-muted-foreground mt-2">Approximate. The game's lighting changes the shade.</p>
                </section>
            </div>

            <div className="rounded-lg border border-warning/60 bg-warning/10 p-3 space-y-1">
                <p className="text-sm font-black uppercase tracking-[0.15em] text-warning-foreground">Ban risk</p>
                <p className="text-sm text-foreground leading-relaxed">
                    This is a cosmetic change, but it edits the same game data file as the Network tab and could be detected. Use it at your own risk.
                </p>
            </div>

            <div className="rounded-lg border border-border/60 bg-muted/10 p-3 space-y-1.5">
                <p className="text-sm font-black uppercase tracking-[0.15em] text-muted-foreground">How to activate on PS4 / PS5</p>
                <ol className="space-y-1.5 list-none">
                    {ACTIVATION_STEPS.map((step, i) => (
                        <li key={step} className="flex items-start gap-2">
                            <span className="text-sm font-black text-primary shrink-0">{i + 1}.</span>
                            <span className="text-sm text-foreground/80 leading-relaxed">{step}</span>
                        </li>
                    ))}
                </ol>
            </div>
        </div>
    );
}

// Silhouette tinted with the colour; without one it stays neutral and unlit.
function FigurePreview({colour}: {colour: string | null}) {
    return (
        <svg viewBox="-10 0 140 170" width="140" height="150" aria-hidden="true">
            {colour && (
                <g fill={colour} stroke={colour} strokeWidth="7" strokeLinejoin="round" opacity=".28">{FIGURE}</g>
            )}
            <g fill="#3a3d46" stroke={colour ?? NEUTRAL_FIGURE_STROKE} strokeWidth="2.5" strokeLinejoin="round">{FIGURE}</g>
            {colour && <g fill={colour} opacity=".3">{FIGURE}</g>}
        </svg>
    );
}
