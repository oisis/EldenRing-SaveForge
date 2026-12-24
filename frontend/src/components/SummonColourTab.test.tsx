import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../../wailsjs/go/main/App', () => ({
    GetSummonColour: vi.fn(),
    GetSummonColourPalette: vi.fn(),
    SetSummonColour: vi.fn(),
}));

vi.mock('../lib/toast', () => ({
    default: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }),
}));

// PvPTab wiring only: its other sub-tabs are stubbed.
vi.mock('./NetworkTab', () => ({ NetworkTab: () => <div>network-stub</div> }));
vi.mock('./PresetsTab', () => ({ PresetsTab: () => <div>presets-stub</div> }));
vi.mock('./SuperMerchantTab', () => ({ SuperMerchantTab: () => <div>merchant-stub</div> }));

import { GetSummonColour, GetSummonColourPalette, SetSummonColour } from '../../wailsjs/go/main/App';
import toast from '../lib/toast';
import { PvPTab } from './PvPTab';
import { SummonColourTab } from './SummonColourTab';

const getColour = vi.mocked(GetSummonColour);
const getPalette = vi.mocked(GetSummonColourPalette);
const setColour = vi.mocked(SetSummonColour);

const palette = [
    { id: 'orange', label: 'Orange (default)', edge: [200, 120, 80], front: [0, 65, 95] },
    { id: 'green', label: 'Green', edge: [80, 210, 90], front: [78, 0, 72] },
    { id: 'grey', label: 'Grey', edge: [170, 170, 170], front: [0, 0, 0] },
    { id: 'turquoise', label: 'Turquoise', edge: [0, 190, 200], front: [120, 6, 0] },
    { id: 'pink', label: 'Pink', edge: [255, 110, 210], front: [0, 87, 27] },
    { id: 'yellow', label: 'Yellow', edge: [235, 215, 60], front: [0, 12, 105] },
];

function deferred<T>() {
    let resolve!: (value: T) => void;
    const promise = new Promise<T>(r => { resolve = r; });
    return { promise, resolve };
}

const swatch = (label: string) => screen.getByRole('button', { name: new RegExp(`^${label}`) });
const applyButton = () => screen.getByRole('button', { name: 'Apply' }) as HTMLButtonElement;
const resetButton = () => screen.getByRole('button', { name: 'Reset to orange' }) as HTMLButtonElement;
const swatches = () => screen.queryAllByRole('button').filter(b => b.hasAttribute('aria-pressed'));
const pressed = () => swatches().filter(b => b.getAttribute('aria-pressed') === 'true');

async function renderLoaded(current = 'orange') {
    getColour.mockResolvedValue(current);
    const view = render(<SummonColourTab platform="PS4" />);
    await screen.findByText('Cooperator colour');
    return view;
}

beforeEach(() => {
    vi.resetAllMocks();
    getPalette.mockResolvedValue(palette);
    getColour.mockResolvedValue('orange');
    setColour.mockResolvedValue(undefined);
});

describe('SummonColourTab', () => {
    it('renders the backend palette and marks the default and the saved colour', async () => {
        await renderLoaded('green');

        expect(swatches()).toHaveLength(6);
        expect(swatches().map(b => b.textContent)).toEqual([
            'OrangeDefault', 'GreenIn this save', 'Grey', 'Turquoise', 'Pink', 'Yellow',
        ]);
        expect(screen.queryByText(/\(default\)/)).toBeNull();
        expect(pressed()).toEqual([swatch('Green')]);
        expect((swatch('Pink').querySelector('span') as HTMLElement).style.background).toBe('rgb(255, 110, 210)');
        expect(screen.queryByText(/custom colour/i)).toBeNull();
    });

    it('joins both notes when the save holds the default colour', async () => {
        await renderLoaded('orange');
        expect(swatch('Orange').textContent).toBe('OrangeDefault · In this save');
    });

    it('shows the ban-risk notice and the activation steps', async () => {
        await renderLoaded();
        expect(screen.getByText('Ban risk')).toBeTruthy();
        expect(screen.getAllByRole('listitem')).toHaveLength(5);
        expect(screen.getByText('Load any character again. The new colour is now active.')).toBeTruthy();
    });

    it('enables Apply only for a colour that differs from the saved one', async () => {
        await renderLoaded('orange');
        expect(applyButton().disabled).toBe(true);
        expect(screen.queryByText('Unsaved changes')).toBeNull();

        fireEvent.click(swatch('Pink'));
        expect(applyButton().disabled).toBe(false);
        expect(screen.getByText('Unsaved changes')).toBeTruthy();
        expect(pressed()).toEqual([swatch('Pink')]);
        // The saved mark stays until the write happens.
        expect(swatch('Orange').textContent).toContain('In this save');

        fireEvent.click(swatch('Orange'));
        expect(applyButton().disabled).toBe(true);
        expect(screen.queryByText('Unsaved changes')).toBeNull();
        expect(setColour).not.toHaveBeenCalled();
    });

    it('applies once, re-reads the save and clears the unsaved state', async () => {
        await renderLoaded('orange');
        const pending = deferred<void>();
        setColour.mockReturnValue(pending.promise);
        getColour.mockResolvedValue('pink');

        fireEvent.click(swatch('Pink'));
        fireEvent.click(applyButton());
        // Everything is locked while the write runs.
        expect(applyButton().disabled).toBe(true);
        expect(resetButton().disabled).toBe(true);
        expect(swatches().every(b => (b as HTMLButtonElement).disabled)).toBe(true);
        fireEvent.click(applyButton());
        await act(async () => pending.resolve());

        expect(setColour).toHaveBeenCalledTimes(1);
        expect(setColour).toHaveBeenCalledWith('pink');
        expect(getColour).toHaveBeenCalledTimes(2);
        expect(swatch('Pink').textContent).toContain('In this save');
        expect(swatch('Orange').textContent).not.toContain('In this save');
        expect(screen.queryByText('Unsaved changes')).toBeNull();
        expect(applyButton().disabled).toBe(true);
        expect(swatch('Green')).toHaveProperty('disabled', false);
        expect(toast.success).toHaveBeenCalledTimes(1);
        expect(toast.error).not.toHaveBeenCalled();
    });

    it('keeps the selection and shows a toast when the backend rejects the write', async () => {
        await renderLoaded('orange');
        setColour.mockRejectedValue('patch summon colour: boom');

        fireEvent.click(swatch('Grey'));
        fireEvent.click(applyButton());

        await waitFor(() => expect(toast.error).toHaveBeenCalledWith('patch summon colour: boom'));
        expect(pressed()).toEqual([swatch('Grey')]);
        expect(swatch('Orange').textContent).toContain('In this save');
        expect(screen.getByText('Unsaved changes')).toBeTruthy();
        await waitFor(() => expect(applyButton().disabled).toBe(false));
        expect(toast.success).not.toHaveBeenCalled();
    });

    it('only selects orange on reset, and writes it on Apply', async () => {
        await renderLoaded('yellow');
        expect(resetButton().disabled).toBe(false);

        fireEvent.click(resetButton());
        expect(pressed()).toEqual([swatch('Orange')]);
        expect(resetButton().disabled).toBe(true);
        expect(screen.getByText('Unsaved changes')).toBeTruthy();
        expect(setColour).not.toHaveBeenCalled();

        getColour.mockResolvedValue('orange');
        fireEvent.click(applyButton());
        await waitFor(() => expect(setColour).toHaveBeenCalledWith('orange'));
        await waitFor(() => expect(screen.queryByText('Unsaved changes')).toBeNull());
    });

    it('presses nothing for a custom colour and says so', async () => {
        await renderLoaded('custom');
        expect(screen.getByText('This save holds a custom colour that is not in this list.')).toBeTruthy();
        expect(pressed()).toHaveLength(0);
        expect(applyButton().disabled).toBe(true);
        expect(screen.queryByText('Unsaved changes')).toBeNull();
        expect(screen.queryByText(/In this save/)).toBeNull();

        fireEvent.click(swatch('Green'));
        expect(applyButton().disabled).toBe(false);
    });

    it('works for a PC save and says that the colour does not work there', async () => {
        render(<SummonColourTab platform="PC" />);
        await screen.findByText('Cooperator colour');
        expect(screen.getByText('Note: these settings work on PS4/PS5 only. You can change them in a PC save, but they will not work on PC.')).toBeTruthy();

        fireEvent.click(swatch('Green'));
        await act(async () => { fireEvent.click(applyButton()); });
        expect(setColour).toHaveBeenCalledWith('green');
    });

    it.each([
        [null, 'Load a save file first'],
    ])('offers nothing for platform %s and does not read the save', async (platform, text) => {
        await act(async () => { render(<SummonColourTab platform={platform} />); });
        expect(screen.getByText(text)).toBeTruthy();
        expect(screen.queryAllByRole('button')).toHaveLength(0);
        expect(getColour).not.toHaveBeenCalled();
        expect(getPalette).not.toHaveBeenCalled();
    });

    it('shows the read error and no Apply', async () => {
        getColour.mockRejectedValue('unsupported regulation: no row 61');
        render(<SummonColourTab platform="PS4" />);
        expect(await screen.findByText('unsupported regulation: no row 61')).toBeTruthy();
        expect(screen.queryAllByRole('button')).toHaveLength(0);
    });

    it('drops a late read that belongs to an earlier save', async () => {
        const stale = deferred<string>();
        getColour.mockReturnValueOnce(stale.promise).mockResolvedValue('grey');
        const view = render(<SummonColourTab platform="PS4" />);
        expect(screen.getByText('Loading regulation data...')).toBeTruthy();

        view.rerender(<SummonColourTab platform={null} />);
        view.rerender(<SummonColourTab platform="PS4" />);
        await screen.findByText('Cooperator colour');
        await act(async () => stale.resolve('green'));

        expect(pressed()).toEqual([swatch('Grey')]);
    });

    it('stays quiet when unmounted during a pending read', async () => {
        const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {});
        const pending = deferred<string>();
        getColour.mockReturnValue(pending.promise);
        const view = render(<SummonColourTab platform="PS4" />);
        view.unmount();
        await act(async () => pending.resolve('green'));
        expect(consoleError).not.toHaveBeenCalled();
        expect(document.body.textContent).toBe('');
        consoleError.mockRestore();
    });

    it('shows no toast when unmounted during a pending write', async () => {
        const view = await renderLoaded('orange');
        const pending = deferred<void>();
        setColour.mockReturnValue(pending.promise);
        fireEvent.click(swatch('Green'));
        fireEvent.click(applyButton());
        view.unmount();
        await act(async () => pending.resolve());
        expect(toast.success).not.toHaveBeenCalled();
        expect(toast.error).not.toHaveBeenCalled();
    });
});

describe('PvPTab summon colour sub-tab', () => {
    it('lists it after super merchant and opens it', async () => {
        render(<PvPTab charIdx={0} platform="PS4" pvpOpts={{} as never} onPvpOptsChange={() => {}} />);
        expect(screen.getAllByRole('button').map(b => b.textContent)).toEqual([
            'network', 'super merchant', 'player colours', 'quality of life', 'online world',
        ]);
        expect(screen.getByText('network-stub')).toBeTruthy();
        expect(getColour).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole('button', { name: 'player colours' }));

        expect(await screen.findByText('Cooperator colour')).toBeTruthy();
        expect(screen.queryByText('network-stub')).toBeNull();
    });
});
