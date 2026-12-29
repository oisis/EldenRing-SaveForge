import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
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
    SetBossesDefeated: vi.fn().mockResolvedValue(undefined),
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
    GetQuestNPCs: vi.fn().mockResolvedValue(['Ranni']),
    GetQuestProgress: vi.fn(),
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
}));

vi.mock('../lib/toast', () => ({
    default: { success: vi.fn(), error: vi.fn(), loading: vi.fn(), dismiss: vi.fn() },
}));

vi.mock('../state/safetyMode', () => ({
    useSafetyMode: () => ({ enabled: false, tier: 0, requireConfirmFor: () => false }),
}));

import {
    GetBosses,
    GetGraces,
    GetMapProgress,
    GetQuestNPCs,
    GetQuestProgress,
    SetBossDefeated,
    SetBossesDefeated,
    SetGraceVisited,
    SetMapFlag,
    SetQuestStep,
} from '../../wailsjs/go/main/App';
import toast from '../lib/toast';
import { WorldTab } from './WorldTab';

const mockQuestData: db.QuestNPC = {
    name: 'Ranni',
    steps: [
        {
            description: 'Meet Ranni at Ranni Rise in Liurnia',
            location: 'Three Sisters',
            complete: false,
            flags: [{ id: 1001, current: false, target: 1 }],
        },
        {
            description: 'Speak with miniature Ranni at Ainsel River',
            location: 'Ainsel River',
            complete: false,
            flags: [{ id: 1002, current: false, target: 1 }],
        },
    ],
} as unknown as db.QuestNPC;

describe('WorldTab NPC Quests scroll and mount stability', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        localStorage.clear();
        vi.mocked(GetQuestNPCs).mockResolvedValue(['Ranni']);
        vi.mocked(GetQuestProgress).mockResolvedValue(mockQuestData);
    });

    it('keeps quest steps list mounted and disables action buttons during mutation reload', async () => {
        render(<WorldTab charIdx={0} />);

        // Switch to progress subtab
        const progressTabBtn = await screen.findByRole('button', { name: /^progress$/i });
        fireEvent.click(progressTabBtn);

        // Expand NPC Quests accordion
        const accordionBtn = await screen.findByRole('button', { name: /npc quests/i });
        fireEvent.click(accordionBtn);

        // Select Ranni from NPC dropdown
        const select = screen.getByRole('combobox');
        fireEvent.change(select, { target: { value: 'Ranni' } });

        // Verify initial quest step is displayed
        expect(await screen.findByText('Meet Ranni at Ranni Rise in Liurnia')).toBeInTheDocument();
        expect(screen.getByText('Speak with miniature Ranni at Ainsel River')).toBeInTheDocument();

        // Prepare deferred reload for SetQuestStep mutation
        let resolveReload: (value: db.QuestNPC) => void = () => {};
        const deferredReload = new Promise<db.QuestNPC>((resolve) => {
            resolveReload = resolve;
        });
        vi.mocked(GetQuestProgress).mockImplementationOnce(() => deferredReload);

        // Click "Set" on the first step
        const setButtons = screen.getAllByRole('button', { name: /^set$/i });
        fireEvent.click(setButtons[0]);

        await waitFor(() => {
            expect(SetQuestStep).toHaveBeenCalledWith(0, 'Ranni', 0);
        });

        // While reload is pending (questLoading === true):
        // 1. The step list must remain mounted in the DOM
        expect(screen.getByText('Meet Ranni at Ranni Rise in Liurnia')).toBeInTheDocument();
        expect(screen.getByText('Speak with miniature Ranni at Ainsel River')).toBeInTheDocument();

        // 2. Action buttons and selector should be disabled to prevent duplicate requests
        expect(screen.getAllByRole('button', { name: /^set$/i })[0]).toBeDisabled();
        expect(screen.getByRole('combobox')).toBeDisabled();

        // Resolve the reload promise with step 0 marked complete
        const updatedQuestData: db.QuestNPC = {
            ...mockQuestData,
            steps: [
                {
                    ...mockQuestData.steps[0],
                    complete: true,
                    flags: [{ id: 1001, current: true, target: 1 }],
                },
                mockQuestData.steps[1],
            ],
        } as unknown as db.QuestNPC;
        resolveReload(updatedQuestData);

        // Wait for update to apply
        await waitFor(() => {
            expect(screen.getByRole('button', { name: /^unset$/i })).toBeInTheDocument();
        });

        // Verify only 1 "Set" button remains (for step 1) and buttons are re-enabled
        expect(screen.getAllByRole('button', { name: /^set$/i })).toHaveLength(1);
        expect(screen.getByRole('combobox')).not.toBeDisabled();
    });

    it('keeps quest steps list mounted during individual flag toggle reload', async () => {
        render(<WorldTab charIdx={0} />);

        // Switch to progress subtab and open NPC Quests
        const progressTabBtn = await screen.findByRole('button', { name: /^progress$/i });
        fireEvent.click(progressTabBtn);

        const accordionBtn = await screen.findByRole('button', { name: /npc quests/i });
        fireEvent.click(accordionBtn);

        const select = screen.getByRole('combobox');
        fireEvent.change(select, { target: { value: 'Ranni' } });

        expect(await screen.findByText('Meet Ranni at Ranni Rise in Liurnia')).toBeInTheDocument();

        // Expand step 0 details to expose flag toggle buttons
        fireEvent.click(screen.getByText('Meet Ranni at Ranni Rise in Liurnia'));
        expect(screen.getByText('1001')).toBeInTheDocument();

        // Prepare deferred reload for flag toggle
        let resolveReload: (value: db.QuestNPC) => void = () => {};
        const deferredReload = new Promise<db.QuestNPC>((resolve) => {
            resolveReload = resolve;
        });
        vi.mocked(GetQuestProgress).mockImplementationOnce(() => deferredReload);

        // Toggle flag 1001
        fireEvent.click(screen.getByText('1001').closest('button')!);

        await waitFor(() => {
            expect(SetMapFlag).toHaveBeenCalledWith(0, 1001, true);
        });

        // While reload is pending, the list and expanded flag remain mounted
        expect(screen.getByText('Meet Ranni at Ranni Rise in Liurnia')).toBeInTheDocument();
        expect(screen.getByText('1001')).toBeInTheDocument();
        expect(screen.getByText('1001').closest('button')).toBeDisabled();

        // Resolve reload
        resolveReload(mockQuestData);
        await waitFor(() => {
            expect(screen.getByText('1001').closest('button')).not.toBeDisabled();
        });
    });
});

describe('WorldTab Sites of Grace boss-arena skip', () => {
    const grace = (id: number, name: string, isBossArena: boolean) =>
        ({ id, name, region: 'Limgrave', visited: false, isBossArena }) as unknown as db.GraceEntry;

    beforeEach(() => {
        vi.clearAllMocks();
        localStorage.clear();
        vi.mocked(GetQuestNPCs).mockResolvedValue([]);
        vi.mocked(GetGraces).mockResolvedValue([
            grace(1, 'Plain Grace', false),
            grace(2, 'Arena Grace', true),
        ]);
    });

    const renderAndLoad = async () => {
        render(<WorldTab charIdx={0} />);
        await waitFor(() => expect(GetGraces).toHaveBeenCalled());
        return screen.findByText('Skip Boss Arenas');
    };

    it('labels the checkbox "Skip Boss Arenas" with an explanatory tooltip', async () => {
        const label = await renderAndLoad();
        expect(screen.queryByText('Skip Bosses')).not.toBeInTheDocument();
        expect(label.closest('label')).toHaveAttribute(
            'title',
            'Unlock All leaves boss-arena graces (marked B) locked. It does not defeat bosses or change boss flags.');
    });

    it('Unlock All skips boss-arena graces while the checkbox is checked', async () => {
        const label = await renderAndLoad();
        expect(label.closest('label')!.querySelector('input')).toBeChecked();
        const unlockAll = screen.getAllByRole('button', { name: 'Unlock All' })[0];
        fireEvent.click(unlockAll);
        await waitFor(() => expect(SetGraceVisited).toHaveBeenCalledWith(0, 1, true));
        expect(SetGraceVisited).not.toHaveBeenCalledWith(0, 2, true);
    });

    it('Unlock All includes boss-arena graces when the checkbox is unchecked', async () => {
        const label = await renderAndLoad();
        fireEvent.click(label.closest('label')!.querySelector('input')!);
        fireEvent.click(screen.getAllByRole('button', { name: 'Unlock All' })[0]);
        await waitFor(() => expect(SetGraceVisited).toHaveBeenCalledWith(0, 2, true));
        expect(SetGraceVisited).toHaveBeenCalledWith(0, 1, true);
    });

    it('Unlock All also sends graces that are already unlocked, even skipped boss arenas', async () => {
        vi.mocked(GetGraces).mockResolvedValue([
            { ...grace(1, 'Plain Grace', false), visited: true },
            { ...grace(2, 'Arena Grace', true), visited: true },
            grace(3, 'Locked Arena Grace', true),
        ] as db.GraceEntry[]);
        await renderAndLoad();
        fireEvent.click(screen.getAllByRole('button', { name: 'Unlock All' })[0]);
        await waitFor(() => expect(SetGraceVisited).toHaveBeenCalledWith(0, 2, true));
        expect(SetGraceVisited).toHaveBeenCalledWith(0, 1, true);
        expect(SetGraceVisited).not.toHaveBeenCalledWith(0, 3, true);
    });
});

describe('WorldTab state across characters and refreshes', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        localStorage.clear();
        vi.mocked(GetQuestNPCs).mockResolvedValue(['Ranni']);
        vi.mocked(GetQuestProgress).mockResolvedValue(mockQuestData);
    });

    it('reloads quest progress for the newly selected character', async () => {
        const { rerender } = render(<WorldTab charIdx={0} />);
        fireEvent.click(await screen.findByRole('button', { name: /^progress$/i }));
        fireEvent.click(await screen.findByRole('button', { name: /npc quests/i }));
        fireEvent.change(screen.getByRole('combobox'), { target: { value: 'Ranni' } });
        await screen.findByText('Meet Ranni at Ranni Rise in Liurnia');

        const other = { name: 'Ranni', steps: [{ description: 'Step of the other character', location: '', complete: true, flags: [] }] };
        vi.mocked(GetQuestProgress).mockResolvedValue(other as unknown as db.QuestNPC);
        rerender(<WorldTab charIdx={1} />);

        expect(await screen.findByText('Step of the other character')).toBeInTheDocument();
        expect(GetQuestProgress).toHaveBeenLastCalledWith(1, 'Ranni');
        expect(screen.queryByText('Meet Ranni at Ranni Rise in Liurnia')).toBeNull();
    });

    it('normalises map system flags once, so an undo is not written over', async () => {
        const disabled = () => Promise.resolve([{ id: 82001, name: 'Show Underground', category: 'system', area: 'System', enabled: false }] as unknown as db.MapEntry[]);
        vi.mocked(GetMapProgress).mockImplementation(disabled);
        const { rerender } = render(<WorldTab charIdx={0} saveDataRevision={0} />);
        await waitFor(() => expect(SetMapFlag).toHaveBeenCalledWith(0, 82001, true));

        rerender(<WorldTab charIdx={0} saveDataRevision={1} />);
        await waitFor(() => expect(GetMapProgress).toHaveBeenCalledTimes(2));
        expect(SetMapFlag).toHaveBeenCalledTimes(1);

        rerender(<WorldTab charIdx={1} saveDataRevision={1} />);
        await waitFor(() => expect(SetMapFlag).toHaveBeenCalledWith(1, 82001, true));
    });
});

describe('WorldTab Bosses', () => {
    const boss = (id: number, name: string, extra: Partial<db.BossEntry> = {}) =>
        ({ id, name, region: 'Limgrave', type: 'field', remembrance: false, defeated: false, partial: false, ...extra }) as db.BossEntry;
    const onMutate = vi.fn();

    beforeEach(() => {
        vi.clearAllMocks();
        localStorage.clear();
        sessionStorage.clear();
        vi.mocked(GetQuestNPCs).mockResolvedValue([]);
    });

    const openBosses = async (bosses: db.BossEntry[]) => {
        vi.mocked(GetBosses).mockResolvedValue(bosses);
        render(<WorldTab charIdx={0} onMutate={onMutate} />);
        fireEvent.click(await screen.findByRole('button', { name: /^progress$/i }));
        fireEvent.click(await screen.findByText('Bosses'));
    };
    const expandRegion = () => fireEvent.click(screen.getByRole('button', { name: 'Limgrave' }));
    const checkbox = (name: string) => screen.getByText(name).closest('label')!.querySelector('input')!;

    it('kills all with one bulk call for alive and partial bosses', async () => {
        await openBosses([
            boss(1, 'Alive Boss'),
            boss(2, 'Dead Boss', { defeated: true }),
            boss(3, 'Half Boss', { defeated: true, partial: true }),
        ]);
        fireEvent.click(screen.getByRole('button', { name: 'Kill All' }));
        await waitFor(() => expect(onMutate).toHaveBeenCalledTimes(1));
        expect(SetBossesDefeated).toHaveBeenCalledTimes(1);
        expect(SetBossesDefeated).toHaveBeenCalledWith(0, [1, 3], true);
        expect(SetBossDefeated).not.toHaveBeenCalled();
    });

    it('respawns a region with one bulk call for dead and partial bosses', async () => {
        await openBosses([
            boss(1, 'Alive Boss'),
            boss(2, 'Dead Boss', { defeated: true }),
            boss(3, 'Half Boss', { partial: true }),
        ]);
        fireEvent.click(screen.getByRole('button', { name: 'Respawn' }));
        await waitFor(() => expect(SetBossesDefeated).toHaveBeenCalledWith(0, [2, 3], false));
        expect(SetBossesDefeated).toHaveBeenCalledTimes(1);
    });

    it('re-reads bosses after a single kill, showing other bosses it changed', async () => {
        await openBosses([boss(1, 'Margit'), boss(2, 'Morgott')]);
        expandRegion();
        vi.mocked(GetBosses).mockResolvedValue([boss(1, 'Margit', { defeated: true }), boss(2, 'Morgott', { defeated: true })]);
        fireEvent.click(checkbox('Morgott'));
        await waitFor(() => expect(checkbox('Margit')).toBeChecked());
        expect(SetBossDefeated).toHaveBeenCalledWith(0, 2, true);
        expect(onMutate).toHaveBeenCalledTimes(1);
    });

    it('marks a partial boss and offers Kill to complete it', async () => {
        await openBosses([boss(1, 'Half Boss', { defeated: true, partial: true })]);
        expandRegion();
        expect(screen.getByText('Incomplete')).toHaveAttribute(
            'title', 'Some defeat flags are set and some are not. Kill or respawn the boss to fix it.');
        fireEvent.click(screen.getByRole('button', { name: 'Kill' }));
        await waitFor(() => expect(SetBossesDefeated).toHaveBeenCalledWith(0, [1], true));
    });

    it('asks before a world-changing kill; cancel does nothing and confirm kills', async () => {
        await openBosses([boss(1, 'Maliketh', { worldChange: 'Leyndell becomes the Ashen Capital' })]);
        expandRegion();
        expect(screen.getByText('World')).toHaveAttribute('title', 'Leyndell becomes the Ashen Capital');

        fireEvent.click(checkbox('Maliketh'));
        expect(screen.getByRole('dialog')).toHaveTextContent('Maliketh: Leyndell becomes the Ashen Capital');
        fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
        expect(screen.queryByRole('dialog')).toBeNull();
        expect(SetBossDefeated).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole('button', { name: 'Kill All' }));
        expect(SetBossesDefeated).not.toHaveBeenCalled();
        fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Kill' }));
        await waitFor(() => expect(SetBossesDefeated).toHaveBeenCalledWith(0, [1], true));
    });

    it('cancels the world change question with Escape', async () => {
        await openBosses([boss(1, 'Maliketh', { worldChange: 'Leyndell becomes the Ashen Capital' })]);
        fireEvent.click(screen.getByRole('button', { name: 'Kill All' }));
        expect(screen.getByRole('button', { name: 'Cancel' })).toHaveFocus();
        fireEvent.keyDown(screen.getByRole('dialog'), { key: 'Escape' });
        expect(screen.queryByRole('dialog')).toBeNull();
        expect(SetBossesDefeated).not.toHaveBeenCalled();
    });

    it('asks also when a dead boss with missing flags would change the world', async () => {
        await openBosses([boss(1, 'Maliketh', { defeated: true, partial: true, worldChange: 'Leyndell becomes the Ashen Capital' })]);
        fireEvent.click(screen.getByRole('button', { name: 'Kill All' }));
        expect(screen.getByRole('dialog')).toHaveTextContent('Ashen Capital');
        expect(SetBossesDefeated).not.toHaveBeenCalled();
    });

    it('limits Kill All to the bosses matching the text filter', async () => {
        await openBosses([boss(1, 'Tree Sentinel'), boss(2, 'Margit'), boss(3, 'Ulcerated Tree Spirit')]);
        fireEvent.change(screen.getByRole('textbox', { name: 'Filter bosses' }), { target: { value: 'tree' } });
        fireEvent.click(screen.getByRole('button', { name: 'Kill All' }));
        await waitFor(() => expect(SetBossesDefeated).toHaveBeenCalledWith(0, [1, 3], true));
    });

    it('keeps the shown state and skips onMutate when the call is rejected', async () => {
        await openBosses([boss(1, 'Margit')]);
        expandRegion();
        vi.mocked(SetBossDefeated).mockRejectedValueOnce(new Error('boom'));
        fireEvent.click(checkbox('Margit'));
        await waitFor(() => expect(toast.error).toHaveBeenCalled());
        expect(checkbox('Margit')).not.toBeChecked();
        expect(onMutate).not.toHaveBeenCalled();
        expect(GetBosses).toHaveBeenCalledTimes(1);
    });

    it('re-reads graces and the selected quest, which a kill can change too', async () => {
        vi.mocked(GetQuestNPCs).mockResolvedValue(['Ranni']);
        vi.mocked(GetQuestProgress).mockResolvedValue(mockQuestData);
        await openBosses([boss(1, 'Margit')]);
        expandRegion();
        fireEvent.click(screen.getByText('NPC Quests'));
        fireEvent.change(await screen.findByRole('combobox'), { target: { value: 'Ranni' } });
        await waitFor(() => expect(GetQuestProgress).toHaveBeenCalledTimes(1));
        vi.mocked(GetGraces).mockClear();
        fireEvent.click(checkbox('Margit'));
        await waitFor(() => expect(GetQuestProgress).toHaveBeenCalledTimes(2));
        expect(GetQuestProgress).toHaveBeenLastCalledWith(0, 'Ranni');
        expect(GetGraces).toHaveBeenCalledTimes(1);
    });

    it('ignores an older reload that answers after a newer one', async () => {
        const alive = [boss(1, 'Margit'), boss(2, 'Morgott')];
        await openBosses(alive);
        expandRegion();
        let answerFirst!: (b: db.BossEntry[]) => void;
        vi.mocked(GetBosses)
            .mockImplementationOnce(() => new Promise(r => { answerFirst = r; }))
            .mockResolvedValue([boss(1, 'Margit', { defeated: true }), boss(2, 'Morgott', { defeated: true })]);
        fireEvent.click(checkbox('Margit'));
        await waitFor(() => expect(GetBosses).toHaveBeenCalledTimes(2));
        fireEvent.click(checkbox('Morgott'));
        await waitFor(() => expect(checkbox('Morgott')).toBeChecked());
        await act(async () => answerFirst([boss(1, 'Margit', { defeated: true }), boss(2, 'Morgott')]));
        expect(checkbox('Morgott')).toBeChecked();
    });

    it('shows an active text filter in the collapsed header and drops it for another character', async () => {
        vi.mocked(GetBosses).mockResolvedValue([boss(1, 'Tree Sentinel'), boss(2, 'Margit')]);
        const { rerender } = render(<WorldTab charIdx={0} />);
        fireEvent.click(await screen.findByRole('button', { name: /^progress$/i }));
        fireEvent.click(await screen.findByText('Bosses'));
        const typeFilter = () => fireEvent.change(screen.getByRole('textbox', { name: 'Filter bosses' }), { target: { value: 'tree' } });
        typeFilter();
        fireEvent.click(screen.getByText('Bosses'));
        expect(screen.queryByRole('textbox', { name: 'Filter bosses' })).toBeNull();
        fireEvent.click(screen.getByRole('button', { name: /^filtered: 1/i }));
        expect(screen.queryByRole('button', { name: /^filtered/i })).toBeNull();

        fireEvent.click(screen.getByText('Bosses'));
        typeFilter();
        rerender(<WorldTab charIdx={1} />);
        await waitFor(() => expect(screen.queryByRole('button', { name: /^filtered/i })).toBeNull());
    });
});
