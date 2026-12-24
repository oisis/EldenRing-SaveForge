import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../../wailsjs/go/main/App', () => ({
    GetQualityOfLife: vi.fn(),
    SetQualityOfLife: vi.fn(),
}));

vi.mock('../lib/toast', () => ({
    default: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }),
}));

import { GetQualityOfLife, SetQualityOfLife } from '../../wailsjs/go/main/App';
import toast from '../lib/toast';
import { QualityOfLifeTab } from './QualityOfLifeTab';

const read = vi.mocked(GetQualityOfLife);
const write = vi.mocked(SetQualityOfLife);

interface Stored {
    respawn?: string;
    compass?: string;
    footDistance?: number;
    footFov?: number;
    torrentDistance?: number;
}

function settings({ respawn = 'off', compass = 'off', footDistance = 3.8, footFov = 48, torrentDistance = 4.5 }: Stored = {}) {
    const distance = { label: 'Distance', unit: ' m', min: 2.5, max: 8, step: 0.1 };
    const fov = { label: 'Field of view', unit: '°', min: 43, max: 56, step: 0.5 };
    return {
        switches: [
            { id: 'respawn', label: 'Faster respawn', description: 'respawn text', state: respawn },
            { id: 'compass', label: 'Longer compass range', description: 'compass text', state: compass },
        ],
        sliders: [
            { id: 'footDistance', group: 'On foot', ...distance, default: 3.8, value: footDistance },
            { id: 'footFov', group: 'On foot', ...fov, default: 48, value: footFov },
            { id: 'torrentDistance', group: 'On Torrent', ...distance, default: 4.5, value: torrentDistance },
        ],
    } as Awaited<ReturnType<typeof GetQualityOfLife>>;
}

function deferred<T>() {
    let resolve!: (value: T) => void;
    const promise = new Promise<T>(r => { resolve = r; });
    return { promise, resolve };
}

const toggle = (name: string) => screen.getByRole('switch', { name }) as HTMLButtonElement;
const checked = (name: string) => toggle(name).getAttribute('aria-checked');
const slider = (name: string) => screen.getByRole('slider', { name }) as HTMLInputElement;
const move = (name: string, value: number) => fireEvent.change(slider(name), { target: { value: String(value) } });
const button = (name: string) => screen.getByRole('button', { name }) as HTMLButtonElement;
const groupDefault = (group: string) =>
    within(screen.getByRole('group', { name: group })).getByRole('button', { name: 'Default' }) as HTMLButtonElement;
const apply = () => button('Apply');
const resetAll = () => button('Reset all to default');
const customNotes = () => screen.queryAllByText('Custom value in this save');

async function renderLoaded(stored: Stored = {}) {
    read.mockResolvedValue(settings(stored));
    const view = render(<QualityOfLifeTab platform="PS4" />);
    await screen.findByText('Comfort');
    return view;
}

beforeEach(() => {
    vi.resetAllMocks();
    read.mockResolvedValue(settings());
    write.mockResolvedValue(undefined);
});

describe('QualityOfLifeTab', () => {
    it('renders the backend settings, the ban-risk notice and the activation steps', async () => {
        await renderLoaded({ respawn: 'on' });

        expect(checked('Faster respawn')).toBe('true');
        expect(checked('Longer compass range')).toBe('false');
        expect(screen.getByText('respawn text')).toBeTruthy();
        expect(slider('On foot distance').value).toBe('3.8');
        expect(slider('On foot field of view').value).toBe('48');
        expect(slider('On Torrent distance').value).toBe('4.5');
        expect(screen.getByText('Default 3.8 m')).toBeTruthy();
        expect(screen.getByText('Ban risk')).toBeTruthy();
        expect(screen.getAllByRole('listitem')).toHaveLength(5);
        expect(screen.getByText('Load any character again. The settings are now active.')).toBeTruthy();
        expect(customNotes()).toHaveLength(0);
        expect(apply().disabled).toBe(true);
        expect(screen.queryByText('Unsaved changes')).toBeNull();
    });

    it('sends only the changed settings, then shows the re-read state', async () => {
        await renderLoaded();
        const pending = deferred<void>();
        write.mockReturnValue(pending.promise);
        read.mockResolvedValue(settings({ respawn: 'on', footDistance: 5 }));

        fireEvent.click(toggle('Faster respawn'));
        move('On foot distance', 5);
        expect(screen.getByText('Unsaved changes')).toBeTruthy();
        fireEvent.click(apply());

        // Everything is locked while the write runs.
        expect(apply().disabled).toBe(true);
        expect(resetAll().disabled).toBe(true);
        expect(toggle('Faster respawn').disabled).toBe(true);
        expect(slider('On foot distance').disabled).toBe(true);
        expect(groupDefault('On foot').disabled).toBe(true);
        await act(async () => pending.resolve());

        expect(write).toHaveBeenCalledTimes(1);
        expect(write).toHaveBeenCalledWith({ switches: { respawn: true }, sliders: { footDistance: 5 } });
        expect(read).toHaveBeenCalledTimes(2);
        expect(checked('Faster respawn')).toBe('true');
        expect(slider('On foot distance').value).toBe('5');
        expect(screen.queryByText('Unsaved changes')).toBeNull();
        expect(apply().disabled).toBe(true);
        expect(toast.success).toHaveBeenCalledTimes(1);
    });

    it('sees no change once a setting is back at the stored value', async () => {
        await renderLoaded({ footDistance: 3.799999952316284 });
        fireEvent.click(toggle('Faster respawn'));
        fireEvent.click(toggle('Faster respawn'));
        move('On foot distance', 5);
        move('On foot distance', 3.8);

        expect(apply().disabled).toBe(true);
        expect(screen.queryByText('Unsaved changes')).toBeNull();
        expect(resetAll().disabled).toBe(true);
        expect(groupDefault('On foot').disabled).toBe(true);
    });

    it('shows values without float noise', async () => {
        await renderLoaded({ torrentDistance: 4.499999 });
        expect(slider('On Torrent distance').getAttribute('aria-valuetext')).toBe('4.5 m');
        expect(screen.getByText('4.5 m')).toBeTruthy();
    });

    it('shows a stored value between two steps as it is', async () => {
        await renderLoaded({ footDistance: 3.8399999141693115 });
        expect(screen.getByText('3.84 m')).toBeTruthy();
        expect(apply().disabled).toBe(true);
        expect(groupDefault('On foot').disabled).toBe(false);
    });

    it('keeps untouched custom values out of the write', async () => {
        await renderLoaded({ respawn: 'custom', footDistance: 12.34 });

        expect(checked('Faster respawn')).toBe('false');
        expect(screen.getByText('12.34 m')).toBeTruthy();
        expect(slider('On foot distance').value).toBe('8');
        expect(customNotes()).toHaveLength(2);
        expect(apply().disabled).toBe(true);
        expect(screen.queryByText('Unsaved changes')).toBeNull();

        fireEvent.click(toggle('Longer compass range'));
        await act(async () => { fireEvent.click(apply()); });
        expect(write).toHaveBeenCalledWith({ switches: { compass: true }, sliders: {} });
    });

    it('turns a custom switch on, then off as an actual change', async () => {
        await renderLoaded({ respawn: 'custom' });
        fireEvent.click(toggle('Faster respawn'));
        expect(checked('Faster respawn')).toBe('true');
        expect(customNotes()).toHaveLength(0);

        fireEvent.click(toggle('Faster respawn'));
        expect(checked('Faster respawn')).toBe('false');
        await act(async () => { fireEvent.click(apply()); });
        expect(write).toHaveBeenCalledWith({ switches: { respawn: false }, sliders: {} });
    });

    it('resets everything to default, including custom values', async () => {
        await renderLoaded({ respawn: 'custom', compass: 'on', footDistance: 12.34 });
        fireEvent.click(resetAll());

        expect(checked('Longer compass range')).toBe('false');
        expect(slider('On foot distance').value).toBe('3.8');
        expect(customNotes()).toHaveLength(0);
        expect(resetAll().disabled).toBe(true);
        expect(write).not.toHaveBeenCalled();

        await act(async () => { fireEvent.click(apply()); });
        expect(write).toHaveBeenCalledWith({
            switches: { respawn: false, compass: false },
            sliders: { footDistance: 3.8 },
        });
    });

    it('allows a reset when only a custom switch differs from default', async () => {
        await renderLoaded({ respawn: 'custom' });
        expect(resetAll().disabled).toBe(false);
    });

    it('resets one camera group only', async () => {
        await renderLoaded({ footFov: 54, torrentDistance: 6 });
        fireEvent.click(groupDefault('On foot'));

        expect(slider('On foot field of view').value).toBe('48');
        expect(slider('On Torrent distance').value).toBe('6');
        expect(groupDefault('On foot').disabled).toBe(true);
        expect(groupDefault('On Torrent').disabled).toBe(false);
        await act(async () => { fireEvent.click(apply()); });
        expect(write).toHaveBeenCalledWith({ switches: {}, sliders: { footFov: 48 } });
    });

    it('keeps the draft and shows a toast when the write fails', async () => {
        await renderLoaded();
        write.mockRejectedValue('patch quality of life: boom');
        fireEvent.click(toggle('Faster respawn'));
        move('On foot distance', 5);
        fireEvent.click(apply());

        await waitFor(() => expect(toast.error).toHaveBeenCalledWith('patch quality of life: boom'));
        await waitFor(() => expect(apply().disabled).toBe(false));
        expect(checked('Faster respawn')).toBe('true');
        expect(slider('On foot distance').value).toBe('5');
        expect(screen.getByText('Unsaved changes')).toBeTruthy();
        expect(toast.success).not.toHaveBeenCalled();
    });

    it('works for a PC save and says that the settings do not work there', async () => {
        render(<QualityOfLifeTab platform="PC" />);
        await screen.findByText('Comfort');
        expect(screen.getByText('Note: these settings work on PS4/PS5 only. You can change them in a PC save, but they will not work on PC.')).toBeTruthy();

        fireEvent.click(toggle('Faster respawn'));
        await act(async () => { fireEvent.click(apply()); });
        expect(write).toHaveBeenCalledWith({ switches: { respawn: true }, sliders: {} });
    });

    it.each([
        [null, 'Load a save file first'],
    ])('offers nothing for platform %s and does not read the save', async (platform, text) => {
        await act(async () => { render(<QualityOfLifeTab platform={platform} />); });
        expect(screen.getByText(text)).toBeTruthy();
        expect(screen.queryAllByRole('button')).toHaveLength(0);
        expect(read).not.toHaveBeenCalled();
        expect(write).not.toHaveBeenCalled();
    });

    it('shows the read error and no controls', async () => {
        read.mockRejectedValue('unsupported regulation');
        render(<QualityOfLifeTab platform="PS4" />);
        expect(await screen.findByText('unsupported regulation')).toBeTruthy();
        expect(screen.queryAllByRole('button')).toHaveLength(0);
        expect(screen.queryByRole('slider')).toBeNull();
        expect(screen.queryByRole('switch')).toBeNull();
    });

    it('drops a late read that belongs to an earlier save', async () => {
        const stale = deferred<ReturnType<typeof settings>>();
        read.mockReturnValueOnce(stale.promise).mockResolvedValue(settings({ compass: 'on' }));
        const view = render(<QualityOfLifeTab platform="PS4" />);
        view.rerender(<QualityOfLifeTab platform={null} />);
        view.rerender(<QualityOfLifeTab platform="PS4" />);
        await screen.findByText('Comfort');
        await act(async () => stale.resolve(settings({ respawn: 'on' })));

        expect(checked('Faster respawn')).toBe('false');
        expect(checked('Longer compass range')).toBe('true');
    });

    it.each(['unmount', 'platform change'])('shows no toast after %s during a pending write', async how => {
        const view = await renderLoaded();
        const pending = deferred<void>();
        write.mockReturnValue(pending.promise);
        fireEvent.click(toggle('Faster respawn'));
        fireEvent.click(apply());

        if (how === 'unmount') view.unmount();
        else view.rerender(<QualityOfLifeTab platform={null} />);
        await act(async () => pending.resolve());

        expect(toast.success).not.toHaveBeenCalled();
        expect(toast.error).not.toHaveBeenCalled();
    });
});
