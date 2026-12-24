interface RegulationNotesProps {
    banRisk: string;
    activationSteps: string[];
}

// Notes shown under every setting that is written into the save's regulation.
export function RegulationNotes({banRisk, activationSteps}: RegulationNotesProps) {
    return (
        <>
            <div className="rounded-lg border border-warning/60 bg-warning/10 p-3 space-y-1">
                <p className="text-sm font-black uppercase tracking-[0.15em] text-warning-foreground">Ban risk</p>
                <p className="text-sm text-foreground leading-relaxed">{banRisk}</p>
            </div>

            <div className="rounded-lg border border-border/60 bg-muted/10 p-3 space-y-1.5">
                <p className="text-sm font-black uppercase tracking-[0.15em] text-muted-foreground">How to activate on PS4 / PS5</p>
                <ol className="space-y-1.5 list-none">
                    {activationSteps.map((step, i) => (
                        <li key={step} className="flex items-start gap-2">
                            <span className="text-sm font-black text-primary shrink-0">{i + 1}.</span>
                            <span className="text-sm text-foreground/80 leading-relaxed">{step}</span>
                        </li>
                    ))}
                </ol>
                <p className="text-sm text-muted-foreground/70 italic mt-2">
                    Note: these settings work on PS4/PS5 only. You can change them in a PC save, but they will not work on PC.
                </p>
            </div>
        </>
    );
}
