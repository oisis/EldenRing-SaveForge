import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';

vi.mock('../../wailsjs/go/main/App', () => ({
    GetCharacter: vi.fn(),
    SaveCharacter: vi.fn(),
    SetChestSync: vi.fn(),
    RemoveItemsFromCharacter: vi.fn(),
    RemoveItemRecordsFromCharacter: vi.fn(),
    GetItemDetail: vi.fn(),
    StartInventoryEditSession: vi.fn(),
    DiscardInventoryEditSession: vi.fn(),
}));

vi.mock('../lib/toast', () => ({ default: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }) }));
vi.mock('../state/favorites', () => ({ useFavorites: () => ({ isFav: () => false, toggle: vi.fn() }) }));

// jsdom has no layout: render every row.
vi.mock('@tanstack/react-virtual', () => ({
    useVirtualizer: (opts: { count: number }) => ({
        getVirtualItems: () => Array.from({ length: opts.count }, (_, index) => ({ index, start: 0, size: 40, key: index })),
        getTotalSize: () => opts.count * 40,
        measureElement: () => {},
    }),
}));

import * as App from '../../wailsjs/go/main/App';
import toast from '../lib/toast';
import { InventoryTab } from './InventoryTab';

const mocks = App as unknown as Record<string, ReturnType<typeof vi.fn>>;

const ARC = 0x400000be;
const RUNE = 0x40000b54;
const FLASK = 0x400003e9;

function owned(id: number, name: string, chestSync?: boolean) {
    return {
        id, baseId: id, name, category: 'Item', subCategory: 'tools', subGroup: 'Consumables',
        maxInventory: 99, maxStorage: 600, maxUpgrade: 0, currentUpgrade: 0,
        quantity: 1, handle: id, iconPath: '', flags: [] as string[], readOnly: false,
        recordMode: 'quantity_stack', gameMaxInventory: 99, gameMaxStorage: 600,
        gameMaxInventoryKnown: true, gameMaxStorageKnown: true,
        ...(chestSync === undefined ? {} : { chestSync }),
    };
}

const character = (arc: boolean, rune: boolean) => ({
    inventory: [owned(ARC, 'Rune Arc', arc), owned(FLASK, 'Flask of Crimson Tears')],
    storage: [owned(RUNE, 'Golden Rune [1]', rune)],
});

const onMutate = vi.fn();
const onChestSyncChange = vi.fn();

function show() {
    render(
        <InventoryTab
            charIndex={2}
            inventoryVersion={0}
            columnVisibility={{ id: true, category: true }}
            showFlaggedItems
            category="tools"
            setCategory={vi.fn()}
            onMutate={onMutate}
            onChestSyncChange={onChestSyncChange}
        />,
    );
}

beforeEach(() => {
    mocks.StartInventoryEditSession.mockResolvedValue({
        sessionID: 's', characterIndex: 2, inventoryItems: [], storageItems: [], dirty: false, validation: null,
    });
    mocks.DiscardInventoryEditSession.mockResolvedValue(undefined);
    mocks.SetChestSync.mockResolvedValue(undefined);
    mocks.GetCharacter.mockResolvedValue(character(true, false));
});

afterEach(() => vi.clearAllMocks());

const icon = (name: string) => screen.findByRole('button', { name: `Chest sync: ${name}` });

it('shows a switch only for items that have one', async () => {
    show();
    expect(await icon('Rune Arc')).toHaveAttribute('aria-pressed', 'true');
    expect(await icon('Golden Rune [1]')).toHaveAttribute('aria-pressed', 'false');
    expect(screen.queryByRole('button', { name: 'Chest sync: Flask of Crimson Tears' })).not.toBeInTheDocument();
});

it('toggles one item and keeps the open edit session', async () => {
    show();
    const button = await icon('Rune Arc');
    mocks.GetCharacter.mockResolvedValue(character(false, false));
    fireEvent.click(button);
    await waitFor(async () => expect(await icon('Rune Arc')).toHaveAttribute('aria-pressed', 'false'));
    expect(mocks.SetChestSync).toHaveBeenCalledWith(2, [ARC], false);
    expect(onChestSyncChange).toHaveBeenCalledTimes(1);
    expect(onMutate).not.toHaveBeenCalled();
});

it('the toolbar icon switches every listed item on, then off', async () => {
    show();
    const all = await screen.findByRole('button', { name: 'Chest sync for all listed items' });
    expect(all).toHaveAttribute('aria-pressed', 'false');
    expect(all).toHaveAttribute('title', expect.stringContaining('1 of 2'));

    mocks.GetCharacter.mockResolvedValue(character(true, true));
    fireEvent.click(all);
    await waitFor(() => expect(all).toHaveAttribute('aria-pressed', 'true'));
    expect([...mocks.SetChestSync.mock.calls[0][1]].sort()).toEqual([ARC, RUNE].sort());
    expect(mocks.SetChestSync.mock.calls[0][2]).toBe(true);

    fireEvent.change(screen.getByPlaceholderText('Search owned items...'), { target: { value: 'Rune Arc' } });
    await waitFor(() => expect(all).toHaveAttribute('title', expect.stringContaining('1 of 1')));
    fireEvent.click(all);
    await waitFor(() => expect(mocks.SetChestSync).toHaveBeenLastCalledWith(2, [ARC], false));
});

it('hides the toolbar icon when no listed item has a switch', async () => {
    show();
    await screen.findByRole('button', { name: 'Chest sync for all listed items' });
    fireEvent.change(screen.getByPlaceholderText('Search owned items...'), { target: { value: 'Flask' } });
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Chest sync for all listed items' })).not.toBeInTheDocument());
});

it('reports a failure and leaves the switch as it was', async () => {
    mocks.SetChestSync.mockRejectedValue('no free space');
    show();
    fireEvent.click(await icon('Golden Rune [1]'));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('Chest sync failed: no free space'));
    expect(await icon('Golden Rune [1]')).toHaveAttribute('aria-pressed', 'false');
    expect(onChestSyncChange).not.toHaveBeenCalled();
});
