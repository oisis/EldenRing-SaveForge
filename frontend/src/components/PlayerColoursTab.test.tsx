import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../../wailsjs/go/main/App', () => ({
    GetSummonColour: vi.fn(),
    GetSummonColourPalette: vi.fn(),
    SetSummonColour: vi.fn(),
    GetPlayerColour: vi.fn(),
    GetPlayerColourPalette: vi.fn(),
    SetPlayerColour: vi.fn(),
}));

vi.mock('../lib/toast', () => ({
    default: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }),
}));

import {
    GetPlayerColour, GetPlayerColourPalette, GetSummonColour, GetSummonColourPalette,
    SetPlayerColour, SetSummonColour,
} from '../../wailsjs/go/main/App';
import toast from '../lib/toast';
import { PlayerColoursTab } from './PlayerColoursTab';

const getSummon = vi.mocked(GetSummonColour);
const getSummonPalette = vi.mocked(GetSummonColourPalette);
const setSummon = vi.mocked(SetSummonColour);
const getColour = vi.mocked(GetPlayerColour);
const getPalette = vi.mocked(GetPlayerColourPalette);
const setColour = vi.mocked(SetPlayerColour);

const green = { id: 'green', label: 'Green', edge: [80, 210, 90], front: [78, 0, 72] };
const paletteOf = (id: string, label: string) =>
    [{ id, label: `${label} (default)`, edge: [1, 2, 3], front: [0, 0, 0] }, green];
const palettes: Record<string, ReturnType<typeof paletteOf>> = {
    invaders: paletteOf('red', 'Red'),
    hunters: paletteOf('blue', 'Blue'),
};

function deferred<T>() {
    let resolve!: (value: T) => void;
    const promise = new Promise<T>(r => { resolve = r; });
    return { promise, resolve };
}

const radio = (name: string) => screen.getByRole('radio', { name }) as HTMLInputElement;
const swatch = (label: string) => screen.getByRole('button', { name: new RegExp(`^${label}`) });
const swatches = () => screen.queryAllByRole('button').filter(b => b.hasAttribute('aria-pressed'));
const applyButton = () => screen.getByRole('button', { name: 'Apply' }) as HTMLButtonElement;

async function renderLoaded() {
    const view = render(<PlayerColoursTab platform="PS4" />);
    await screen.findByRole('button', { name: 'Apply' });
    return view;
}

async function switchTo(name: string) {
    await act(async () => { fireEvent.click(radio(name)); });
}

beforeEach(() => {
    vi.resetAllMocks();
    getSummonPalette.mockResolvedValue(paletteOf('orange', 'Orange'));
    getSummon.mockResolvedValue('orange');
    setSummon.mockResolvedValue(undefined);
    getPalette.mockImplementation(async role => palettes[role]);
    getColour.mockImplementation(async role => palettes[role][0].id);
    setColour.mockResolvedValue(undefined);
});

describe('PlayerColoursTab', () => {
    it('starts with cooperators, read through the summon bindings', async () => {
        await renderLoaded();
        expect(screen.getByRole('radiogroup')).toBeTruthy();
        expect(radio('Cooperators').checked).toBe(true);
        expect(screen.getByRole('heading', { name: 'Cooperator colour' })).toBeTruthy();
        expect(screen.getByText('Sets the glow of players you summon.')).toBeTruthy();
        expect(screen.queryByText(/stay red/)).toBeNull();
        expect(swatches()).toHaveLength(2);
        expect(getPalette).not.toHaveBeenCalled();
        expect(getColour).not.toHaveBeenCalled();
    });

    it.each([
        ['Invaders', 'invaders', 'Invader colour', 'Sets the glow of invaders, recusants and duelists from red signs.', 'Red', 'red'],
        ['Hunters', 'hunters', 'Hunter colour', 'Sets the glow of Hunters who come to help you.', 'Blue', 'blue'],
    ])('reads and writes the %s colour through the role bindings', async (name, role, title, text, label, def) => {
        await renderLoaded();
        await switchTo(name);

        expect(screen.getByRole('heading', { name: title })).toBeTruthy();
        expect(screen.getByText(text)).toBeTruthy();
        expect(getColour).toHaveBeenCalledWith(role);
        expect(getPalette).toHaveBeenCalledWith(role);
        expect(swatch(label).textContent).toBe(`${label}Default · In this save`);

        fireEvent.click(swatch('Green'));
        const reset = screen.getByRole('button', { name: `Reset to ${def}` });
        fireEvent.click(reset);
        expect(applyButton().disabled).toBe(true);

        fireEvent.click(swatch('Green'));
        getColour.mockResolvedValue('green');
        await act(async () => { fireEvent.click(applyButton()); });

        expect(setColour).toHaveBeenCalledWith(role, 'green');
        expect(setSummon).not.toHaveBeenCalled();
        expect(swatch('Green').textContent).toContain('In this save');
        expect(toast.success).toHaveBeenCalledWith(
            `${title} applied. Use Save As, then load a character, exit to the main menu and load again.`);
    });

    it('drops unsaved changes and the custom note when the role changes', async () => {
        getSummon.mockResolvedValue('custom');
        await renderLoaded();
        fireEvent.click(swatch('Green'));
        expect(screen.getByText('Unsaved changes')).toBeTruthy();

        await switchTo('Invaders');
        expect(screen.queryByText('Unsaved changes')).toBeNull();
        expect(screen.queryByText(/custom colour/i)).toBeNull();
        expect(swatch('Green').getAttribute('aria-pressed')).toBe('false');
        expect(applyButton().disabled).toBe(true);
        expect(setSummon).not.toHaveBeenCalled();
        expect(setColour).not.toHaveBeenCalled();
    });

    it('drops a late read of a role that is no longer selected', async () => {
        const stale = deferred<string>();
        getColour.mockReturnValueOnce(stale.promise);
        await renderLoaded();
        await switchTo('Invaders');
        expect(screen.getByText('Loading regulation data...')).toBeTruthy();
        expect(radio('Hunters').matches(':disabled')).toBe(false);

        await switchTo('Hunters');
        await act(async () => stale.resolve('green'));

        expect(screen.getByRole('heading', { name: 'Hunter colour' })).toBeTruthy();
        expect(swatch('Blue').getAttribute('aria-pressed')).toBe('true');
    });

    it('keeps the switch usable when a role fails to load', async () => {
        getColour.mockRejectedValueOnce('no row 60');
        await renderLoaded();
        await switchTo('Invaders');
        expect(screen.getByText('no row 60')).toBeTruthy();
        expect(screen.queryAllByRole('button')).toHaveLength(0);

        await switchTo('Cooperators');
        expect(screen.queryByText('no row 60')).toBeNull();
        expect(swatch('Orange')).toBeTruthy();
    });

    it('locks the switch while a write runs', async () => {
        await renderLoaded();
        const pending = deferred<void>();
        setSummon.mockReturnValue(pending.promise);
        fireEvent.click(swatch('Green'));
        fireEvent.click(applyButton());
        expect(radio('Invaders').matches(':disabled')).toBe(true);

        await act(async () => pending.resolve());
        expect(radio('Invaders').matches(':disabled')).toBe(false);
    });

    it('moves between roles with the arrow keys and keeps the focus', async () => {
        const user = userEvent.setup();
        await renderLoaded();
        radio('Cooperators').focus();

        await user.keyboard('{ArrowRight}');
        expect(radio('Invaders').checked).toBe(true);
        expect(document.activeElement).toBe(radio('Invaders'));

        await user.keyboard('{ArrowRight}');
        expect(radio('Hunters').checked).toBe(true);
        expect(document.activeElement).toBe(radio('Hunters'));
    });

    it('offers every role for a PC save and says that the colours do not work there', async () => {
        render(<PlayerColoursTab platform="PC" />);
        await screen.findByRole('button', { name: 'Apply' });
        expect(screen.getAllByRole('radio')).toHaveLength(4);

        await switchTo('Hunters');
        expect(screen.getByText('Note: these settings work on PS4/PS5 only. You can change them in a PC save, but they will not work on PC.')).toBeTruthy();
        fireEvent.click(swatch('Green'));
        await act(async () => { fireEvent.click(applyButton()); });
        expect(setColour).toHaveBeenCalledWith('hunters', 'green');
    });

    it.each([
        [null, 'Load a save file first'],
    ])('shows no role switch for platform %s and does not read the save', async (platform, text) => {
        await act(async () => { render(<PlayerColoursTab platform={platform} />); });
        expect(screen.getByText(text)).toBeTruthy();
        expect(screen.queryByRole('radio')).toBeNull();
        expect(screen.queryAllByRole('button')).toHaveLength(0);
        expect(getSummon).not.toHaveBeenCalled();
        expect(getColour).not.toHaveBeenCalled();
    });

    it('shows no toast when unmounted during a pending write', async () => {
        const view = await renderLoaded();
        await switchTo('Hunters');
        const pending = deferred<void>();
        setColour.mockReturnValue(pending.promise);
        fireEvent.click(swatch('Green'));
        fireEvent.click(applyButton());
        view.unmount();
        await act(async () => pending.resolve());
        await waitFor(() => expect(toast.success).not.toHaveBeenCalled());
        expect(toast.error).not.toHaveBeenCalled();
    });
});

describe('PlayerColoursTab, your character', () => {
    const none = { id: 'none', label: 'No glow (default)', edge: [214, 216, 222], front: [0, 0, 0] };
    const glowLayers = () => document.querySelectorAll('svg g[opacity]');

    it('reads and writes the own role, with no glow as the default', async () => {
        getPalette.mockResolvedValue([none, green]);
        getColour.mockResolvedValue('none');
        await renderLoaded();
        await switchTo('Your character');

        expect(getPalette).toHaveBeenCalledWith('own');
        expect(getColour).toHaveBeenCalledWith('own');
        expect(screen.getByRole('heading', { name: 'Your character' })).toBeTruthy();
        expect(screen.getByText('Sets the glow of your own character on your screen.')).toBeTruthy();
        expect(swatch('No glow').textContent).toBe('No glowDefault · In this save');
        expect(glowLayers()).toHaveLength(0);

        const reset = () => screen.getByRole('button', { name: 'Reset to no glow' }) as HTMLButtonElement;
        expect(reset().disabled).toBe(true);
        fireEvent.click(swatch('Green'));
        expect(glowLayers()).toHaveLength(2);
        fireEvent.click(reset());
        expect(glowLayers()).toHaveLength(0);
        expect(applyButton().disabled).toBe(true);

        fireEvent.click(swatch('Green'));
        getColour.mockResolvedValue('green');
        await act(async () => { fireEvent.click(applyButton()); });

        expect(setColour).toHaveBeenCalledWith('own', 'green');
        expect(toast.success).toHaveBeenCalledWith(
            'Character colour applied. Use Save As, then load a character, exit to the main menu and load again.');
    });
});
