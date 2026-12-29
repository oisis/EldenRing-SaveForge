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
    CharacterTab: (p: { charIndex: number; addSettings: AddSettings; addSettingsSaved: boolean; onAddSettingsChange: (s: AddSettings) => void; onAddSettingsSave: () => void }) => (
        <div>
            <output data-testid="levels">{`${p.charIndex}: +${p.addSettings.upgrade25} +${p.addSettings.upgrade10} ash +${p.addSettings.upgradeAsh} ${p.addSettingsSaved ? 'saved' : 'unsaved'}`}</output>
            <button onClick={() => p.onAddSettingsChange({ ...p.addSettings, upgrade25: 17, upgrade10: 7, upgradeAsh: 6 })}>pick levels</button>
            <button onClick={p.onAddSettingsSave}>save levels</button>
        </div>
    ),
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
import type { AddSettings } from './lib/addSettings';
import { SafetyModeProvider } from './state/safetyMode';
import * as Bindings from '../wailsjs/go/main/App';

const mocks = Bindings as unknown as Record<string, ReturnType<typeof vi.fn>>;

function character(standard: number, somber: number, ash: number) {
    return {
        inventory: [
            { maxUpgrade: 25, currentUpgrade: standard, category: 'Weapon', subCategory: 'melee_armaments' },
            { maxUpgrade: 10, currentUpgrade: somber, category: 'Weapon', subCategory: 'melee_armaments' },
            { maxUpgrade: 10, currentUpgrade: ash, category: 'Item', subCategory: 'ashes' },
        ],
        storage: [], warnings: [],
    };
}

async function openSave(name: string, char: ReturnType<typeof character>) {
    mocks.GetSlotStates.mockResolvedValue([{ active: true, name }]);
    mocks.GetCharacter.mockResolvedValue(char);
    fireEvent.click(screen.getByRole('button', { name: /^Open Save/ }));
}

const levels = (text: string) => waitFor(() => expect(screen.getByTestId('levels')).toHaveTextContent(text));

function start() {
    return render(<SafetyModeProvider><App /></SafetyModeProvider>);
}

beforeEach(() => {
    localStorage.clear();
    mocks.SelectAndOpenSave.mockResolvedValue('PC');
    mocks.GetSaveInventoryIntegrityReport.mockResolvedValue({ clean: true, slots: [] });
    mocks.RunDiagnosticsAllLoaded.mockResolvedValue({ canRepair: false });
    mocks.GetSlotCapacity.mockResolvedValue(null);
    mocks.GetUndoDepth.mockResolvedValue(0);
});

afterEach(() => vi.clearAllMocks());

describe('App — Add Settings per character', () => {
    it('ignores levels left behind by another save in the same slot', async () => {
        localStorage.setItem('setting:charAddSettings', JSON.stringify({ 0: { upgrade25: 1, upgrade10: 1, infuseOffset: 0, upgradeAsh: 1, talismansHighestOnly: false, includeAshenCapital: false } }));
        start();
        await openSave('First', character(20, 8, 9));
        await levels('0: +20 +8 ash +9 unsaved');
    });

    it('reads the levels again when another save is opened', async () => {
        start();
        await openSave('First', character(20, 8, 9));
        await levels('+20 +8 ash +9');
        fireEvent.click(screen.getByText('pick levels'));
        await levels('+17 +7 ash +6 unsaved');

        await openSave('Second', character(3, 2, 1));
        await levels('+3 +2 ash +1 unsaved');
    });

    it('brings saved levels back for the same character only', async () => {
        const first = start();
        await openSave('First', character(20, 8, 9));
        await levels('+20 +8 ash +9');
        fireEvent.click(screen.getByText('pick levels'));
        fireEvent.click(screen.getByText('save levels'));
        await levels('+17 +7 ash +6 saved');
        first.unmount();

        start();
        await openSave('First', character(20, 8, 9));
        await levels('+17 +7 ash +6 saved');
        await openSave('Second', character(3, 2, 1));
        await levels('+3 +2 ash +1 unsaved');
    });

    it('drops unsaved levels when the save is opened again', async () => {
        const first = start();
        await openSave('First', character(20, 8, 9));
        await levels('+20 +8 ash +9');
        fireEvent.click(screen.getByText('pick levels'));
        await levels('+17 +7 ash +6 unsaved');
        first.unmount();

        start();
        await openSave('First', character(20, 8, 9));
        await levels('+20 +8 ash +9 unsaved');
    });
});
