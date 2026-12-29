import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';

// AccordionSection keeps its state in localStorage, which jsdom may not provide.
vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {}, removeItem: () => {} });

const CHAR = {
    name: 'Tarnished', class: 'Vagabond', gender: 0, level: 1,
    souls: 0, soulMemory: 0, clearCount: 0, memoryStones: 0, talismanSlots: 0,
    vigor: 10, mind: 10, endurance: 10, strength: 10,
    dexterity: 10, intelligence: 10, faith: 10, arcane: 10,
    classBaseStats: {},
};

vi.mock('../../wailsjs/go/main/App', () => ({
    GetCharacter: vi.fn(() => Promise.resolve(CHAR)),
    SaveCharacter: vi.fn(),
    ListAppearancePresets: vi.fn(() => Promise.resolve([])),
    GetFavoritesStatus: vi.fn(() => Promise.resolve([])),
    GetStartingClasses: vi.fn(() => Promise.resolve([])),
    GetCharacterAppearancePreset: vi.fn(() => Promise.resolve(null)),
    SetOwnedWeaponLevels: vi.fn(),
}));

vi.mock('../lib/toast', () => ({ default: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }) }));
vi.mock('../state/safetyMode', () => ({ useSafetyMode: () => ({ enabled: false, tier: 0, setEnabled: vi.fn() }) }));

import * as App from '../../wailsjs/go/main/App';
import toast from '../lib/toast';
import { CharacterTab } from './CharacterTab';

const setLevels = App.SetOwnedWeaponLevels as unknown as ReturnType<typeof vi.fn>;
const settings = {
    upgrade25: 12, upgrade10: 4, infuseOffset: 0, upgradeAsh: 7, talismansHighestOnly: false, includeAshenCapital: false,
};

async function show(saved: boolean) {
    const onMutate = vi.fn();
    const onSave = vi.fn();
    render(<CharacterTab charIndex={2} onMutate={onMutate} addSettings={settings} onAddSettingsChange={vi.fn()}
        addSettingsSaved={saved} onAddSettingsSave={onSave} infuseTypes={[]} />);
    const title = await screen.findByText('Add Settings');
    if (!screen.queryByText('Set all weapons levels')) fireEvent.click(title);
    return { onMutate, onSave };
}

const box = () => screen.getByRole('checkbox', { name: 'Set all weapons levels' });

beforeEach(() => { vi.clearAllMocks(); setLevels.mockResolvedValue(3); });

it('Save applies the ticked weapon levels, also when the settings are already saved', async () => {
    const { onMutate, onSave } = await show(true);
    expect(screen.getByRole('button', { name: 'Saved' })).toBeDisabled();
    fireEvent.click(box());
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(setLevels).toHaveBeenCalledWith(2, 12, 4));
    await waitFor(() => expect(onMutate).toHaveBeenCalledTimes(1));
    expect(onSave).toHaveBeenCalledTimes(1);
    expect(box()).not.toBeChecked();
});

it('Save changes no weapon while the box is not ticked', async () => {
    const { onMutate, onSave } = await show(false);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(onSave).toHaveBeenCalledTimes(1);
    expect(setLevels).not.toHaveBeenCalled();
    expect(onMutate).not.toHaveBeenCalled();
});

it('a failure is reported and the box stays ticked', async () => {
    setLevels.mockRejectedValue('close the inventory edit session');
    const { onMutate } = await show(false);
    fireEvent.click(box());
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('Set all weapons levels failed: close the inventory edit session'));
    expect(box()).toBeChecked();
    expect(onMutate).not.toHaveBeenCalled();
});
