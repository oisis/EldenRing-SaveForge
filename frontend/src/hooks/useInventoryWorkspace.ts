import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
    AddInventoryWorkspaceItem,
    DiscardInventoryEditSession,
    GetInventoryEditSession,
    MoveInventoryWorkspaceItem,
    RemoveInventoryWorkspaceItem,
    ReorderInventoryWorkspaceItems,
    SaveInventoryWorkspaceChanges,
    StartInventoryEditSession,
    TransferInventoryWorkspaceItem,
    UpdateInventoryWorkspaceWeapon,
    ValidateInventoryWorkspace,
} from '../../wailsjs/go/main/App';
import { editor } from '../../wailsjs/go/models';

export type ContainerKind = 'inventory' | 'storage';

export interface UseInventoryWorkspaceResult {
    sessionID: string;
    characterIndex: number | null;
    inventoryItems: editor.EditableItem[];
    storageItems: editor.EditableItem[];
    validation: editor.WorkspaceValidationReport | null;
    dirty: boolean;
    loading: boolean;
    saving: boolean;
    lastError: string | null;
    clearError: () => void;
    start: (charIndex: number) => Promise<editor.InventoryWorkspaceSnapshot | null>;
    refresh: () => Promise<void>;
    // reload re-reads the current session, keeping changes staged in it. With
    // nothing staged it starts a fresh one: the save itself may have changed.
    reload: () => Promise<void>;
    moveItem: (uid: string, target: ContainerKind, targetPosition: number) => Promise<void>;
    reorderItems: (inventoryUIDs: string[], storageUIDs: string[]) => Promise<boolean>;
    transferItem: (uid: string, target: ContainerKind) => Promise<void>;
    addItem: (spec: editor.AddItemSpec, target: ContainerKind, targetPosition: number) => Promise<editor.EditableItem | null>;
    removeItem: (uid: string) => Promise<void>;
    updateWeapon: (uid: string, patch: editor.WeaponPatch) => Promise<editor.EditableItem | null>;
    save: () => Promise<editor.InventoryWorkspaceSnapshot | null>;
    discard: () => Promise<void>;
    // replaceSnapshot pushes a workspace produced outside the hook
    // (e.g. an Apply Template call) into local state. Phase D uses this
    // so the Apply flow can swap in the post-apply snapshot without
    // re-fetching from the backend.
    replaceSnapshot: (snap: editor.InventoryWorkspaceSnapshot) => void;
}

function snapshotError(label: string, err: unknown): string {
    const msg = err instanceof Error ? err.message : String(err);
    return msg ? `${label}: ${msg}` : label;
}

function isSessionGone(err: unknown): boolean {
    return /session .*not found|no active session/i.test(String((err as { message?: string })?.message ?? err));
}

function findByUID(items: editor.EditableItem[], uid: string): editor.EditableItem | null {
    return items.find(it => it.uid === uid) ?? null;
}

export function useInventoryWorkspace(): UseInventoryWorkspaceResult {
    const [snapshot, setSnapshot] = useState<editor.InventoryWorkspaceSnapshot | null>(null);
    const [loading, setLoading] = useState(false);
    const [saving, setSaving] = useState(false);
    const [lastError, setLastError] = useState<string | null>(null);

    // Active session id, surfaced as plain state so callers can react to it.
    // Tracked in a ref to avoid stale-closure issues inside async callbacks.
    const sessionIDRef = useRef<string>('');
    const characterIndexRef = useRef<number | null>(null);
    const unmountedRef = useRef(false);

    const applySnapshot = useCallback((snap: editor.InventoryWorkspaceSnapshot | null) => {
        setSnapshot(snap);
        if (snap) {
            sessionIDRef.current = snap.sessionID;
            characterIndexRef.current = snap.characterIndex;
        } else {
            sessionIDRef.current = '';
            characterIndexRef.current = null;
        }
    }, []);

    const handleError = useCallback((label: string, err: unknown) => {
        const message = snapshotError(label, err);
        setLastError(message);
        return message;
    }, []);

    const start = useCallback(async (charIndex: number) => {
        setLoading(true);
        setLastError(null);
        try {
            const snap = await StartInventoryEditSession(charIndex);
            // The backend replaces only a session of the same character. One left
            // open for another character would block every other edit of it.
            const stale = unmountedRef.current
                ? snap?.sessionID
                : characterIndexRef.current !== charIndex ? sessionIDRef.current : '';
            if (stale) DiscardInventoryEditSession(stale).catch(() => { /* best-effort cleanup */ });
            if (unmountedRef.current) return null;
            applySnapshot(snap);
            return snap;
        } catch (err) {
            handleError('Failed to start inventory session', err);
            applySnapshot(null);
            return null;
        } finally {
            setLoading(false);
        }
    }, [applySnapshot, handleError]);

    const requireSession = useCallback((label: string): string | null => {
        const id = sessionIDRef.current;
        if (!id) {
            handleError(label, new Error('no active session'));
            return null;
        }
        return id;
    }, [handleError]);

    // Runs a session-scoped backend op, self-healing if the backend has lost the
    // session (e.g. evicted on save reload or tab remount). On a "session not found"
    // failure it transparently restarts the session for the current character and
    // retries once, so an edit/repair never dies with a stale session id.
    const runSessionOp = useCallback(async <T,>(
        label: string,
        op: (sessionID: string) => Promise<T>,
    ): Promise<T | null> => {
        let id = sessionIDRef.current;
        if (!id) {
            const ci = characterIndexRef.current;
            if (ci == null) { handleError(label, new Error('no active session')); return null; }
            id = (await start(ci))?.sessionID ?? '';
            if (!id) return null;
        }
        try {
            return await op(id);
        } catch (err) {
            if (isSessionGone(err) && characterIndexRef.current != null) {
                const fresh = (await start(characterIndexRef.current))?.sessionID ?? '';
                if (fresh) {
                    try { return await op(fresh); }
                    catch (retryErr) { handleError(label, retryErr); return null; }
                }
            }
            handleError(label, err);
            return null;
        }
    }, [handleError, start]);

    const refresh = useCallback(async () => {
        const id = sessionIDRef.current;
        if (!id) return;
        try {
            const report = await ValidateInventoryWorkspace(id);
            setSnapshot(prev => (prev ? editor.InventoryWorkspaceSnapshot.createFrom({ ...prev, validation: report }) : prev));
        } catch (err) {
            handleError('Validation refresh failed', err);
        }
    }, [handleError]);

    const reload = useCallback(async () => {
        const id = sessionIDRef.current;
        if (!id) return;
        try {
            const current = await GetInventoryEditSession(id);
            if (current.dirty) applySnapshot(current);
            else await start(current.characterIndex);
        } catch (err) {
            // Applying a template closes the session it makes stale.
            if (isSessionGone(err) && characterIndexRef.current != null) {
                await start(characterIndexRef.current);
                return;
            }
            handleError('Failed to reload inventory session', err);
        }
    }, [applySnapshot, handleError, start]);

    const moveItem = useCallback(async (uid: string, target: ContainerKind, targetPosition: number) => {
        const id = requireSession('Move failed');
        if (!id) return;
        try {
            const next = await MoveInventoryWorkspaceItem(id, uid, target, targetPosition);
            applySnapshot(next);
        } catch (err) {
            handleError('Move failed', err);
        }
    }, [applySnapshot, handleError, requireSession]);

    // reorderItems replaces both container orders atomically in a single
    // backend call and applies the one returned snapshot. Returns true on
    // success, false on failure (error surfaced via lastError). Used by the
    // shared Sort dropdown instead of a per-item moveItem loop.
    const reorderItems = useCallback(async (inventoryUIDs: string[], storageUIDs: string[]) => {
        const id = requireSession('Reorder failed');
        if (!id) return false;
        try {
            const next = await ReorderInventoryWorkspaceItems(id, inventoryUIDs, storageUIDs);
            applySnapshot(next);
            return true;
        } catch (err) {
            handleError('Reorder failed', err);
            return false;
        }
    }, [applySnapshot, handleError, requireSession]);

    const transferItem = useCallback(async (uid: string, target: ContainerKind) => {
        const id = requireSession('Transfer failed');
        if (!id) return;
        try {
            const next = await TransferInventoryWorkspaceItem(id, uid, target);
            applySnapshot(next);
        } catch (err) {
            handleError('Transfer failed', err);
        }
    }, [applySnapshot, handleError, requireSession]);

    const addItem = useCallback(async (spec: editor.AddItemSpec, target: ContainerKind, targetPosition: number) => {
        const id = requireSession('Add failed');
        if (!id) return null;
        try {
            const beforeUIDs = new Set((snapshot?.inventoryItems ?? []).concat(snapshot?.storageItems ?? []).map(it => it.uid));
            // Backend AddItem clamps negative targetPosition to 0 (prepend), so
            // translate "-1 means append" at the boundary by computing the
            // current destination length from the active snapshot.
            const dstLen = target === 'inventory'
                ? (snapshot?.inventoryItems.length ?? 0)
                : (snapshot?.storageItems.length ?? 0);
            const effectivePos = targetPosition < 0 ? dstLen : targetPosition;
            const next = await AddInventoryWorkspaceItem(id, spec, target, effectivePos);
            applySnapshot(next);
            const pool = target === 'inventory' ? next.inventoryItems : next.storageItems;
            const newOnes = pool.filter(it => !beforeUIDs.has(it.uid));
            return newOnes[newOnes.length - 1] ?? null;
        } catch (err) {
            handleError('Add failed', err);
            return null;
        }
    }, [applySnapshot, handleError, requireSession, snapshot]);

    const removeItem = useCallback(async (uid: string) => {
        const id = requireSession('Remove failed');
        if (!id) return;
        try {
            const next = await RemoveInventoryWorkspaceItem(id, uid);
            applySnapshot(next);
        } catch (err) {
            handleError('Remove failed', err);
        }
    }, [applySnapshot, handleError, requireSession]);

    const updateWeapon = useCallback(async (uid: string, patch: editor.WeaponPatch) => {
        const next = await runSessionOp('Weapon edit failed',
            (id) => UpdateInventoryWorkspaceWeapon(id, uid, patch));
        if (!next) return null;
        applySnapshot(next);
        return findByUID(next.inventoryItems, uid) ?? findByUID(next.storageItems, uid);
    }, [applySnapshot, runSessionOp]);

    const save = useCallback(async () => {
        setSaving(true);
        setLastError(null);
        try {
            const id = requireSession('Save failed');
            if (!id) return null;
            // No self-heal here: a fresh session holds none of the staged edits,
            // so saving it would report success while dropping them.
            const next = await SaveInventoryWorkspaceChanges(id);
            applySnapshot(next);
            return next;
        } catch (err) {
            handleError('Save failed', isSessionGone(err)
                ? new Error('the editing session was lost, these changes were not saved')
                : err);
            return null;
        } finally {
            setSaving(false);
        }
    }, [applySnapshot, handleError, requireSession]);

    const discard = useCallback(async () => {
        const id = sessionIDRef.current;
        const charIdx = characterIndexRef.current;
        if (!id || charIdx == null) return;
        setLoading(true);
        try {
            await DiscardInventoryEditSession(id);
            applySnapshot(null);
            await start(charIdx);
        } catch (err) {
            handleError('Discard failed', err);
        } finally {
            setLoading(false);
        }
    }, [applySnapshot, handleError, start]);

    // On unmount, attempt to discard any in-flight session to avoid leaks.
    useEffect(() => {
        unmountedRef.current = false;
        return () => {
            unmountedRef.current = true;
            const id = sessionIDRef.current;
            if (id) {
                DiscardInventoryEditSession(id).catch(() => { /* best-effort cleanup */ });
            }
        };
    }, []);

    const clearError = useCallback(() => setLastError(null), []);

    const replaceSnapshot = useCallback((snap: editor.InventoryWorkspaceSnapshot) => {
        applySnapshot(snap);
    }, [applySnapshot]);

    return useMemo<UseInventoryWorkspaceResult>(() => ({
        sessionID: snapshot?.sessionID ?? '',
        characterIndex: snapshot?.characterIndex ?? null,
        inventoryItems: snapshot?.inventoryItems ?? [],
        storageItems: snapshot?.storageItems ?? [],
        validation: snapshot?.validation ?? null,
        dirty: snapshot?.dirty ?? false,
        loading,
        saving,
        lastError,
        clearError,
        start,
        refresh,
        reload,
        moveItem,
        reorderItems,
        transferItem,
        addItem,
        removeItem,
        updateWeapon,
        save,
        discard,
        replaceSnapshot,
    }), [snapshot, loading, saving, lastError, clearError, start, refresh, reload, moveItem, reorderItems, transferItem, addItem, removeItem, updateWeapon, save, discard, replaceSnapshot]);
}
