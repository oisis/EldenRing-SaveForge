import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { editor } from '../../wailsjs/go/models';

vi.mock('../../wailsjs/go/main/App', () => ({
    StartInventoryEditSession: vi.fn(),
    GetInventoryEditSession: vi.fn(),
    ValidateInventoryWorkspace: vi.fn(),
    DiscardInventoryEditSession: vi.fn(),
}));

import * as App from '../../wailsjs/go/main/App';
import { useInventoryWorkspace } from './useInventoryWorkspace';

const mocks = App as unknown as Record<string, ReturnType<typeof vi.fn>>;

const snapshot = (sessionID: string) =>
    editor.InventoryWorkspaceSnapshot.createFrom({
        sessionID,
        characterIndex: 2,
        inventoryItems: [],
        storageItems: [],
        unsupportedInventoryRecords: [],
        unsupportedStorageRecords: [],
        dirty: false,
        validation: { ok: true, errors: [], warnings: [] },
    });

describe('useInventoryWorkspace reload', () => {
    beforeEach(() => {
        Object.values(mocks).forEach(m => m.mockReset());
        mocks.StartInventoryEditSession.mockResolvedValueOnce(snapshot('old')).mockResolvedValue(snapshot('fresh'));
        mocks.DiscardInventoryEditSession.mockResolvedValue(undefined);
    });

    it('starts a new session when an applied template closed the old one', async () => {
        mocks.GetInventoryEditSession.mockRejectedValue(new Error('inventory edit session "old" not found'));
        const { result } = renderHook(() => useInventoryWorkspace());
        await act(async () => void (await result.current.start(2)));
        await act(async () => void (await result.current.reload()));
        expect(mocks.StartInventoryEditSession).toHaveBeenLastCalledWith(2);
        expect(result.current.sessionID).toBe('fresh');
        expect(result.current.lastError).toBeNull();
    });

    it('still reports any other failure', async () => {
        mocks.GetInventoryEditSession.mockRejectedValue(new Error('disk on fire'));
        const { result } = renderHook(() => useInventoryWorkspace());
        await act(async () => void (await result.current.start(2)));
        await act(async () => void (await result.current.reload()));
        expect(mocks.StartInventoryEditSession).toHaveBeenCalledTimes(1);
        expect(result.current.lastError).toMatch(/disk on fire/);
    });
});
