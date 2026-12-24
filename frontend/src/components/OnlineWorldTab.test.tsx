import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../../wailsjs/go/main/App', () => ({
    GetOnlineWorld: vi.fn(),
    SetOnlineWorld: vi.fn(),
}));

vi.mock('../lib/toast', () => ({
    default: Object.assign(vi.fn(), { success: vi.fn(), error: vi.fn() }),
}));

import { GetOnlineWorld, SetOnlineWorld } from '../../wailsjs/go/main/App';
import toast from '../lib/toast';
import { OnlineWorldTab } from './OnlineWorldTab';

const read = vi.mocked(GetOnlineWorld);
const write = vi.mocked(SetOnlineWorld);

function settings(states: Record<string, string> = {}) {
    return ['breaks', 'messages', 'bloodstains', 'ghosts'].map(id => (
        { id, label: `${id} label`, description: `${id} text`, state: states[id] ?? 'off' }
    )) as Awaited<ReturnType<typeof GetOnlineWorld>>;
}

function deferred<T>() {
    let resolve!: (value: T) => void;
    const promise = new Promise<T>(r => { resolve = r; });
    return { promise, resolve };
}

const toggle = (id: string) => screen.getByRole('switch', { name: `${id} label` }) as HTMLButtonElement;
const checked = (id: string) => toggle(id).getAttribute('aria-checked');
const button = (name: string) => screen.getByRole('button', { name }) as HTMLButtonElement;
const apply = () => button('Apply');
const resetAll = () => button('Reset all to default');
const section = (id: string) => toggle(id).closest('section')!.querySelector('h3')!.textContent;

async function renderLoaded(states: Record<string, string> = {}) {
    read.mockResolvedValue(settings(states));
    const view = render(<OnlineWorldTab platform="PS4" />);
    await screen.findByText('Invasions');
    return view;
}

beforeEach(() => {
    vi.resetAllMocks();
    write.mockResolvedValue(undefined);
});

describe('OnlineWorldTab', () => {
    it('renders the backend switches in two sections with the notices', async () => {
        await renderLoaded({ messages: 'on' });

        expect(section('breaks')).toBe('Invasions');
        expect(screen.getAllByRole('switch').slice(1).map(s => s.textContent)).toEqual(
            ['messages label' + 'messages text', 'bloodstains label' + 'bloodstains text', 'ghosts label' + 'ghosts text']);
        expect(section('ghosts')).toBe('Traces of other players');
        expect(checked('messages')).toBe('true');
        expect(screen.getByText(/Shorter breaks also change how often/)).toBeTruthy();
        expect(screen.getAllByRole('listitem')).toHaveLength(5);
        expect(apply().disabled).toBe(true);
        expect(screen.queryByText('Unsaved changes')).toBeNull();
    });

    it('sends only the touched switches, then shows the re-read state', async () => {
        await renderLoaded({ breaks: 'custom' });
        const pending = deferred<void>();
        write.mockReturnValue(pending.promise);
        read.mockResolvedValue(settings({ breaks: 'custom', ghosts: 'on' }));

        fireEvent.click(toggle('ghosts'));
        expect(screen.getByText('Unsaved changes')).toBeTruthy();
        fireEvent.click(apply());
        expect(toggle('ghosts').disabled).toBe(true);
        expect(resetAll().disabled).toBe(true);
        await act(async () => pending.resolve());

        expect(write).toHaveBeenCalledWith({ ghosts: true });
        expect(checked('ghosts')).toBe('true');
        expect(screen.getByText('Custom value in this save')).toBeTruthy();
        expect(apply().disabled).toBe(true);
        expect(toast.success).toHaveBeenCalledTimes(1);
    });

    it('resets everything to default, including custom values', async () => {
        await renderLoaded({ breaks: 'custom', messages: 'on' });
        fireEvent.click(resetAll());
        expect(screen.queryByText('Custom value in this save')).toBeNull();
        expect(resetAll().disabled).toBe(true);

        await act(async () => { fireEvent.click(apply()); });
        expect(write).toHaveBeenCalledWith({ breaks: false, messages: false });
    });

    it('keeps the draft and shows a toast when the write fails', async () => {
        await renderLoaded();
        write.mockRejectedValue('patch online world: boom');
        fireEvent.click(toggle('breaks'));
        await act(async () => { fireEvent.click(apply()); });

        expect(toast.error).toHaveBeenCalledWith('patch online world: boom');
        expect(checked('breaks')).toBe('true');
        expect(apply().disabled).toBe(false);
    });

    it('works for a PC save and says that the settings do not work there', async () => {
        read.mockResolvedValue(settings());
        render(<OnlineWorldTab platform="PC" />);
        await screen.findByText('Invasions');
        expect(screen.getByText('Note: these settings work on PS4/PS5 only. You can change them in a PC save, but they will not work on PC.')).toBeTruthy();

        fireEvent.click(toggle('messages'));
        await act(async () => { fireEvent.click(apply()); });
        expect(write).toHaveBeenCalledWith({ messages: true });
    });

    it.each([
        [null, 'Load a save file first'],
    ])('offers nothing for platform %s and does not read the save', async (platform, text) => {
        await act(async () => { render(<OnlineWorldTab platform={platform} />); });
        expect(screen.getByText(text)).toBeTruthy();
        expect(screen.queryAllByRole('button')).toHaveLength(0);
        expect(read).not.toHaveBeenCalled();
    });

    it('shows the read error and no controls', async () => {
        read.mockRejectedValue('unsupported regulation');
        render(<OnlineWorldTab platform="PS4" />);
        expect(await screen.findByText('unsupported regulation')).toBeTruthy();
        expect(screen.queryByRole('switch')).toBeNull();
    });

    it('drops a late read that belongs to an earlier save', async () => {
        const stale = deferred<ReturnType<typeof settings>>();
        read.mockReturnValueOnce(stale.promise).mockResolvedValue(settings({ ghosts: 'on' }));
        const view = render(<OnlineWorldTab platform="PS4" />);
        view.rerender(<OnlineWorldTab platform={null} />);
        view.rerender(<OnlineWorldTab platform="PS4" />);
        await screen.findByText('Invasions');
        await act(async () => stale.resolve(settings({ breaks: 'on' })));

        expect(checked('breaks')).toBe('false');
        expect(checked('ghosts')).toBe('true');
    });

    it('shows no toast when unmounted during a pending write', async () => {
        const view = await renderLoaded();
        const pending = deferred<void>();
        write.mockReturnValue(pending.promise);
        fireEvent.click(toggle('breaks'));
        fireEvent.click(apply());
        view.unmount();
        await act(async () => pending.resolve());

        expect(toast.success).not.toHaveBeenCalled();
        expect(toast.error).not.toHaveBeenCalled();
    });
});
