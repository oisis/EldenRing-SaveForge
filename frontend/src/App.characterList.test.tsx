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

vi.mock('./components/CharacterTab', () => ({ CharacterTab: () => null }));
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

beforeEach(() => {
    localStorage.clear();
    mocks.SelectAndOpenSave.mockResolvedValue('PC');
    mocks.GetSaveInventoryIntegrityReport.mockResolvedValue({ clean: true, slots: [] });
    mocks.RunDiagnosticsAllLoaded.mockResolvedValue({ canRepair: false });
    mocks.GetSlotCapacity.mockResolvedValue(null);
    mocks.GetUndoDepth.mockResolvedValue(0);
    mocks.GetCharacter.mockResolvedValue({ inventory: [], storage: [], warnings: [] });
    mocks.GetSlotStates.mockResolvedValue([{ active: true, name: 'First' }, { active: true, name: 'Second' }]);
});

afterEach(() => vi.clearAllMocks());

describe('App — character list actions', () => {
    // They used to appear only while the pointer was over the row.
    it.each(['Clone character', 'Delete character'])('shows "%s" for every character without hovering', async (title) => {
        render(<SafetyModeProvider><App /></SafetyModeProvider>);
        fireEvent.click(screen.getByRole('button', { name: 'Open Save File' }));

        const buttons = await screen.findAllByTitle(title);
        expect(buttons).toHaveLength(2);
        buttons.forEach(button => expect(button.className).not.toMatch(/(^|\s)opacity-0(\s|$)/));
    });
});
