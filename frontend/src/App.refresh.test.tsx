import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

// jsdom here can lack localStorage; App reads it at init for the safety profile.
if (typeof globalThis.localStorage === 'undefined') {
    const store = new Map<string, string>();
    Object.defineProperty(globalThis, 'localStorage', {
        configurable: true,
        value: {
            getItem: (k: string) => (store.has(k) ? store.get(k)! : null),
            setItem: (k: string, v: string) => { store.set(k, String(v)); },
            removeItem: (k: string) => { store.delete(k); },
            clear: () => { store.clear(); },
        },
    });
}

vi.mock('../wailsjs/runtime/runtime', () => ({
    EventsOn: () => () => {},
}));

vi.mock('../wailsjs/go/main/App', () => {
    const r = () => vi.fn().mockResolvedValue([]);
    return {
        SelectAndOpenSave: r(), GetSlotStates: r(), CleanResidualSlot: r(),
        SetSlotActivity: r(), WriteSave: r(), CloneSlot: r(), DeleteSlot: r(),
        GetCharacter: r(), RevertSlot: r(), GetUndoDepth: r(), GetInfuseTypes: r(),
        GetSlotCapacity: r(), AuditLoadedSaveIssues: r(), GetSaveInventoryIntegrityReport: r(),
        RepairDuplicateInventoryIndices: r(), CloseSave: r(), RunDiagnosticsAllLoaded: r(),
        GetAppVersion: r(), GetLoadedSaveFileName: r(), ScanRepairIssuesLoaded: r(),
        SetDiagnosticDebugMode: r(), RecordDiagnosticClientNavigation: r(),
        StartInventoryEditSession: r(), GetInventoryEditSession: r(),
        DiscardInventoryEditSession: r(), GetItemList: r(),
    };
});

vi.mock('./components/CharacterTab', () => ({
    CharacterTab: (props: { charIndex: number; refreshKey?: number }) =>
        <div data-testid="character-probe" data-char={props.charIndex} data-refresh={props.refreshKey} />,
}));
vi.mock('./components/InventoryTab', () => ({ InventoryTab: () => null }));
vi.mock('./components/WorldTab', () => ({ WorldTab: () => null }));
vi.mock('./components/SettingsTab', () => ({ SettingsTab: () => null }));
vi.mock('./components/DatabaseTab', () => ({ DatabaseTab: () => null }));
vi.mock('./components/AppearanceTab', () => ({ AppearanceTab: () => null }));
vi.mock('./components/PvPTab', () => ({ PvPTab: () => null }));
vi.mock('./components/EquipmentTab', () => ({ EquipmentTab: () => null }));
vi.mock('./components/templates/TemplatesShellModal', () => ({
    TemplatesShellModal: (props: { onCharacterTemplateApplied: (i: number) => void }) =>
        <button onClick={() => props.onCharacterTemplateApplied(1)}>template-applied</button>,
}));
vi.mock('./lib/toast', () => {
    const fn = vi.fn() as unknown as Record<string, unknown> & ((...a: unknown[]) => void);
    fn.success = vi.fn(); fn.error = vi.fn();
    return { default: fn };
});
vi.mock('./components/ToastBar', () => ({ ToastBar: () => null }));

import App from './App';
import { SafetyModeProvider } from './state/safetyMode';
import * as Bindings from '../wailsjs/go/main/App';

const mocks = Bindings as unknown as Record<string, ReturnType<typeof vi.fn>>;

// Slot 0 is empty, so loading the save has to move the selection to slot 1.
const slots = [{ active: false, name: '' }, { active: true, name: 'Second' }];

function snapshot(names: string[], dirty: boolean) {
    return {
        sessionID: 'ses', characterIndex: 1, dirty, storageItems: [],
        inventoryItems: names.map((name, position) => ({
            uid: name, name, position, container: 'inventory', itemID: 1, baseItemID: 1,
            originalHandle: position + 1, category: 'melee_armaments', quantity: 1, acquisitionIndex: position,
            currentUpgrade: 0, maxUpgrade: 25, hasGaItem: true, isWeapon: true, isArmor: false, isTalisman: false,
        })),
        validation: { ok: true, errors: [], warnings: [] },
    };
}

async function openSortOrder() {
    render(<SafetyModeProvider><App /></SafetyModeProvider>);
    fireEvent.click(screen.getByRole('button', { name: 'Open Save File' }));
    await waitFor(() => expect(screen.getByTestId('character-probe')).toHaveAttribute('data-char', '1'));
    fireEvent.click(screen.getByRole('button', { name: 'Game Items' }));
    fireEvent.click(screen.getByRole('button', { name: 'Sort Order' }));
    await waitFor(() => expect(mocks.StartInventoryEditSession).toHaveBeenCalledWith(1));
    await screen.findAllByText('Old Sword');
}

beforeEach(() => {
    localStorage.clear();
    mocks.SelectAndOpenSave.mockResolvedValue('PC');
    mocks.GetSaveInventoryIntegrityReport.mockResolvedValue({ clean: true, slots: [] });
    mocks.GetSlotStates.mockResolvedValue(slots);
    mocks.RunDiagnosticsAllLoaded.mockResolvedValue({ canRepair: false });
    mocks.GetCharacter.mockResolvedValue({ inventory: [], storage: [], warnings: [] });
    mocks.GetSlotCapacity.mockResolvedValue(null);
    mocks.GetUndoDepth.mockResolvedValue(1);
    mocks.RevertSlot.mockResolvedValue(undefined);
    mocks.StartInventoryEditSession.mockResolvedValue(snapshot(['Old Sword'], false));
});

afterEach(() => vi.clearAllMocks());

describe('App refresh after save-wide changes', () => {
    it('keeps the session a template was applied into', async () => {
        await openSortOrder();
        const starts = mocks.StartInventoryEditSession.mock.calls.length;
        mocks.GetInventoryEditSession.mockResolvedValue(snapshot(['Old Sword', 'Template Sword'], true));

        fireEvent.click(screen.getByTestId('open-templates-shell'));
        fireEvent.click(screen.getByText('template-applied'));

        expect((await screen.findAllByText('Template Sword')).length).toBeGreaterThan(0);
        expect(mocks.GetInventoryEditSession).toHaveBeenCalledWith('ses');
        expect(mocks.StartInventoryEditSession).toHaveBeenCalledTimes(starts);
    });

    it('starts a new session when the applied template staged nothing', async () => {
        // An equipment-only template writes to the save itself, which leaves the open session stale.
        await openSortOrder();
        const starts = mocks.StartInventoryEditSession.mock.calls.length;
        mocks.GetInventoryEditSession.mockResolvedValue(snapshot(['Old Sword'], false));

        fireEvent.click(screen.getByTestId('open-templates-shell'));
        fireEvent.click(screen.getByText('template-applied'));

        await waitFor(() => expect(mocks.StartInventoryEditSession).toHaveBeenCalledTimes(starts + 1));
    });

    it('replaces the session and refreshes the character after an undo', async () => {
        await openSortOrder();
        const starts = mocks.StartInventoryEditSession.mock.calls.length;
        const refresh = Number(screen.getByTestId('character-probe').getAttribute('data-refresh'));

        fireEvent.click(await screen.findByTitle('Undo last change (1 left)'));

        await waitFor(() => expect(mocks.StartInventoryEditSession).toHaveBeenCalledTimes(starts + 1));
        expect(Number(screen.getByTestId('character-probe').getAttribute('data-refresh'))).toBe(refresh + 1);
        expect(mocks.GetInventoryEditSession).not.toHaveBeenCalled();
    });
});
