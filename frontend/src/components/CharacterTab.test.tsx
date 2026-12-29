import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

// jsdom under an opaque origin may leave localStorage undefined; AccordionSection
// reads/writes it for expand persistence. Provide a minimal in-memory stub.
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

// Minimal character view model — just the fields CharacterTab reads during
// render, so the component gets past its `if (!char)` guard and mounts the
// Appearance Presets accordion.
const MOCK_CHAR = {
    name: 'Tarnished', class: 'Vagabond', gender: 0, level: 1,
    souls: 0, soulMemory: 0, clearCount: 0, memoryStones: 0, talismanSlots: 0,
    vigor: 10, mind: 10, endurance: 10, strength: 10,
    dexterity: 10, intelligence: 10, faith: 10, arcane: 10,
    classBaseStats: {},
};

vi.mock('../../wailsjs/go/main/App', () => ({
    GetCharacter: vi.fn(() => Promise.resolve(MOCK_CHAR)),
    SaveCharacter: vi.fn(),
    ListAppearancePresets: vi.fn(() => Promise.resolve([])),
    ApplyMirrorFavoriteToCharacter: vi.fn(),
    WriteSelectedToFavorites: vi.fn(),
    GetFavoritesStatus: vi.fn(() => Promise.resolve([])),
    RemoveFavoritePreset: vi.fn(),
    GetStartingClasses: vi.fn(() => Promise.resolve([])),
    SetCharacterGender: vi.fn(),
    ApplyPresetToCharacter: vi.fn(),
    GetCharacterAppearancePreset: vi.fn(() => Promise.resolve(null)),
    SetOwnedWeaponLevels: vi.fn(() => Promise.resolve(0)),
}));

vi.mock('../lib/toast', () => {
    const fn = vi.fn() as unknown as Record<string, unknown> & ((...args: unknown[]) => void);
    fn.success = vi.fn();
    fn.error = vi.fn();
    return { default: fn };
});

vi.mock('../state/safetyMode', () => ({
    useSafetyMode: () => ({ enabled: false, tier: 0, setEnabled: vi.fn() }),
}));

import * as App from '../../wailsjs/go/main/App';
import { CharacterTab } from './CharacterTab';

const mocks = App as unknown as Record<string, ReturnType<typeof vi.fn>>;

function renderTab() {
    return render(
        <CharacterTab
            charIndex={0}
            onMutate={vi.fn()}
            addSettings={{} as never}
            onAddSettingsChange={vi.fn()}
            infuseTypes={[]}
        />,
    );
}

// Open the Appearance Presets accordion so its children render.
async function openAppearance() {
    fireEvent.click(await screen.findByText('Appearance Presets'));
}

afterEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
});

describe('CharacterTab — Type B appearance enabled', () => {
    const PRESETS = [
        { name: 'Geralt of Rivia', image: '', bodyType: 'Type A' },
        { name: 'Ciri of Cintra', image: '', bodyType: 'Type B' },
    ];

    it('uses the same ring carousel after a save is loaded', async () => {
        mocks.ListAppearancePresets.mockResolvedValue(PRESETS);
        renderTab();
        await openAppearance();

        expect(await screen.findByTestId('appearance-carousel')).toBeInTheDocument();
        expect(screen.getByTestId('carousel-ring')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Show favorite appearance presets only'})).toBeInTheDocument();
    });

    it('applies a Type B preset (calls ApplyPresetToCharacter)', async () => {
        mocks.ListAppearancePresets.mockResolvedValue(PRESETS);
        mocks.ApplyPresetToCharacter.mockResolvedValue(undefined);
        renderTab();
        await openAppearance();

        // Both cards now share the same Apply title; the Type B card is second.
        const applyButtons = await screen.findAllByTitle('Apply appearance to current character');
        fireEvent.click(applyButtons[1]);

        await waitFor(() => expect(mocks.ApplyPresetToCharacter).toHaveBeenCalledWith(0, 'Ciri of Cintra'));
    });

    it('applies a Type A preset normally', async () => {
        mocks.ListAppearancePresets.mockResolvedValue(PRESETS);
        mocks.ApplyPresetToCharacter.mockResolvedValue(undefined);
        renderTab();
        await openAppearance();

        const applyButtons = await screen.findAllByTitle('Apply appearance to current character');
        fireEvent.click(applyButtons[0]);

        await waitFor(() => expect(mocks.ApplyPresetToCharacter).toHaveBeenCalledWith(0, 'Geralt of Rivia'));
    });

    it('adds a Type B preset to Mirror (calls WriteSelectedToFavorites)', async () => {
        mocks.ListAppearancePresets.mockResolvedValue(PRESETS);
        mocks.WriteSelectedToFavorites.mockResolvedValue(1);
        // A free Mirror slot so the Add button is enabled.
        mocks.GetFavoritesStatus.mockResolvedValue([{ index: 0, active: false, safe: true, name: '' }]);
        renderTab();
        await openAppearance();

        await waitFor(() => expect(screen.getAllByRole('button', {name: 'Add'})).toHaveLength(2));
        const addButtons = screen.getAllByRole('button', {name: 'Add'});
        fireEvent.click(addButtons[1]); // Ciri (Type B)

        await waitFor(() => expect(mocks.WriteSelectedToFavorites).toHaveBeenCalledWith(0, ['Ciri of Cintra']));
        await waitFor(() => expect(screen.getAllByRole('button', {name: 'Add'})).toHaveLength(2));
    });
});

describe('CharacterTab — Body Type switch', () => {
    function bodyTypeSelect() {
        return screen.getByRole('option', { name: 'Type B (Female)' }).closest('select') as HTMLSelectElement;
    }

    it('switches to Type B (calls SetCharacterGender)', async () => {
        // Start on Type A so selecting Type B is an actual value change.
        mocks.GetCharacter.mockResolvedValue({ ...MOCK_CHAR, gender: 1 });
        mocks.SetCharacterGender.mockResolvedValue(undefined);
        renderTab();

        fireEvent.click(await screen.findByText('Profile'));
        fireEvent.change(bodyTypeSelect(), { target: { value: '0' } });

        await waitFor(() => expect(mocks.SetCharacterGender).toHaveBeenCalledWith(0, 0));
    });

    it('switches to Type A (male) normally', async () => {
        // Start on Type B so selecting Type A is an actual value change.
        mocks.GetCharacter.mockResolvedValue({ ...MOCK_CHAR, gender: 0 });
        mocks.SetCharacterGender.mockResolvedValue(undefined);
        renderTab();

        fireEvent.click(await screen.findByText('Profile'));
        fireEvent.change(bodyTypeSelect(), { target: { value: '1' } });

        await waitFor(() => expect(mocks.SetCharacterGender).toHaveBeenCalledWith(0, 1));
    });
});

describe('CharacterTab — Mirror Favorites labels after reload', () => {
    it('labels a named slot with the preset name and an unnamed active slot as "In-game favorite" (never "N/A"), with no thumbnail when unmatched', async () => {
        // clearAllMocks keeps implementations, so reset the preset list a sibling
        // test may have populated — otherwise its card duplicates the slot label.
        mocks.ListAppearancePresets.mockResolvedValue([]);
        // After a save reload favSlotNames is empty (name ''), so slot 2 has no
        // session name; slot 5 was written this session and keeps its name.
        // Neither carries an image → the backend did not recognise them.
        mocks.GetFavoritesStatus.mockResolvedValue([
            { index: 2, active: true, safe: true, name: '', image: '' },
            { index: 5, active: true, safe: true, name: 'Geralt of Rivia, the Witcher', image: '' },
        ]);
        renderTab();
        await openAppearance();

        // Unnamed active slot → honest fallback label, not "N/A".
        expect(await screen.findByText('In-game favorite')).toBeTruthy();
        expect(screen.queryByText('N/A')).toBeNull();

        // Named slot keeps the real preset name (first segment before comma).
        expect(screen.getByText('Geralt of Rivia')).toBeTruthy();

        // Unmatched entries (empty image) render no thumbnail.
        expect(screen.queryByRole('img')).toBeNull();
    });

    it('renders the canonical name and thumbnail for an exact Mirror match after reload (no session name)', async () => {
        mocks.ListAppearancePresets.mockResolvedValue([]);
        // Reloaded save: favSlotNames empty, but the backend matched the entry and
        // filled canonical name + image directly from GetFavoritesStatus.
        mocks.GetFavoritesStatus.mockResolvedValue([
            { index: 3, active: true, safe: true, name: 'Casca, Berserk’s Band of the Falcon Commander', image: 'casca.jpg' },
        ]);
        renderTab();
        await openAppearance();

        expect(await screen.findByText('Casca')).toBeTruthy();
        const thumb = screen.getByRole('img');
        expect(thumb.getAttribute('src')).toBe('presets/casca.jpg');
    });
});

describe('CharacterTab — matched appearance refresh after apply', () => {
    it('re-queries GetCharacterAppearancePreset after a successful direct Apply', async () => {
        mocks.ListAppearancePresets.mockResolvedValue([
            { name: 'Geralt of Rivia', image: '', bodyType: 'Type A' },
        ]);
        mocks.ApplyPresetToCharacter.mockResolvedValue(undefined);
        renderTab();
        await openAppearance();

        await waitFor(() => expect(mocks.GetCharacterAppearancePreset).toHaveBeenCalled());
        const before = mocks.GetCharacterAppearancePreset.mock.calls.length;

        const applyButtons = await screen.findAllByTitle('Apply appearance to current character');
        fireEvent.click(applyButtons[0]);

        await waitFor(() => expect(mocks.ApplyPresetToCharacter).toHaveBeenCalled());
        await waitFor(() =>
            expect(mocks.GetCharacterAppearancePreset.mock.calls.length).toBeGreaterThan(before),
        );
    });

    it('re-queries GetCharacterAppearancePreset after a successful Apply from Mirror', async () => {
        mocks.ListAppearancePresets.mockResolvedValue([]);
        mocks.GetFavoritesStatus.mockResolvedValue([
            { index: 0, active: true, safe: true, name: 'Geralt of Rivia', image: '' },
        ]);
        mocks.ApplyMirrorFavoriteToCharacter.mockResolvedValue(undefined);
        renderTab();
        await openAppearance();

        await waitFor(() => expect(mocks.GetCharacterAppearancePreset).toHaveBeenCalled());
        const before = mocks.GetCharacterAppearancePreset.mock.calls.length;

        const applyBtn = await screen.findByTitle('Apply this preset to character');
        fireEvent.click(applyBtn);

        await waitFor(() => expect(mocks.ApplyMirrorFavoriteToCharacter).toHaveBeenCalled());
        await waitFor(() =>
            expect(mocks.GetCharacterAppearancePreset.mock.calls.length).toBeGreaterThan(before),
        );
    });
});

describe('CharacterTab — matched appearance card', () => {
    it('renders the thumbnail and canonical name when the character exactly matches a Type B preset', async () => {
        mocks.GetCharacterAppearancePreset.mockResolvedValue({
            name: 'Casca, Berserk’s Band of the Falcon Commander', image: 'casca.jpg', bodyType: 'Type B',
        });
        renderTab();

        // The matched card lives inside the Profile accordion.
        fireEvent.click(await screen.findByText('Profile'));

        expect(await screen.findByText('Matched appearance')).toBeTruthy();
        expect(screen.getByText('Casca, Berserk’s Band of the Falcon Commander')).toBeTruthy();
        const thumb = screen.getByAltText('Casca, Berserk’s Band of the Falcon Commander');
        expect(thumb.getAttribute('src')).toBe('presets/casca.jpg');
    });
});

describe('CharacterTab — Set owned weapon levels', () => {
    const ADD_SETTINGS = {
        upgrade25: 25, upgrade10: 10, infuseOffset: 0, upgradeAsh: 0,
        talismansHighestOnly: false, includeAshenCapital: false,
    } as never;

    function renderWithSettings(onMutate = vi.fn()) {
        return render(
            <CharacterTab
                charIndex={2}
                onMutate={onMutate}
                addSettings={ADD_SETTINGS}
                onAddSettingsChange={vi.fn()}
                infuseTypes={[]}
            />,
        );
    }

    async function openAddSettings() {
        fireEvent.click(await screen.findByText('Add Settings'));
    }

    it('uses a checkbox with a live level tooltip and keeps Apply Changes disabled until selected', async () => {
        renderWithSettings();
        await openAddSettings();

        const apply = screen.getByRole('button', {name: 'Apply Changes'});
        expect(apply).toBeDisabled();
        expect(mocks.SetOwnedWeaponLevels).not.toHaveBeenCalled();
        expect(screen.getByTitle('Standard +25 · Special +10 · Inventory and Storage')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('checkbox', {name: 'Set all weapons levels'}));
        expect(apply).toBeEnabled();
    });

    it('applies selected weapon levels through Apply Changes and refreshes on success', async () => {
        mocks.SetOwnedWeaponLevels.mockResolvedValue(7);
        const onMutate = vi.fn();
        renderWithSettings(onMutate);
        await openAddSettings();

        fireEvent.click(screen.getByRole('checkbox', {name: 'Set all weapons levels'}));
        fireEvent.click(screen.getByRole('button', {name: 'Apply Changes'}));

        await waitFor(() =>
            expect(mocks.SetOwnedWeaponLevels).toHaveBeenCalledWith(2, 25, 10),
        );
        await waitFor(() => expect(onMutate).toHaveBeenCalled());
    });
});

describe('CharacterTab — Save Add Settings', () => {
    const settings = {
        upgrade25: 12, upgrade10: 4, infuseOffset: 0, upgradeAsh: 7,
        talismansHighestOnly: false, includeAshenCapital: false,
    } as never;

    async function renderSettings(saved: boolean, onSave = vi.fn()) {
        render(<CharacterTab charIndex={0} onMutate={vi.fn()} addSettings={settings} onAddSettingsChange={vi.fn()}
            addSettingsSaved={saved} onAddSettingsSave={onSave} infuseTypes={[]} />);
        const title = await screen.findByText('Add Settings');
        if (!screen.queryByText('Talismans: highest only')) fireEvent.click(title);
        return onSave;
    }

    it('saves the settings of this character', async () => {
        const onSave = await renderSettings(false);
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(onSave).toHaveBeenCalledTimes(1);
    });

    it('shows that nothing is left to save', async () => {
        await renderSettings(true);
        expect(screen.getByRole('button', {name: 'Saved'})).toBeDisabled();
    });
});

describe('CharacterTab — staged edits', () => {
    function tab(props: { refreshKey?: number; saveLoadKey?: number } = {}) {
        return (
            <CharacterTab charIndex={0} onMutate={vi.fn()} addSettings={{} as never}
                onAddSettingsChange={vi.fn()} infuseTypes={[]} {...props} />
        );
    }
    const nameInput = () => screen.getByDisplayValue(/Tarnished|Edited|Other/) as HTMLInputElement;
    async function editName() {
        fireEvent.click(await screen.findByText('Profile'));
        fireEvent.change(nameInput(), { target: { value: 'Edited' } });
    }

    it('drops the form of the previous save when a new save is loaded', async () => {
        mocks.GetCharacter.mockResolvedValue(MOCK_CHAR);
        const { rerender } = render(tab({ saveLoadKey: 1 }));
        await editName();

        mocks.GetCharacter.mockResolvedValue({ ...MOCK_CHAR, name: 'Other' });
        rerender(tab({ saveLoadKey: 2 }));

        await waitFor(() => expect(screen.getByDisplayValue('Other')).toBeInTheDocument());
        expect(screen.getByRole('button', { name: 'Apply Changes' })).toBeDisabled();
    });

    it('keeps staged edits on an ordinary refresh and applies only them over the current character', async () => {
        mocks.GetCharacter.mockResolvedValue({ ...MOCK_CHAR, level: 9, memoryStones: 0, inventory: [] });
        mocks.SaveCharacter.mockResolvedValue(undefined);
        const { rerender } = render(tab({ refreshKey: 1 }));
        await editName();

        // Another tab changed the character in the meantime.
        const current = { ...MOCK_CHAR, level: 9, memoryStones: 3, inventory: [{ handle: 7, quantity: 4 }] };
        mocks.GetCharacter.mockResolvedValue(current);
        rerender(tab({ refreshKey: 2 }));
        expect(nameInput().value).toBe('Edited');
        fireEvent.click(screen.getByRole('button', { name: 'Apply Changes' }));

        await waitFor(() => expect(mocks.SaveCharacter).toHaveBeenCalledTimes(1));
        const saved = mocks.SaveCharacter.mock.calls[0][1];
        expect(saved.name).toBe('Edited');
        expect(saved.memoryStones).toBe(3);
        expect(saved.inventory).toEqual([expect.objectContaining({ handle: 7, quantity: 4 })]);
        // No attribute was edited, so the stored level is not recomputed.
        expect(saved.level).toBe(9);
    });
});
