import { act, renderHook, waitFor } from '@testing-library/react';
import { beforeEach, expect, it, vi } from 'vitest';

vi.mock('../../wailsjs/go/main/App', () => ({
    StartInventoryEditSession: vi.fn(),
    DiscardInventoryEditSession: vi.fn(),
}));

import * as App from '../../wailsjs/go/main/App';
import { useInventoryWorkspace } from './useInventoryWorkspace';

const mocks = App as unknown as Record<string, ReturnType<typeof vi.fn>>;
const session = (characterIndex: number) => ({ sessionID: `s${characterIndex}`, characterIndex, inventoryItems: [], storageItems: [] });

beforeEach(() => {
    mocks.StartInventoryEditSession.mockReset().mockImplementation(async (i: number) => session(i));
    mocks.DiscardInventoryEditSession.mockReset().mockResolvedValue(undefined);
});

// A session left open blocks every other edit of that character, such as Set all weapons levels.
it('closes the session of the previous character when the character changes', async () => {
    const { result, unmount } = renderHook(() => useInventoryWorkspace());
    await act(async () => { await result.current.start(0); });
    await act(async () => { await result.current.start(1); });
    expect(mocks.DiscardInventoryEditSession.mock.calls).toEqual([['s0']]);
    unmount();
    expect(mocks.DiscardInventoryEditSession.mock.calls).toEqual([['s0'], ['s1']]);
});

it('does not close the session it has just restarted for the same character', async () => {
    const { result } = renderHook(() => useInventoryWorkspace());
    await act(async () => { await result.current.start(0); });
    await act(async () => { await result.current.start(0); });
    expect(mocks.DiscardInventoryEditSession).not.toHaveBeenCalled();
});

it('closes a session that opens after the view is gone', async () => {
    let open!: (s: unknown) => void;
    mocks.StartInventoryEditSession.mockReturnValue(new Promise(resolve => { open = resolve; }));
    const { result, unmount } = renderHook(() => useInventoryWorkspace());
    let pending!: Promise<unknown>;
    act(() => { pending = result.current.start(3); });
    unmount();
    open(session(3));
    await pending;
    await waitFor(() => expect(mocks.DiscardInventoryEditSession).toHaveBeenCalledWith('s3'));
});
