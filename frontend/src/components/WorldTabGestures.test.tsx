import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { db } from '../../wailsjs/go/models';

if (typeof globalThis.localStorage === 'undefined') {
    const store = new Map<string, string>();
    Object.defineProperty(globalThis, 'localStorage', {
        configurable: true,
        value: {
            getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
            setItem: (k: string, v: string) => { store.set(k, String(v)); },
            removeItem: (k: string) => { store.delete(k); },
            clear: () => { store.clear(); },
            key: (i: number) => Array.from(store.keys())[i] ?? null,
            get length() { return store.size; },
        },
    });
}

vi.mock('../../wailsjs/go/main/App', () => ({
    GetGraces: vi.fn().mockResolvedValue([]),
    SetGraceVisited: vi.fn().mockResolvedValue(undefined),
    GetBosses: vi.fn().mockResolvedValue([]),
    SetBossDefeated: vi.fn().mockResolvedValue(undefined),
    GetSummoningPools: vi.fn().mockResolvedValue([]),
    SetSummoningPoolActivated: vi.fn().mockResolvedValue(undefined),
    GetColosseums: vi.fn().mockResolvedValue([]),
    SetColosseumUnlocked: vi.fn().mockResolvedValue(undefined),
    GetMapProgress: vi.fn().mockResolvedValue([]),
    SetMapFlag: vi.fn().mockResolvedValue(undefined),
    SetMapRegionFlags: vi.fn().mockResolvedValue(undefined),
    RevealAllMap: vi.fn().mockResolvedValue(undefined),
    ResetMapExploration: vi.fn().mockResolvedValue(undefined),
    RemoveFogOfWar: vi.fn().mockResolvedValue(undefined),
    GetCookbooks: vi.fn().mockResolvedValue([]),
    SetCookbookUnlocked: vi.fn().mockResolvedValue(undefined),
    BulkSetCookbooksUnlocked: vi.fn().mockResolvedValue(undefined),
    GetGestures: vi.fn().mockResolvedValue([]),
    SetGestureUnlocked: vi.fn().mockResolvedValue(undefined),
    BulkSetGesturesUnlocked: vi.fn().mockResolvedValue(undefined),
    GetQuestNPCs: vi.fn().mockResolvedValue([]),
    GetQuestProgress: vi.fn().mockResolvedValue(null),
    SetQuestStep: vi.fn().mockResolvedValue(undefined),
    GetBellBearings: vi.fn().mockResolvedValue([]),
    SetBellBearingUnlocked: vi.fn().mockResolvedValue(undefined),
    BulkSetBellBearings: vi.fn().mockResolvedValue(undefined),
    GetWhetblades: vi.fn().mockResolvedValue([]),
    SetWhetbladeUnlocked: vi.fn().mockResolvedValue(undefined),
    GetUnlockedRegions: vi.fn().mockResolvedValue([]),
    SetRegionUnlocked: vi.fn().mockResolvedValue(undefined),
    BulkSetUnlockedRegions: vi.fn().mockResolvedValue(undefined),
    RecordDiagnosticWorldAction: vi.fn().mockResolvedValue(undefined),
    GetSpectralSteedAttire: vi.fn().mockResolvedValue({ status: 'resolved', activeId: 0, entries: [] }),
    SetSpectralSteedAttire: vi.fn().mockResolvedValue(undefined),
    LockAllSpectralSteedAttires: vi.fn().mockResolvedValue(undefined),
    AddItemsToCharacter: vi.fn(),
}));

vi.mock('../lib/toast', () => ({
    default: { success: vi.fn(), error: vi.fn(), loading: vi.fn(), dismiss: vi.fn() },
}));

vi.mock('../state/safetyMode', () => ({
    useSafetyMode: () => ({ enabled: false, tier: 0, requireConfirmFor: () => false }),
}));

import { BulkSetGesturesUnlocked, GetGestures } from '../../wailsjs/go/main/App';
import { WorldTab } from './WorldTab';

describe('WorldTab gestures that exist twice', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        localStorage.clear();
    });

    const gesture = (id: number, name: string, unlocked: boolean, otherCopy = 0) => ({
        id, name, category: 'Special', unlocked, otherCopy, flags: [],
    });
    const openGestures = async () => {
        render(<WorldTab charIdx={0} platform="PS4" showFlaggedItems={true} saveLoadKey={1} />);
        fireEvent.click(await screen.findByRole('button', { name: 'unlocks' }));
        const header = await screen.findByText('Gestures');
        await waitFor(() => expect(GetGestures).toHaveBeenCalled());
        if (!screen.queryByText('Plain Gesture')) fireEvent.click(header);
        await screen.findByText('Plain Gesture');
    };

    it('Unlock All leaves out the second copy of The Ring', async () => {
        vi.mocked(GetGestures).mockResolvedValue([
            gesture(1, 'Plain Gesture', false),
            gesture(217, 'The Ring (Pre-Order)', true, 219),
            gesture(219, 'The Ring (Co-op)', false, 217),
            gesture(225, 'The Two Fingers', false),
        ] as db.GestureEntry[]);
        await openGestures();
        const header = screen.getByText('Gestures').closest('button');
        fireEvent.click(within(header!).getByRole('button', { name: 'Unlock All' }));
        await waitFor(() => expect(BulkSetGesturesUnlocked).toHaveBeenCalledWith(0, [1, 225], true));
    });

    it('blocks the second copy only while the first one is unlocked', async () => {
        vi.mocked(GetGestures).mockResolvedValue([
            gesture(1, 'Plain Gesture', false),
            gesture(217, 'The Ring (Pre-Order)', true, 219),
            gesture(219, 'The Ring (Co-op)', false, 217),
            gesture(227, 'Ring of Miquella (Pre-Order)', false, 233),
            gesture(233, 'Ring of Miquella', false, 227),
        ] as db.GestureEntry[]);
        await openGestures();
        expect(screen.getByLabelText('The Ring (Co-op)')).toBeDisabled();
        expect(screen.getByLabelText('The Ring (Pre-Order)')).toBeEnabled();
        expect(screen.getByLabelText('Ring of Miquella')).toBeEnabled();
        expect(screen.getByLabelText('Plain Gesture')).toBeEnabled();
    });
});
