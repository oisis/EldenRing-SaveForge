// ChestSyncIcon mirrors the in-game mark: a blue chest with a gold arrow when the
// game refills the item from the chest, grey when it does not.
export function ChestSyncIcon({ enabled, className = 'w-4 h-4' }: { enabled: boolean; className?: string }) {
    return (
        <svg className={className} viewBox="0 0 24 24" fill="none" aria-hidden="true">
            <g className={enabled ? 'text-blue-600 in-data-[theme=dark]:text-blue-400 in-data-[theme=golden]:text-blue-400' : 'text-muted-foreground/60'} stroke="currentColor" strokeWidth="2" strokeLinejoin="round">
                <path d="M3 11V8a4 4 0 0 1 4-4h10a4 4 0 0 1 4 4v3" />
                <path d="M3 11h18v9H3z" fill="currentColor" fillOpacity={enabled ? 0.25 : 0} />
            </g>
            <path
                className={enabled ? 'text-amber-500' : 'text-muted-foreground/60'}
                d="M12 21.5V13m0 0-3.5 3.5M12 13l3.5 3.5"
                stroke="currentColor"
                strokeWidth="2.5"
                strokeLinecap="round"
                strokeLinejoin="round"
            />
        </svg>
    );
}
