import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../../../../wailsjs/go/main/App', () => ({
    ListBuildTemplateLibrary: vi.fn(),
    PreviewBuildTemplateFromLibrary: vi.fn(),
    ApplyBuildTemplateFromLibrary: vi.fn(),
    ApplyBuildTemplateV2FromLibraryToCharacter: vi.fn(),
    ApplyBuildTemplateV2ToCharacterJSON: vi.fn(),
    DeleteBuildTemplateFromLibrary: vi.fn(),
    RenameBuildTemplateInLibrary: vi.fn(),
    ExportLibraryBuildTemplateAsYAMLToFile: vi.fn(),
    PreviewBuildTemplateImportYAMLFromFile: vi.fn(),
    PreviewBuildTemplateImportYAMLFromURL: vi.fn(),
    SaveImportedBuildTemplateJSONToLibrary: vi.fn(),
    PreviewBuildTemplateV2FromCharacter: vi.fn(),
    RebuildBuildTemplateLibraryIndex: vi.fn(),
    GetBuildTemplateLibraryPath: vi.fn(),
    GetCharacter: vi.fn(),
    GetStartingClasses: vi.fn(),
    // Phase 7a — active-session lookup the shell calls before any v2
    // apply that may carry inventory.workspace.
    GetActiveInventoryEditSessionForCharacter: vi.fn(),
}));

vi.mock('../../../lib/toast', () => ({
    default: Object.assign(vi.fn(), {
        success: vi.fn(),
        error: vi.fn(),
        loading: vi.fn(),
        dismiss: vi.fn(),
    }),
}));

import * as App from '../../../../wailsjs/go/main/App';
import { TemplatesShellModal } from '../TemplatesShellModal';

const mocks = App as unknown as Record<string, ReturnType<typeof vi.fn>>;

// The backend's answer while the open Sort Order workspace has unsaved changes.
const refusedForUnsavedSortOrder = () => ({
    preview: {
        ok: false,
        errors: [{ severity: 'error', code: 'structure_invalid', message: 'the Sort Order workspace has unsaved changes' }],
        warnings: [],
        summary: {},
    },
    applied: false,
    charIndex: 0,
    appliedFields: [],
    skippedFields: [],
});

const unsavedReasonShown = (toastError: ReturnType<typeof vi.fn>) =>
    toastError.mock.calls.some(c => /has unsaved changes/.test(String(c[0]))) ||
    screen.queryAllByText(/has unsaved changes/).length > 0;

const sampleEntries = [
    {
        id: 'tpl-1',
        name: 'RL150 Greatsword',
        description: 'PvP build',
        tags: ['pvp', 'rl150'],
        filename: 'rl150-greatsword-tpl-1.json',
        createdAt: '2026-05-01T10:00:00Z',
        updatedAt: '2026-05-10T12:34:56Z',
        inventoryItems: 12,
        storageItems: 3,
        warnings: 0,
    },
];

const importedEntry = {
    id: 'tpl-imported',
    name: 'Imported Build',
    description: 'via YAML import',
    tags: [],
    filename: 'imported-build-tpl-imported.json',
    createdAt: '2026-05-11T00:00:00Z',
    updatedAt: '2026-05-11T00:00:00Z',
    inventoryItems: 4,
    storageItems: 0,
    warnings: 0,
};

const okSummary = {
    inventoryItems: 4,
    storageItems: 0,
    weapons: 1,
    armor: 0,
    talismans: 0,
    stackables: 3,
    aowAssignments: 0,
};

beforeEach(() => {
    Object.values(mocks).forEach(m => typeof m?.mockReset === 'function' && m.mockReset());
    mocks.ListBuildTemplateLibrary.mockResolvedValue(sampleEntries);
    mocks.GetBuildTemplateLibraryPath.mockResolvedValue('/fake/library');
    // Phase 7a — default to "no active session" so existing
    // profile/stats-only tests keep their pre-Phase-7a behaviour
    // (sessionID forwarded as empty string; backend ignores it).
    mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
    mocks.GetCharacter.mockResolvedValue({
        name: 'Target',
        level: 9,
        souls: 1000,
        class: 0,
        className: 'Vagabond',
        vigor: 15,
        mind: 10,
        endurance: 11,
        strength: 14,
        dexterity: 13,
        intelligence: 9,
        faith: 9,
        arcane: 7,
        talismanSlots: 2,
        clearCount: 1,
        scadutreeBlessing: 0,
        shadowRealmBlessing: 0,
        soulMemory: 999999,
        inventory: [],
        storage: [],
        attachedItems: [],
        warnings: [],
        eventFlagsAvailable: true,
        classBaseStats: {},
        useTechnicalItemCaps: false,
    });
    mocks.GetStartingClasses.mockResolvedValue([
        {
            id: 0,
            name: 'Vagabond',
            level: 9,
            vigor: 15,
            mind: 10,
            endurance: 11,
            strength: 14,
            dexterity: 13,
            intelligence: 9,
            faith: 9,
            arcane: 7,
        },
    ]);
});

afterEach(() => {
    vi.clearAllMocks();
});

describe('TemplatesShellModal — baseline (Phase 1 invariants)', () => {
    it('renders the Templates title and the library entries', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await waitFor(() => {
            expect(mocks.ListBuildTemplateLibrary).toHaveBeenCalled();
        });
        const dialog = await screen.findByRole('dialog');
        expect(dialog).toHaveAttribute('aria-label', 'Templates');
        expect(dialog).toHaveTextContent('Templates');
        const entries = await screen.findAllByTestId('library-entry');
        expect(entries).toHaveLength(1);
        expect(entries[0]).toHaveTextContent('RL150 Greatsword');
    });

    it('v1 entries in the global shell render Apply but disabled (no active session)', async () => {
        // Phase 5D.1 enables Apply per-entry, gated by allowApply + entry
        // kind. v1 entries still require a sessionID, which the shell
        // never owns, so the button surfaces but stays inert.
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        const applyBtn = screen.getByTestId('library-apply');
        expect(applyBtn).toBeInTheDocument();
        expect(applyBtn).toBeDisabled();
    });

    it('Close calls onClose', async () => {
        const onClose = vi.fn();
        render(<TemplatesShellModal onClose={onClose} />);
        await screen.findAllByTestId('library-entry');
        const libraryDialog = screen.getByRole('dialog', { name: 'Templates' });
        const closeBtn = Array.from(libraryDialog.querySelectorAll('button'))
            .find(b => b.textContent?.trim() === 'Close');
        expect(closeBtn).toBeTruthy();
        fireEvent.click(closeBtn!);
        expect(onClose).toHaveBeenCalledTimes(1);
    });

    it('library-entry Preview opens read-only ImportTemplatePreviewModal without Save to Library', async () => {
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: okSummary,
            },
            json: '{}',
            path: 'tpl-1',
        });
        render(<TemplatesShellModal onClose={vi.fn()} />);
        const previewBtns = await screen.findAllByTestId('library-preview');
        await act(async () => {
            fireEvent.click(previewBtns[0]);
        });
        await waitFor(() => {
            expect(mocks.PreviewBuildTemplateFromLibrary).toHaveBeenCalledWith('tpl-1');
        });
        const previewModal = await screen.findByTestId('import-preview-modal');
        expect(previewModal).toBeInTheDocument();
        expect(previewModal).toHaveTextContent('Preview only');
        // Library-entry preview must never expose Apply or Save to Library.
        expect(screen.queryByTestId('import-preview-apply')).not.toBeInTheDocument();
        expect(screen.queryByTestId('import-preview-save-to-library')).not.toBeInTheDocument();
    });

    it('does not render coming-soon copy or placeholder text for future phases', async () => {
        // Phase 9 (Import from URL…) is now shipped, so the URL button is
        // expected. The remaining invariant is that the shell carries no
        // "coming soon" copy and the v1 "Create from current workspace…"
        // placeholder is gone.
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        expect(screen.queryByText(/coming soon/i)).not.toBeInTheDocument();
        expect(screen.queryByText(/Create from current/i)).not.toBeInTheDocument();
    });
});

describe('TemplatesShellModal — Phase 2B YAML import', () => {
    it('renders the "Import YAML from File…" action in the header', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        expect(screen.getByTestId('templates-shell-import-yaml')).toBeInTheDocument();
    });

    it('click triggers PreviewBuildTemplateImportYAMLFromFile', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: okSummary },
            json: '{"schema":"saveforge.build-template","version":1}',
            path: '/fake/imported.yaml',
        });
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await waitFor(() => {
            expect(mocks.PreviewBuildTemplateImportYAMLFromFile).toHaveBeenCalledTimes(1);
        });
    });

    it('cancelled dialog (sentinel report) does not open preview or surface a toast', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: {
                ok: false,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                },
            },
            json: '',
            path: '',
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastSuccess.mockClear();
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await waitFor(() => {
            expect(mocks.PreviewBuildTemplateImportYAMLFromFile).toHaveBeenCalled();
        });
        // No second modal opens — only the library dialog remains.
        const dialogs = screen.queryAllByRole('dialog');
        expect(dialogs).toHaveLength(1);
        expect(toastSuccess).not.toHaveBeenCalled();
        expect(toastError).not.toHaveBeenCalled();
    });

    it('OK preview opens import-mode modal with Save to Library and no Apply', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: okSummary },
            json: '{"schema":"saveforge.build-template","version":1}',
            path: '/fake/imported.yaml',
        });
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const previewModal = await screen.findByTestId('import-preview-modal');
        expect(previewModal).toBeInTheDocument();
        const saveBtn = screen.getByTestId('import-preview-save-to-library');
        expect(saveBtn).toBeEnabled();
        expect(screen.queryByTestId('import-preview-apply')).not.toBeInTheDocument();
    });

    it('blocking preview opens modal with Save to Library disabled', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: {
                ok: false,
                errors: [{
                    severity: 'error',
                    code: 'structure_invalid',
                    message: 'multi-document YAML payloads are not supported',
                }],
                warnings: [],
                summary: { ...okSummary, inventoryItems: 0 },
            },
            // Backend does not produce canonical JSON for blocking previews.
            json: '',
            path: '/fake/bad.yaml',
        });
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const previewModal = await screen.findByTestId('import-preview-modal');
        expect(previewModal).toBeInTheDocument();
        expect(screen.getByText(/structure_invalid/)).toBeInTheDocument();
        expect(screen.getByTestId('import-preview-save-to-library')).toBeDisabled();
    });

    it('Save to Library passes the canonical JSON returned by preview to the backend', async () => {
        const canonical = '{"schema":"saveforge.build-template","version":1,"createdAt":"2026-05-11T00:00:00Z"}';
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: okSummary },
            json: canonical,
            path: '/fake/imported.yaml',
        });
        mocks.SaveImportedBuildTemplateJSONToLibrary.mockResolvedValue(importedEntry);
        // After save, the library reload should show both entries.
        mocks.ListBuildTemplateLibrary
            .mockResolvedValueOnce(sampleEntries)
            .mockResolvedValueOnce([...sampleEntries, importedEntry]);

        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await screen.findByTestId('import-preview-save-to-library');
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-save-to-library'));
        });
        await waitFor(() => {
            expect(mocks.SaveImportedBuildTemplateJSONToLibrary).toHaveBeenCalledWith(canonical);
        });
    });

    it('successful Save closes preview, toasts, and reveals the new entry after refresh', async () => {
        const canonical = '{"schema":"saveforge.build-template","version":1}';
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: okSummary },
            json: canonical,
            path: '/fake/imported.yaml',
        });
        mocks.SaveImportedBuildTemplateJSONToLibrary.mockResolvedValue(importedEntry);
        mocks.ListBuildTemplateLibrary
            .mockResolvedValueOnce(sampleEntries)
            .mockResolvedValueOnce([...sampleEntries, importedEntry]);

        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastSuccess.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await screen.findByTestId('import-preview-save-to-library');
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-save-to-library'));
        });
        await waitFor(() => {
            expect(mocks.SaveImportedBuildTemplateJSONToLibrary).toHaveBeenCalled();
        });
        await waitFor(() => {
            expect(screen.queryByTestId('import-preview-modal')).not.toBeInTheDocument();
        });
        await waitFor(() => {
            expect(toastSuccess).toHaveBeenCalled();
        });
        // The library refresh signal is the user-visible contract:
        // after save the new entry must appear without the user
        // clicking Refresh manually. Asserting on the DOM is more
        // robust than counting fetcher calls (refresh() can be
        // invoked multiple times across re-renders).
        await waitFor(() => {
            expect(screen.getByText('Imported Build')).toBeInTheDocument();
        });
    });

    it('failed Save keeps preview open and shows an error toast', async () => {
        const canonical = '{"schema":"saveforge.build-template","version":1}';
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: okSummary },
            json: canonical,
            path: '/fake/imported.yaml',
        });
        mocks.SaveImportedBuildTemplateJSONToLibrary.mockRejectedValue(new Error('disk full'));

        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await screen.findByTestId('import-preview-save-to-library');
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-save-to-library'));
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        // Preview must remain mounted so the user can react.
        expect(screen.getByTestId('import-preview-modal')).toBeInTheDocument();
    });
});

describe('TemplatesShellModal — Phase 3D.2b create-from-character', () => {
    const v2EntryFromSave = {
        id: 'tpl-v2-new',
        name: 'My RL150',
        description: '',
        tags: [],
        filename: 'my-rl150-tpl-v2-new.json',
        createdAt: '2026-05-31T10:00:00Z',
        updatedAt: '2026-05-31T10:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['profile'],
    };

    const v2PreviewCanonicalJSON =
        '{"schema":"saveforge.build-template","version":2,"selection":{"profile":{"level":true}}}';

    function v2OKPreviewBundle() {
        return {
            json: v2PreviewCanonicalJSON,
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['profile'],
                    profileFieldsPresent: ['level'],
                    statFieldsPresent: [],
                },
            },
        };
    }

    it('renders the Create from Character button enabled when charIndex and saveLoaded are provided', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={2} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        const btn = screen.getByTestId('templates-shell-create-v2') as HTMLButtonElement;
        expect(btn).toBeInTheDocument();
        expect(btn.disabled).toBe(false);
        expect(btn.textContent).toMatch(/Create from Character/);
    });

    it('Create button is disabled when saveLoaded is false or omitted', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} />);
        await screen.findAllByTestId('library-entry');
        const btn = screen.getByTestId('templates-shell-create-v2') as HTMLButtonElement;
        expect(btn.disabled).toBe(true);
        expect(btn.getAttribute('title')).toMatch(/Load a save/i);
    });

    it('Create button is disabled when charIndex is undefined', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        const btn = screen.getByTestId('templates-shell-create-v2') as HTMLButtonElement;
        expect(btn.disabled).toBe(true);
        expect(btn.getAttribute('title')).toMatch(/Select a character/i);
    });

    it('clicking Create from Character opens the CreateTemplateV2Modal', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={3} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-create-v2'));
        });
        expect(screen.getByTestId('create-template-v2-modal')).toBeInTheDocument();
    });

    it('Save success refreshes library, closes the create modal, and toasts', async () => {
        mocks.PreviewBuildTemplateV2FromCharacter.mockResolvedValue(v2OKPreviewBundle());
        mocks.SaveImportedBuildTemplateJSONToLibrary.mockResolvedValue(v2EntryFromSave);
        mocks.ListBuildTemplateLibrary
            .mockResolvedValueOnce(sampleEntries)
            .mockResolvedValue([...sampleEntries, v2EntryFromSave]);

        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastSuccess.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-create-v2'));
        });
        fireEvent.click(screen.getByTestId('create-template-v2-profile-level'));
        await act(async () => {
            fireEvent.click(screen.getByTestId('create-template-v2-preview'));
        });
        await screen.findByTestId('import-preview-save-to-library');
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-save-to-library'));
        });
        await waitFor(() => {
            expect(mocks.SaveImportedBuildTemplateJSONToLibrary).toHaveBeenCalledTimes(1);
        });
        // Anti-TOCTOU: the previewed canonical JSON is persisted verbatim.
        expect(mocks.SaveImportedBuildTemplateJSONToLibrary.mock.calls[0][0]).toBe(v2PreviewCanonicalJSON);
        await waitFor(() => {
            expect(screen.queryByTestId('create-template-v2-modal')).not.toBeInTheDocument();
        });
        await waitFor(() => expect(toastSuccess).toHaveBeenCalled());
        // Library refresh signal is the user-visible contract: after save
        // the new v2 entry must appear without the user clicking Refresh.
        await waitFor(() => {
            expect(screen.getByText('My RL150')).toBeInTheDocument();
        });
    });

    it('Create modal preview error surfaces as a toast and leaves the create modal open', async () => {
        mocks.PreviewBuildTemplateV2FromCharacter.mockRejectedValue(new Error('no save loaded'));

        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-create-v2'));
        });
        fireEvent.click(screen.getByTestId('create-template-v2-profile-level'));
        await act(async () => {
            fireEvent.click(screen.getByTestId('create-template-v2-preview'));
        });
        await waitFor(() => expect(toastError).toHaveBeenCalled());
        expect(screen.getByTestId('create-template-v2-modal')).toBeInTheDocument();
    });
});

describe('TemplatesShellModal — Phase 2B YAML export', () => {
    it('renders an Export YAML action on each library entry', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} />);
        const yamlButtons = await screen.findAllByTestId('library-export-yaml');
        expect(yamlButtons).toHaveLength(1);
    });

    it('Export YAML click invokes the YAML export binding with the entry id', async () => {
        mocks.ExportLibraryBuildTemplateAsYAMLToFile.mockResolvedValue({
            path: '/fake/exported.yaml',
            warnings: [],
            skippedItems: 0,
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastSuccess.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} />);
        const btns = await screen.findAllByTestId('library-export-yaml');
        await act(async () => {
            fireEvent.click(btns[0]);
        });
        await waitFor(() => {
            expect(mocks.ExportLibraryBuildTemplateAsYAMLToFile).toHaveBeenCalledWith('tpl-1');
        });
        await waitFor(() => {
            expect(toastSuccess).toHaveBeenCalled();
        });
    });

    it('Cancelled YAML export (empty path) does not toast success', async () => {
        mocks.ExportLibraryBuildTemplateAsYAMLToFile.mockResolvedValue({
            path: '',
            warnings: [],
            skippedItems: 0,
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastSuccess.mockClear();
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} />);
        const btns = await screen.findAllByTestId('library-export-yaml');
        await act(async () => {
            fireEvent.click(btns[0]);
        });
        await waitFor(() => {
            expect(mocks.ExportLibraryBuildTemplateAsYAMLToFile).toHaveBeenCalled();
        });
        expect(toastSuccess).not.toHaveBeenCalled();
        expect(toastError).not.toHaveBeenCalled();
    });
});

describe('TemplatesShellModal — Phase 5D.1 v2 Apply orchestration', () => {
    const v2LibraryEntry = {
        id: 'tpl-v2-apply',
        name: 'V2 RL150',
        description: 'profile + stats',
        tags: [],
        filename: 'v2-rl150-tpl-v2-apply.json',
        createdAt: '2026-05-20T10:00:00Z',
        updatedAt: '2026-05-20T10:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['profile', 'stats'],
    };

    function applyOKResult(extra: Partial<Record<string, unknown>> = {}) {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 1,
            appliedFields: ['profile.level', 'stats.vigor'],
            skippedFields: [],
            ...extra,
        };
    }

    beforeEach(() => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LibraryEntry]);
    });

    it('exposes v2 Apply for v2 profile/stats entries when saveLoaded + charIndex', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        expect(applyBtn).toHaveAttribute('title', 'Apply schema v2 template to character slot 2');
    });

    it('confirm OK calls ApplyBuildTemplateV2FromLibraryToCharacter with charIndex, id and mode=append', async () => {
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(applyOKResult());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0];
        expect(call[0]).toBe(1);
        expect(call[1]).toBe('tpl-v2-apply');
        expect((call[2] as { mode: string }).mode).toBe('append');
    });

    it('applied=true success toasts and calls onCharacterTemplateApplied', async () => {
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(applyOKResult());
        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastSuccess.mockClear();
        const onCharacterTemplateApplied = vi.fn();
        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={1}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(toastSuccess).toHaveBeenCalled();
        });
        const successArg = toastSuccess.mock.calls[0][0] as string;
        expect(successArg).toMatch(/V2 RL150/);
        expect(successArg).toMatch(/slot 2/);
        expect(onCharacterTemplateApplied).toHaveBeenCalledWith(1);
    });

    it('emits an info toast when skippedFields includes profile.class', async () => {
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(
            applyOKResult({ skippedFields: ['profile.class'] }),
        );
        const { default: toast } = await import('../../../lib/toast');
        const toastFn = toast as unknown as ReturnType<typeof vi.fn> & {
            success: ReturnType<typeof vi.fn>;
        };
        toastFn.mockClear();
        toastFn.success.mockClear();
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(toastFn.success).toHaveBeenCalled();
        });
        await waitFor(() => {
            expect(toastFn).toHaveBeenCalled();
        });
        const infoCall = toastFn.mock.calls.find(args => /class/i.test(String(args[0])));
        expect(infoCall).toBeTruthy();
    });

    it('applied=false with preview errors toasts error and does not refresh state', async () => {
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue({
            preview: {
                ok: false,
                errors: [{ severity: 'error', code: 'unsupported_category', message: 'inventory.workspace not supported' }],
                warnings: [],
                summary: {},
            },
            applied: false,
            charIndex: 1,
            appliedFields: [],
            skippedFields: [],
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastError.mockClear();
        toastSuccess.mockClear();
        const onCharacterTemplateApplied = vi.fn();
        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={1}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        expect(toastSuccess).not.toHaveBeenCalled();
        expect(onCharacterTemplateApplied).not.toHaveBeenCalled();
        // Confirm row stays open so the user can react.
        expect(screen.getByTestId('library-apply-v2-confirm')).toBeInTheDocument();
    });

    it('binding throw toasts error and does not refresh state', async () => {
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockRejectedValue(new Error('rpc broken'));
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();
        const onCharacterTemplateApplied = vi.fn();
        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={1}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        expect(onCharacterTemplateApplied).not.toHaveBeenCalled();
        expect(screen.getByTestId('library-apply-v2-confirm')).toBeInTheDocument();
    });

    it('v1 entries in the shell remain disabled (no sessionID) even with saveLoaded + charIndex', async () => {
        const v1Entry = {
            id: 'tpl-v1',
            name: 'V1 Sample',
            description: '',
            tags: [],
            filename: 'tpl-v1.json',
            createdAt: '2026-05-01T10:00:00Z',
            updatedAt: '2026-05-01T10:00:00Z',
            inventoryItems: 4,
            storageItems: 0,
            warnings: 0,
            version: 1,
            selectedSections: ['inventory.workspace'],
        };
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v1Entry]);
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeDisabled();
    });
});

describe('TemplatesShellModal — Phase 5D.2 direct imported YAML Apply', () => {
    const v2CanonicalJSON =
        '{"schema":"saveforge.build-template","version":2,"selection":{"sections":{"profile":{"level":true}}}}';

    function v2OKImportedPreview() {
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['profile', 'stats'],
                    profileFieldsPresent: ['level'],
                    statFieldsPresent: ['vigor'],
                },
            },
            json: v2CanonicalJSON,
            path: '/fake/imported.yaml',
        };
    }

    function applyV2OKResult(extra: Partial<Record<string, unknown>> = {}) {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 1,
            appliedFields: ['profile.level'],
            skippedFields: [],
            ...extra,
        };
    }

    it('Apply to character is enabled on a v2 imported preview when saveLoaded + charIndex', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreview());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        expect(btn).toBeInTheDocument();
        expect(btn).toBeEnabled();
        // Save to Library remains available next to it.
        expect(screen.getByTestId('import-preview-save-to-library')).toBeEnabled();
    });

    it('click calls ApplyBuildTemplateV2ToCharacterJSON with charIndex, canonicalJSON and mode=append', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OKResult());

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        expect(call[0]).toBe(1);
        expect(call[1]).toBe(v2CanonicalJSON);
        expect((call[2] as { mode: string }).mode).toBe('append');
    });

    it('applied=true closes the imported preview, toasts success and calls onCharacterTemplateApplied', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OKResult());
        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastSuccess.mockClear();
        const onCharacterTemplateApplied = vi.fn();

        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={1}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(toastSuccess).toHaveBeenCalled();
        });
        const successArg = toastSuccess.mock.calls[0][0] as string;
        expect(successArg).toMatch(/slot 2/);
        expect(successArg).toMatch(/imported template/);
        expect(onCharacterTemplateApplied).toHaveBeenCalledWith(1);
        await waitFor(() => {
            expect(screen.queryByTestId('import-preview-modal')).not.toBeInTheDocument();
        });
    });

    it('skippedFields containing profile.class emits an info toast', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            applyV2OKResult({ skippedFields: ['profile.class'] }),
        );
        const { default: toast } = await import('../../../lib/toast');
        const toastFn = toast as unknown as ReturnType<typeof vi.fn> & {
            success: ReturnType<typeof vi.fn>;
        };
        toastFn.mockClear();
        toastFn.success.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(toastFn.success).toHaveBeenCalled();
        });
        await waitFor(() => {
            expect(toastFn).toHaveBeenCalled();
        });
        const infoCall = toastFn.mock.calls.find(args => /class/i.test(String(args[0])));
        expect(infoCall).toBeTruthy();
    });

    it('applied=false toasts error and leaves the imported preview open', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({
            preview: {
                ok: false,
                errors: [{
                    severity: 'error',
                    code: 'unsupported_section',
                    message: 'sections.equipment not supported in Phase 5',
                }],
                warnings: [],
                summary: {},
            },
            applied: false,
            charIndex: 1,
            appliedFields: [],
            skippedFields: [],
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastError.mockClear();
        toastSuccess.mockClear();
        const onCharacterTemplateApplied = vi.fn();

        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={1}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        expect(toastSuccess).not.toHaveBeenCalled();
        expect(onCharacterTemplateApplied).not.toHaveBeenCalled();
        expect(screen.getByTestId('import-preview-modal')).toBeInTheDocument();
    });

    it('thrown binding error toasts error and leaves the imported preview open', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockRejectedValue(new Error('rpc broken'));
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();
        const onCharacterTemplateApplied = vi.fn();

        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={1}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        expect(onCharacterTemplateApplied).not.toHaveBeenCalled();
        expect(screen.getByTestId('import-preview-modal')).toBeInTheDocument();
    });

    it('v1 imported preview never exposes Apply to character', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 4,
                    storageItems: 0,
                    weapons: 1,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 1,
                    selectedSections: ['inventory.workspace'],
                },
            },
            json: '{"schema":"saveforge.build-template","version":1}',
            path: '/fake/v1.yaml',
        });

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await screen.findByTestId('import-preview-modal');
        expect(screen.queryByTestId('import-preview-apply-v2')).not.toBeInTheDocument();
        // Save to Library remains the only path for v1 imports.
        expect(screen.getByTestId('import-preview-save-to-library')).toBeEnabled();
    });

    it('v2 imported preview without saveLoaded keeps Apply visible but disabled', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreview());
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        expect(btn).toBeDisabled();
    });
});

describe('TemplatesShellModal — Phase 6 Apply with overrides', () => {
    const phase6CanonicalJSON = JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: { profile: { level: true }, stats: { vigor: true } },
        sections: { profile: { level: 50 }, stats: { vigor: 25 } },
    });

    function v2OKImportedPreviewPhase6() {
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['profile', 'stats'],
                    profileFieldsPresent: ['level'],
                    statFieldsPresent: ['vigor'],
                },
            },
            json: phase6CanonicalJSON,
            path: '/fake/imported.yaml',
        };
    }

    function applyV2OKResult(extra: Partial<Record<string, unknown>> = {}) {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 1,
            appliedFields: ['profile.level', 'stats.vigor'],
            skippedFields: [],
            ...extra,
        };
    }

    const v2LibraryEntry = {
        id: 'tpl-lib-v2',
        name: 'Library v2 sample',
        description: '',
        tags: [],
        filename: 'tpl-lib-v2.json',
        createdAt: '2026-05-12T00:00:00Z',
        updatedAt: '2026-05-12T00:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['profile', 'stats'],
    };

    it('Import: clicking "Apply with overrides…" opens the overrides modal with parsed fields', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreviewPhase6());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2-overrides');
        await act(async () => {
            fireEvent.click(btn);
        });
        expect(await screen.findByTestId('apply-overrides-modal')).toBeInTheDocument();
        expect(screen.getByTestId('apply-overrides-stats-input-vigor')).toHaveValue(25);
        expect(screen.queryByTestId('apply-overrides-profile-input-level')).not.toBeInTheDocument();
        expect(screen.getByTestId('apply-overrides-calculated-level')).toBeInTheDocument();
        expect(screen.getByTestId('apply-overrides-source-label')).toHaveTextContent(/imported\.yaml/);
    });

    it('Import: confirming overrides calls ApplyBuildTemplateV2ToCharacterJSON with mutated JSON and mode=append', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreviewPhase6());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OKResult());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        expect(call[0]).toBe(1);
        const parsed = JSON.parse(call[1] as string);
        expect(parsed.sections.stats.vigor).toBe(40);
        expect(parsed.selection.stats.vigor).toBe(true);
        expect(call[2]).toMatchObject({ mode: 'append', deriveLevelFromStats: true });
        // FromLibrary endpoint must NOT have been touched — Phase 6 import
        // path goes through the JSON endpoint.
        expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).not.toHaveBeenCalled();
    });

    // ── Apply-with-overrides must not drop equipment / spells ──────────────
    // A create-from-character template carries profile + stats + the whole
    // equipment / spell loadout. Editing a stat override must rewrite only
    // profile / stats and forward the equipment / spell sections untouched to
    // the backend, so the loadout still lands on the target.
    const loadoutEquipmentSection = {
        weaponRightHand1: { baseItemID: 2000000 }, // Longsword base
        talisman1: { baseItemID: 536872936 }, // 0x200003E8 Crimson Amber
        arrows1: { baseItemID: 0 }, // explicit clear
    };
    const loadoutSpellsSection = {
        spell1: { baseItemID: 1073748848 }, // 0x40001770 Catch Flame
        spell2: { baseItemID: 0 }, // explicit clear
    };
    const loadoutCanonicalJSON = JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: {
            profile: { level: true },
            stats: { vigor: true },
            equipment: true,
            spells: true,
        },
        sections: {
            profile: { level: 50 },
            stats: { vigor: 25 },
            equipment: loadoutEquipmentSection,
            spells: loadoutSpellsSection,
        },
    });

    function v2LoadoutImportedPreview() {
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['profile', 'stats', 'equipment', 'spells'],
                    profileFieldsPresent: ['level'],
                    statFieldsPresent: ['vigor'],
                },
            },
            json: loadoutCanonicalJSON,
            path: '/fake/loadout.yaml',
        };
    }

    async function openLoadoutOverrides() {
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
    }

    it('Import: overriding a stat keeps equipment/spells in the payload and needs no session', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2LoadoutImportedPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OKResult());
        // No open Sort Order workspace (default beforeEach): equipment/spells
        // apply must proceed without a sessionID.
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await openLoadoutOverrides();

        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        expect(call[0]).toBe(1);
        const parsed = JSON.parse(call[1] as string);
        // Profile/stats carry the edited value.
        expect(parsed.sections.stats.vigor).toBe(40);
        expect(parsed.selection.stats.vigor).toBe(true);
        // Equipment / spells selection stays present.
        expect(parsed.selection.equipment).toBe(true);
        expect(parsed.selection.spells).toBe(true);
        // Equipment / spells sections travel semantically unchanged.
        expect(parsed.sections.equipment).toEqual(loadoutEquipmentSection);
        expect(parsed.sections.spells).toEqual(loadoutSpellsSection);
        // deriveLevelFromStats is always on for the overrides apply; no
        // sessionID is required for equipment/spells.
        expect(call[2]).toMatchObject({ mode: 'append', deriveLevelFromStats: true });
        expect(call[2].sessionID === '' || call[2].sessionID === undefined).toBe(true);
    });

    it('Import: unsaved Sort Order changes block the loadout apply with a clear reason', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2LoadoutImportedPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(refusedForUnsavedSortOrder());
        // Only unsaved changes are a conflict. The backend knows about them, so
        // it decides and the shell shows its reason.
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({
            active: true,
            sessionID: 'sess-open',
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await openLoadoutOverrides();
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => expect(unsavedReasonShown(toastError)).toBe(true));
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({ direct: true });
        // Modal stays open so the user can save or discard and retry.
        expect(screen.getByTestId('apply-overrides-modal')).toBeInTheDocument();
    });

    it('Import: applied=true closes both modals, toasts success, and calls onCharacterTemplateApplied', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreviewPhase6());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OKResult());
        const { default: toast } = await import('../../../lib/toast');
        const toastSuccess = (toast as unknown as { success: ReturnType<typeof vi.fn> }).success;
        toastSuccess.mockClear();
        const onCharacterTemplateApplied = vi.fn();
        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={1}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });
        await waitFor(() => {
            expect(toastSuccess).toHaveBeenCalled();
        });
        expect(onCharacterTemplateApplied).toHaveBeenCalledWith(1);
        await waitFor(() => {
            expect(screen.queryByTestId('apply-overrides-modal')).not.toBeInTheDocument();
        });
        await waitFor(() => {
            expect(screen.queryByTestId('import-preview-modal')).not.toBeInTheDocument();
        });
    });

    it('Import: applied=false leaves the overrides modal open and toasts the error', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreviewPhase6());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({
            preview: {
                ok: false,
                errors: [{ severity: 'error', code: 'x', message: 'something wrong' }],
                warnings: [],
                summary: {},
            },
            applied: false,
            charIndex: 1,
            appliedFields: [],
            skippedFields: [],
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        expect(screen.getByTestId('apply-overrides-modal')).toBeInTheDocument();
    });

    it('Import: thrown binding error leaves the overrides modal open and toasts the error', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreviewPhase6());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockRejectedValue(new Error('rpc dead'));
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        expect(screen.getByTestId('apply-overrides-modal')).toBeInTheDocument();
    });

    it('Import: Cancel closes the overrides modal without calling the binding and preserves the import preview', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreviewPhase6());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        fireEvent.click(screen.getByTestId('apply-overrides-cancel'));
        await waitFor(() => {
            expect(screen.queryByTestId('apply-overrides-modal')).not.toBeInTheDocument();
        });
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).not.toHaveBeenCalled();
        expect(screen.getByTestId('import-preview-modal')).toBeInTheDocument();
    });

    it('Import: invalid override value disables Apply and does not call the binding', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2OKImportedPreviewPhase6());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        fireEvent.click(screen.getByTestId('apply-overrides-profile-toggle-soulMemory'));
        fireEvent.change(screen.getByTestId('apply-overrides-profile-input-soulMemory'), {
            target: { value: '1' },
        });
        const applyBtn = screen.getByTestId('apply-overrides-apply');
        expect(applyBtn).toBeDisabled();
        fireEvent.click(applyBtn);
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).not.toHaveBeenCalled();
    });

    it('Library: clicking Apply with overrides loads canonical JSON via PreviewBuildTemplateFromLibrary then opens overrides modal', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LibraryEntry]);
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: { version: 2, selectedSections: ['profile', 'stats'] } },
            json: phase6CanonicalJSON,
            path: '/fake/library/tpl-lib-v2.json',
        });
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-overrides'));
        });
        await waitFor(() => {
            expect(mocks.PreviewBuildTemplateFromLibrary).toHaveBeenCalledWith('tpl-lib-v2');
        });
        expect(await screen.findByTestId('apply-overrides-modal')).toBeInTheDocument();
        expect(screen.getByTestId('apply-overrides-source-label')).toHaveTextContent(/Library/);
        expect(screen.getByTestId('apply-overrides-stats-input-vigor')).toHaveValue(25);
    });

    it('Library: confirming overrides calls ApplyBuildTemplateV2ToCharacterJSON with mutated JSON (not FromLibrary)', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LibraryEntry]);
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: { version: 2, selectedSections: ['profile', 'stats'] } },
            json: phase6CanonicalJSON,
            path: '/fake/library/tpl-lib-v2.json',
        });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OKResult());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={2} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        expect(call[0]).toBe(2);
        const parsed = JSON.parse(call[1] as string);
        expect(parsed.sections.profile?.level).toBeUndefined();
        expect(parsed.selection.profile?.level).toBeUndefined();
        expect(parsed.sections.stats.vigor).toBe(40);
        expect(call[2]).toMatchObject({ deriveLevelFromStats: true });
        // Fast library Apply path must NOT have been used.
        expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).not.toHaveBeenCalled();
    });

    it('Library: fast Apply path still calls ApplyBuildTemplateV2FromLibraryToCharacter, untouched by Phase 6', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LibraryEntry]);
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(applyV2OKResult());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply'));
        });
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0];
        expect(call[0]).toBe(0);
        expect(call[1]).toBe('tpl-lib-v2');
        // Phase 6 JSON endpoint must NOT have been touched by fast Apply.
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).not.toHaveBeenCalled();
    });

    it('Library: PreviewBuildTemplateFromLibrary returning no canonical JSON toasts an error and does not open the modal', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LibraryEntry]);
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: {} },
            json: '',
            path: '/fake/library/tpl-lib-v2.json',
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-overrides'));
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        expect(screen.queryByTestId('apply-overrides-modal')).not.toBeInTheDocument();
    });

    it('Library: overrides success does not emit the obsolete class-skipped toast', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LibraryEntry]);
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: { version: 2, selectedSections: ['profile'] } },
            json: phase6CanonicalJSON,
            path: '/fake/library/tpl-lib-v2.json',
        });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            applyV2OKResult({ skippedFields: ['profile.class'] }),
        );
        const { default: toast } = await import('../../../lib/toast');
        const toastFn = toast as unknown as ReturnType<typeof vi.fn> & {
            success: ReturnType<typeof vi.fn>;
        };
        toastFn.mockClear();
        toastFn.success.mockClear();
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });
        await waitFor(() => {
            expect(toastFn.success).toHaveBeenCalled();
        });
        const infoCall = toastFn.mock.calls.find(args => /class/i.test(String(args[0])));
        expect(infoCall).toBeUndefined();
    });
});

describe('TemplatesShellModal — Phase 9 URL import', () => {
    const phase9V2CanonicalJSON = JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: { profile: { level: true }, stats: { vigor: true } },
        sections: { profile: { level: 50 }, stats: { vigor: 25 } },
    });

    function v2OKURLPreview(overrides: Partial<Record<string, unknown>> = {}) {
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['profile', 'stats'],
                    profileFieldsPresent: ['level'],
                    statFieldsPresent: ['vigor'],
                },
            },
            json: phase9V2CanonicalJSON,
            path: 'https://example.com/build.yaml',
            ...overrides,
        };
    }

    it('Import from URL button is visible in the shell header and clicking opens the URL modal', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        const btn = screen.getByTestId('templates-shell-import-url');
        expect(btn).toBeInTheDocument();
        fireEvent.click(btn);
        expect(await screen.findByTestId('import-url-modal')).toBeInTheDocument();
    });

    it('successful URL preview calls the binding with the URL and opens the ImportTemplatePreviewModal with the URL as path', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromURL.mockResolvedValue(v2OKURLPreview());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.change(screen.getByTestId('import-url-input'), {
            target: { value: 'https://example.com/build.yaml' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-url-preview'));
        });
        await waitFor(() => {
            expect(mocks.PreviewBuildTemplateImportYAMLFromURL).toHaveBeenCalledTimes(1);
        });
        expect(mocks.PreviewBuildTemplateImportYAMLFromURL.mock.calls[0][0]).toBe(
            'https://example.com/build.yaml',
        );
        // URL modal closed, ImportTemplatePreviewModal opened with URL.
        await waitFor(() => {
            expect(screen.queryByTestId('import-url-modal')).not.toBeInTheDocument();
        });
        expect(await screen.findByTestId('import-preview-modal')).toBeInTheDocument();
    });

    it('Save to Library from URL preview forwards the canonical JSON', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromURL.mockResolvedValue(v2OKURLPreview());
        mocks.SaveImportedBuildTemplateJSONToLibrary.mockResolvedValue({
            id: 'tpl-url',
            name: 'URL imported',
        });
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.change(screen.getByTestId('import-url-input'), {
            target: { value: 'https://example.com/build.yaml' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-url-preview'));
        });
        await screen.findByTestId('import-preview-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-save-to-library'));
        });
        await waitFor(() => {
            expect(mocks.SaveImportedBuildTemplateJSONToLibrary).toHaveBeenCalledTimes(1);
        });
        expect(mocks.SaveImportedBuildTemplateJSONToLibrary.mock.calls[0][0]).toBe(
            phase9V2CanonicalJSON,
        );
    });

    it('Apply to character from URL preview forwards the canonical JSON to ApplyBuildTemplateV2ToCharacterJSON', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromURL.mockResolvedValue(v2OKURLPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 1,
            appliedFields: ['profile.level'],
            skippedFields: [],
        });
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.change(screen.getByTestId('import-url-input'), {
            target: { value: 'https://example.com/build.yaml' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-url-preview'));
        });
        await screen.findByTestId('import-preview-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-apply-v2'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        expect(call[0]).toBe(1);
        expect(call[1]).toBe(phase9V2CanonicalJSON);
        expect((call[2] as { mode: string }).mode).toBe('append');
    });

    it('Apply with overrides from URL preview opens the overrides modal seeded with the URL canonical JSON', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromURL.mockResolvedValue(v2OKURLPreview());
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 1,
            appliedFields: ['profile.level', 'stats.vigor'],
            skippedFields: [],
        });
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={1} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.change(screen.getByTestId('import-url-input'), {
            target: { value: 'https://example.com/build.yaml' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-url-preview'));
        });
        await screen.findByTestId('import-preview-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-apply-v2-overrides'));
        });
        const overrides = await screen.findByTestId('apply-overrides-modal');
        expect(overrides).toBeInTheDocument();
        expect(screen.getByTestId('apply-overrides-stats-input-vigor')).toHaveValue(25);
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const parsed = JSON.parse(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][1] as string);
        expect(parsed.sections.stats.vigor).toBe(40);
        expect(parsed.selection.stats.vigor).toBe(true);
    });

    it('v1 URL preview does not render the v2 Apply/overrides buttons', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromURL.mockResolvedValue({
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 2,
                    storageItems: 0,
                    weapons: 1,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 1,
                    selectedSections: ['inventory.workspace'],
                },
            },
            json: '{"schema":"saveforge.build-template","version":1}',
            path: 'https://example.com/v1.yaml',
        });
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.change(screen.getByTestId('import-url-input'), {
            target: { value: 'https://example.com/v1.yaml' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-url-preview'));
        });
        await screen.findByTestId('import-preview-modal');
        expect(screen.queryByTestId('import-preview-apply-v2')).not.toBeInTheDocument();
        expect(screen.queryByTestId('import-preview-apply-v2-overrides')).not.toBeInTheDocument();
        // Save to Library remains available for v1.
        expect(screen.getByTestId('import-preview-save-to-library')).toBeEnabled();
    });

    it('URL fetch returning report.ok=false keeps the URL modal open with inline error and does NOT open the preview modal', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromURL.mockResolvedValue({
            report: {
                ok: false,
                errors: [
                    {
                        severity: 'error',
                        code: 'url_forbidden_ip',
                        message: 'Resolved IP 127.0.0.1 is not allowed.',
                    },
                ],
                warnings: [],
                summary: {},
            },
            json: '',
            path: 'https://localhost/x',
        });
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.change(screen.getByTestId('import-url-input'), {
            target: { value: 'https://localhost/x' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-url-preview'));
        });
        // URL modal stays open with inline error.
        expect(screen.getByTestId('import-url-modal')).toBeInTheDocument();
        await waitFor(() => {
            expect(screen.getByTestId('import-url-error')).toHaveTextContent(/127\.0\.0\.1/);
        });
        // Import preview modal NOT opened.
        expect(screen.queryByTestId('import-preview-modal')).not.toBeInTheDocument();
    });

    it('thrown binding error leaves the URL modal open with the thrown message', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromURL.mockRejectedValue(new Error('rpc broken'));
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.change(screen.getByTestId('import-url-input'), {
            target: { value: 'https://example.com/x' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-url-preview'));
        });
        expect(screen.getByTestId('import-url-modal')).toBeInTheDocument();
        await waitFor(() => {
            expect(screen.getByTestId('import-url-error')).toHaveTextContent(/rpc broken/);
        });
        expect(screen.queryByTestId('import-preview-modal')).not.toBeInTheDocument();
    });

    it('Cancel on the URL modal closes it without calling the binding', async () => {
        render(<TemplatesShellModal onClose={vi.fn()} />);
        await screen.findAllByTestId('library-entry');
        fireEvent.click(screen.getByTestId('templates-shell-import-url'));
        await screen.findByTestId('import-url-modal');
        fireEvent.click(screen.getByTestId('import-url-cancel'));
        await waitFor(() => {
            expect(screen.queryByTestId('import-url-modal')).not.toBeInTheDocument();
        });
        expect(mocks.PreviewBuildTemplateImportYAMLFromURL).not.toHaveBeenCalled();
    });
});

describe('TemplatesShellModal — Phase 7a v2 inventory.workspace apply', () => {
    const ACTIVE_SESSION_ID = 'ses-7a-active';

    const v2InventoryEntry = {
        id: 'tpl-v2-inv',
        name: 'V2 Inventory Bundle',
        description: 'items for the workspace',
        tags: [],
        filename: 'tpl-v2-inv.json',
        createdAt: '2026-05-01T10:00:00Z',
        updatedAt: '2026-05-10T12:00:00Z',
        inventoryItems: 2,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['inventory.workspace'],
    };

    const v2MixedEntry = {
        ...v2InventoryEntry,
        id: 'tpl-v2-mixed',
        name: 'V2 Mixed Bundle',
        selectedSections: ['profile', 'stats', 'inventory.workspace'],
    };

    const v2ProfileOnlyEntry = {
        ...v2InventoryEntry,
        id: 'tpl-v2-profile',
        name: 'V2 Profile Only',
        selectedSections: ['profile'],
    };

    function v2InventoryImportedPreview(extra: { selectedSections?: string[]; canonical?: string } = {}) {
        const sections = extra.selectedSections ?? ['inventory.workspace'];
        const canonical = extra.canonical ??
            JSON.stringify({
                schema: 'saveforge.build-template',
                version: 2,
                selection: { 'inventory.workspace': true },
                sections: {
                    'inventory.workspace': {
                        inventoryItems: [{ baseItemID: 0x000F4240, quantity: 1, container: 'inventory', position: 0 }],
                        storageItems: [],
                    },
                },
            });
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 1,
                    storageItems: 0,
                    weapons: 1,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: sections,
                    profileFieldsPresent: [],
                    statFieldsPresent: [],
                },
            },
            json: canonical,
            path: '/fake/inv.yaml',
        };
    }

    function applyV2OK(extra: Partial<Record<string, unknown>> = {}) {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 0,
            appliedFields: ['inventory.workspace'],
            skippedFields: [],
            inventoryItemsApplied: 1,
            storageItemsApplied: 0,
            ...extra,
        };
    }

    it('library Apply for v2 inventory.workspace entry works without an open Sort Order session', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2InventoryEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        const onCharacterTemplateApplied = vi.fn();
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue({ preview: { ok: true, errors: [], warnings: [], summary: {} }, applied: true, charIndex: 0, appliedFields: ['items'], skippedFields: [] });

        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={0}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });

        await waitFor(() => expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1));
        expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0][2]).toMatchObject({ direct: true, sessionID: '' });
        await waitFor(() => expect(onCharacterTemplateApplied).toHaveBeenCalled());
    });

    it('library Apply for v2 inventory.workspace entry WITH active session forwards sessionID to the binding', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2InventoryEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(applyV2OK());

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0];
        expect(call[0]).toBe(0);
        expect(call[1]).toBe('tpl-v2-inv');
        const opts = call[2] as { mode: string; sessionID: string };
        expect(opts.mode).toBe('append');
        expect(opts.sessionID).toBe(ACTIVE_SESSION_ID);
    });

    it('library Apply for v2 mixed (profile+stats+inventory.workspace) entry requires session and forwards it', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2MixedEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(
            applyV2OK({ appliedFields: ['profile.level', 'stats.vigor', 'inventory.workspace'] }),
        );

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        const opts = mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0][2] as { sessionID: string };
        expect(opts.sessionID).toBe(ACTIVE_SESSION_ID);
    });

    it('library Apply for v2 profile-only entry without active session still proceeds (sessionID empty)', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileOnlyEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(applyV2OK());

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        const opts = mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0][2] as { sessionID: string };
        expect(opts.sessionID).toBe('');
    });

    it('direct YAML Apply for v2 inventory.workspace preview works without an open session', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2InventoryImportedPreview());
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({ preview: { ok: true, errors: [], warnings: [], summary: {} }, applied: true, charIndex: 0, appliedFields: ['items'], skippedFields: [] });

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const applyBtn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(applyBtn);
        });

        await waitFor(() => expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1));
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({ direct: true, sessionID: '' });
        await waitFor(() => expect(screen.queryByTestId('import-preview-modal')).not.toBeInTheDocument());
    });

    it('direct YAML Apply for v2 inventory.workspace preview WITH session forwards sessionID', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(v2InventoryImportedPreview());
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OK());

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const applyBtn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(applyBtn);
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const opts = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2] as { sessionID: string };
        expect(opts.sessionID).toBe(ACTIVE_SESSION_ID);
    });

    it('Apply with overrides on a mutated JSON that nominates inventory.workspace needs no session', async () => {
        const mutated = JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: { 'inventory.workspace': true, profile: { level: true } },
            sections: { profile: { level: 99 }, 'inventory.workspace': { inventoryItems: [], storageItems: [] } },
        });
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            v2InventoryImportedPreview({
                selectedSections: ['profile', 'inventory.workspace'],
                canonical: mutated,
            }),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({ preview: { ok: true, errors: [], warnings: [], summary: {} }, applied: true, charIndex: 0, appliedFields: ['items'], skippedFields: [] });

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const overridesBtn = await screen.findByTestId('import-preview-apply-v2-overrides');
        await act(async () => {
            fireEvent.click(overridesBtn);
        });
        await screen.findByTestId('apply-overrides-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1));
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({ direct: true, sessionID: '' });
    });

    it('Apply with overrides on a mutated JSON without inventory.workspace proceeds without session', async () => {
        const mutated = JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: { profile: { level: true } },
            sections: { profile: { level: 75 } },
        });
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            v2InventoryImportedPreview({
                selectedSections: ['profile'],
                canonical: mutated,
            }),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OK({ appliedFields: ['profile.level'] }));

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const overridesBtn = await screen.findByTestId('import-preview-apply-v2-overrides');
        await act(async () => {
            fireEvent.click(overridesBtn);
        });
        await screen.findByTestId('apply-overrides-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const opts = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2] as { sessionID: string };
        expect(opts.sessionID).toBe('');
    });

    it('Apply with overrides on a profile-only mutated JSON is refused only for unsaved Sort Order changes', async () => {
        const mutated = JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: { profile: { level: true } },
            sections: { profile: { level: 75 } },
        });
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            v2InventoryImportedPreview({
                selectedSections: ['profile'],
                canonical: mutated,
            }),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-conflict' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(refusedForUnsavedSortOrder());
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const overridesBtn = await screen.findByTestId('import-preview-apply-v2-overrides');
        await act(async () => {
            fireEvent.click(overridesBtn);
        });
        await screen.findByTestId('apply-overrides-modal');
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => expect(unsavedReasonShown(toastError)).toBe(true));
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({ direct: true });
        expect(screen.getByTestId('apply-overrides-modal')).toBeInTheDocument();
    });
});

// Phase 7a.2 — runtime weapon level override threaded through the v2
// Apply with overrides flow. The override is built inside the
// ApplyOverridesModal's WeaponLevelOverridePanel and travels as the
// weaponLevelOverride field of ApplyTemplateV2Options — NEVER inside the
// canonical JSON. The Phase 7a session gating still wins, so the override
// is never sent when the inventory.workspace path is blocked by a missing
// session.
describe('TemplatesShellModal — Phase 7a.2 v2 weapon level override', () => {
    const ACTIVE_SESSION_ID = 'ses-7a2-active';

    const inventoryCanonical = JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: { 'inventory.workspace': { all: true } },
        sections: {
            'inventory.workspace': {
                inventoryItems: [
                    { baseItemID: 0x000F4240, quantity: 1, container: 'inventory', position: 0 },
                ],
                storageItems: [],
            },
        },
    });

    const mixedCanonical = JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: {
            profile: { level: true },
            stats: { vigor: true },
            'inventory.workspace': { all: true },
        },
        sections: {
            profile: { level: 50 },
            stats: { vigor: 25 },
            'inventory.workspace': {
                inventoryItems: [
                    { baseItemID: 0x000F4240, quantity: 1, container: 'inventory', position: 0 },
                ],
                storageItems: [],
            },
        },
    });

    function importedPreview(canonical: string, selectedSections: string[]) {
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 1,
                    storageItems: 0,
                    weapons: 1,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections,
                    profileFieldsPresent: selectedSections.includes('profile') ? ['level'] : [],
                    statFieldsPresent: selectedSections.includes('stats') ? ['vigor'] : [],
                },
            },
            json: canonical,
            path: '/fake/inv.yaml',
        };
    }

    function applyV2OK(extra: Partial<Record<string, unknown>> = {}) {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 0,
            appliedFields: ['inventory.workspace'],
            skippedFields: [],
            inventoryItemsApplied: 1,
            storageItemsApplied: 0,
            ...extra,
        };
    }

    it('Apply with overrides on an inventory.workspace template + filled weapon override forwards weaponLevelOverride', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            importedPreview(inventoryCanonical, ['inventory.workspace']),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OK());

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        expect(screen.getByTestId('apply-overrides-weapon-panel')).toBeInTheDocument();

        fireEvent.click(screen.getByTestId('apply-overrides-weapon-enabled'));
        fireEvent.change(screen.getByTestId('apply-overrides-weapon-standard'), {
            target: { value: '25' },
        });
        fireEvent.change(screen.getByTestId('apply-overrides-weapon-somber'), {
            target: { value: '10' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const opts = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2] as {
            mode: string;
            sessionID: string;
            weaponLevelOverride?: { enabled: boolean; standardLevel?: number; somberLevel?: number };
        };
        expect(opts.mode).toBe('append');
        expect(opts.sessionID).toBe(ACTIVE_SESSION_ID);
        expect(opts.weaponLevelOverride).toEqual({
            enabled: true,
            standardLevel: 25,
            somberLevel: 10,
        });
        // Canonical JSON must still nominate inventory.workspace; the
        // override does NOT bleed into it.
        const parsed = JSON.parse(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][1] as string);
        expect(parsed.selection['inventory.workspace']).toBeDefined();
    });

    it('Apply with overrides on an inventory.workspace template + untouched weapon panel sends undefined weaponLevelOverride', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            importedPreview(inventoryCanonical, ['inventory.workspace']),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(applyV2OK());

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        // do not touch the weapon panel
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const opts = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2] as {
            weaponLevelOverride?: unknown;
        };
        expect(opts.weaponLevelOverride).toBeUndefined();
    });

    it('Apply with overrides on a mixed template forwards both mutated profile/stats JSON and weaponLevelOverride', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            importedPreview(mixedCanonical, ['profile', 'stats', 'inventory.workspace']),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            applyV2OK({ appliedFields: ['profile.level', 'stats.vigor', 'inventory.workspace'] }),
        );

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        // mutate stats.vigor
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        // enable weapon override
        fireEvent.click(screen.getByTestId('apply-overrides-weapon-enabled'));
        fireEvent.change(screen.getByTestId('apply-overrides-weapon-standard'), {
            target: { value: '20' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        const parsed = JSON.parse(call[1] as string);
        expect(parsed.sections.profile?.level).toBeUndefined();
        expect(parsed.sections.stats.vigor).toBe(40);
        const opts = call[2] as {
            sessionID: string;
            weaponLevelOverride?: { enabled: boolean; standardLevel?: number };
            deriveLevelFromStats?: boolean;
        };
        expect(opts.sessionID).toBe(ACTIVE_SESSION_ID);
        expect(opts.weaponLevelOverride).toEqual({ enabled: true, standardLevel: 20 });
        expect(opts.deriveLevelFromStats).toBe(true);
    });

    it('fast library Apply (no overrides modal) never sends weaponLevelOverride', async () => {
        const v2InvEntry = {
            id: 'tpl-7a2-fast',
            name: 'Fast inventory',
            description: '',
            tags: [],
            filename: 'tpl-7a2-fast.json',
            createdAt: '2026-05-01T10:00:00Z',
            updatedAt: '2026-05-10T12:00:00Z',
            inventoryItems: 1,
            storageItems: 0,
            warnings: 0,
            version: 2,
            selectedSections: ['inventory.workspace'],
        };
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2InvEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(applyV2OK());

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });

        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        const opts = mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0][2] as {
            weaponLevelOverride?: unknown;
        };
        expect(opts.weaponLevelOverride).toBeUndefined();
    });

    it('invalid weapon override blocks the Apply button and never calls the backend', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            importedPreview(inventoryCanonical, ['inventory.workspace']),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: ACTIVE_SESSION_ID });

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        // enable + leave both empty → invalid
        fireEvent.click(screen.getByTestId('apply-overrides-weapon-enabled'));
        expect(screen.getByTestId('apply-overrides-weapon-error')).toBeInTheDocument();
        const applyBtn = screen.getByTestId('apply-overrides-apply');
        expect(applyBtn).toBeDisabled();
        await act(async () => {
            fireEvent.click(applyBtn);
        });
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).not.toHaveBeenCalled();
    });

    it('the weapon override reaches the binding without an open session', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            importedPreview(inventoryCanonical, ['inventory.workspace']),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({ preview: { ok: true, errors: [], warnings: [], summary: {} }, applied: true, charIndex: 0, appliedFields: ['items'], skippedFields: [] });

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2-overrides'));
        });
        await screen.findByTestId('apply-overrides-modal');
        fireEvent.click(screen.getByTestId('apply-overrides-weapon-enabled'));
        fireEvent.change(screen.getByTestId('apply-overrides-weapon-standard'), {
            target: { value: '15' },
        });
        await act(async () => {
            fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        });

        await waitFor(() => expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1));
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({ direct: true, sessionID: '' });
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2].weaponLevelOverride).toMatchObject({ enabled: true, standardLevel: 15 });
    });
});

// Phase 7b.1 — v2 sections.equipment apply through the existing library +
// canonical-JSON Apply path. Equipment-only templates do NOT require an
// active Inventory Edit Session; the equipment + inventory.workspace
// combo is hard-rejected at backend preview time and surfaces as a normal
// preview error inside the existing modal.
describe('TemplatesShellModal — Phase 7b.1 v2 equipment apply', () => {
    const v2EquipmentEntry = {
        id: 'tpl-v2-equipment',
        name: 'V2 Equipment Loadout',
        description: 'equip slots only',
        tags: [],
        filename: 'tpl-v2-equipment.json',
        createdAt: '2026-06-01T10:00:00Z',
        updatedAt: '2026-06-01T12:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['equipment'],
    };

    function applyV2EquipmentOK() {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 0,
            appliedFields: ['equipment'],
            skippedFields: [],
            inventoryItemsApplied: 0,
            storageItemsApplied: 0,
            equipmentSlotsApplied: 1,
        };
    }

    it('library Apply for equipment-only entry does not require an active session', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2EquipmentEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(applyV2EquipmentOK());
        const onCharacterTemplateApplied = vi.fn();

        render(
            <TemplatesShellModal
                onClose={vi.fn()}
                charIndex={0}
                saveLoaded
                onCharacterTemplateApplied={onCharacterTemplateApplied}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0];
        // sessionID should be the empty string — equipment apply ignores it.
        expect((call[2] as { sessionID?: string }).sessionID).toBe('');
        expect(onCharacterTemplateApplied).toHaveBeenCalledWith(0);
    });

    it('library Apply for equipment-only entry is refused only for unsaved Sort Order changes', async () => {
        const activeSessionID = 'ses-eq-active';
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2EquipmentEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: activeSessionID });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(refusedForUnsavedSortOrder());
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => expect(unsavedReasonShown(toastError)).toBe(true));
        expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mock.calls[0][2]).toMatchObject({ direct: true });
    });

    it('library Apply for equipment-only entry surfaces the apply error toast when the backend rejects', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2EquipmentEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue({
            preview: {
                ok: false,
                errors: [
                    { severity: 'error', code: 'equipment_slot_invalid', message: 'equipment write rolled back' },
                ],
                warnings: [],
                summary: {},
            },
            applied: false,
            charIndex: 0,
        });
        const { default: toast } = await import('../../../lib/toast');
        const toastError = (toast as unknown as { error: ReturnType<typeof vi.fn> }).error;
        toastError.mockClear();

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(toastError).toHaveBeenCalled();
        });
        const msgs = toastError.mock.calls.map(c => c[0] as string);
        expect(msgs.some(m => /equipment write rolled back/i.test(m))).toBe(true);
    });
});

describe('TemplatesShellModal — Phase 8D.2 items apply', () => {
    // canonicalJSON for an items-only template; selection nominates the
    // items section so the shell triggers the items-apply gate (session
    // lookup + explicit addMissing injection + result modal).
    function itemsCanonical(extra: Record<string, unknown> = {}) {
        return JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: { items: { all: true } },
            sections: {
                items: [
                    { entryID: 'i_1', itemID: 1, quantity: 1, location: 'inventory' },
                ],
            },
            ...extra,
        });
    }

    function itemsPreview(canonical: string, summaryOverrides: Record<string, unknown> = {}) {
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['items'],
                    profileFieldsPresent: [],
                    itemsEntries: 1,
                    inventoryLayoutCount: 0,
                    storageLayoutCount: 0,
                    ...summaryOverrides,
                },
            },
            json: canonical,
            path: '/fake/items.yaml',
        };
    }

    function itemsApplyResultOK(extra: Partial<Record<string, unknown>> = {}) {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 0,
            appliedFields: ['items.i_1'],
            skippedFields: [],
            inventoryItemsApplied: 1,
            storageItemsApplied: 0,
            ...extra,
        };
    }

    it('items-only imported preview applies without an active session', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(itemsApplyResultOK());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1));
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({ direct: true, sessionID: '' });
    });

    it('items-only imported preview with an active session injects applyOptions.items.mode=addMissing onto the wire', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(itemsApplyResultOK());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        const payload = JSON.parse(call[1] as string);
        expect(payload?.applyOptions?.items?.mode).toBe('addMissing');
        expect((call[2] as { sessionID: string }).sessionID).toBe('ses-1');
    });

    it('items-only apply opens the result modal with the added counts after success', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            itemsApplyResultOK({ inventoryItemsApplied: 4, storageItemsApplied: 2 }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        const modal = await screen.findByTestId('items-apply-result-modal');
        expect(modal).toBeInTheDocument();
        expect(screen.getByTestId('items-apply-result-inv-added')).toHaveTextContent('4');
        expect(screen.getByTestId('items-apply-result-sto-added')).toHaveTextContent('2');
    });

    it('result modal renders backend warnings: already-present, unsupported category, layout-ignored, weapon override', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            itemsApplyResultOK({
                preview: {
                    ok: true,
                    errors: [],
                    warnings: [
                        { severity: 'warning', code: 'items_already_present', message: 'i_1 already present (uid=abc)' },
                        { severity: 'warning', code: 'unsupported_category', message: 'i_99 category 0xff unsupported' },
                        { severity: 'warning', code: 'items_layout_ignored', message: 'inventoryLayout dropped in Phase 8D.2' },
                        { severity: 'warning', code: 'weapon_level_clamped', message: 'i_2 standard +30 clamped to +25' },
                    ],
                    summary: {},
                },
            }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await screen.findByTestId('items-apply-result-modal');
        expect(screen.getByTestId('items-apply-result-already-present')).toHaveTextContent(/already present/i);
        expect(screen.getByTestId('items-apply-result-unsupported-category')).toHaveTextContent(/unsupported/i);
        expect(screen.getByTestId('items-apply-result-layout-ignored')).toHaveTextContent(/inventoryLayout/i);
        expect(screen.getByTestId('items-apply-result-weapon-warnings')).toHaveTextContent(/clamped/i);
    });

    it('result modal close button dismisses the modal', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(itemsApplyResultOK());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await screen.findByTestId('items-apply-result-modal');
        fireEvent.click(screen.getByTestId('items-apply-result-close'));
        await waitFor(() => {
            expect(screen.queryByTestId('items-apply-result-modal')).not.toBeInTheDocument();
        });
    });

    it('result modal closes on Escape without closing the underlying Templates shell', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(itemsApplyResultOK());
        const onClose = vi.fn();
        render(<TemplatesShellModal onClose={onClose} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2'));
        });
        const resultModal = await screen.findByTestId('items-apply-result-modal');
        fireEvent.keyDown(resultModal, { key: 'Escape' });
        await waitFor(() => {
            expect(screen.queryByTestId('items-apply-result-modal')).not.toBeInTheDocument();
        });
        expect(screen.getByTestId('template-library-modal')).toBeInTheDocument();
        expect(onClose).not.toHaveBeenCalled();
    });

    it('profile/stats-only apply does NOT open the items result modal', async () => {
        const profileOnlyCanonical = JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: { sections: { profile: { level: true } } },
            sections: { profile: { level: 100 } },
        });
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue({
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['profile'],
                    profileFieldsPresent: ['level'],
                },
            },
            json: profileOnlyCanonical,
            path: '/fake/profile.yaml',
        });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(itemsApplyResultOK());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        expect(screen.queryByTestId('items-apply-result-modal')).not.toBeInTheDocument();
    });

    it('Phase 8D.3 — library items entry routes through PreviewBuildTemplateFromLibrary + JSON apply with explicit addMissing', async () => {
        const v2ItemsLibraryEntry = {
            id: 'tpl-v2-items',
            name: 'V2 Items',
            description: 'items-only',
            tags: [],
            filename: 'tpl-v2-items.json',
            createdAt: '2026-06-08T12:00:00Z',
            updatedAt: '2026-06-08T12:00:00Z',
            inventoryItems: 0,
            storageItems: 0,
            warnings: 0,
            version: 2,
            selectedSections: ['items'],
        };
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ItemsLibraryEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-7' });
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: {} },
            json: itemsCanonical(),
            path: 'tpl-v2-items',
        });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            itemsApplyResultOK({ inventoryItemsApplied: 3 }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        // Library entries bearing items now route via the JSON apply
        // path so applyOptions.items.mode=addMissing rides the wire,
        // matching the imported preview + overrides apply paths.
        expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).not.toHaveBeenCalled();
        expect(mocks.PreviewBuildTemplateFromLibrary).toHaveBeenCalledWith('tpl-v2-items');
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        const payload = JSON.parse(call[1] as string);
        expect(payload?.applyOptions?.items?.mode).toBe('addMissing');
        expect((call[2] as { sessionID: string }).sessionID).toBe('ses-7');
        await screen.findByTestId('items-apply-result-modal');
        expect(screen.getByTestId('items-apply-result-inv-added')).toHaveTextContent('3');
    });

    it('Phase 8D.3 — library entry without items stays on the FromLibrary apply path (no JSON round-trip)', async () => {
        const v2EquipmentEntry = {
            id: 'tpl-v2-equip',
            name: 'V2 Equipment',
            description: 'equipment-only',
            tags: [],
            filename: 'tpl-v2-equip.json',
            createdAt: '2026-06-08T12:00:00Z',
            updatedAt: '2026-06-08T12:00:00Z',
            inventoryItems: 0,
            storageItems: 0,
            warnings: 0,
            version: 2,
            selectedSections: ['equipment'],
        };
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2EquipmentEntry]);
        // No open workspace: an equipment-only entry does not need one and
        // (post session-conflict gate) must not have one open either.
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(itemsApplyResultOK());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).toHaveBeenCalledTimes(1);
        });
        // Non-items entries do not need explicit addMissing injection
        // so the JSON round-trip is skipped.
        expect(mocks.PreviewBuildTemplateFromLibrary).not.toHaveBeenCalled();
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).not.toHaveBeenCalled();
    });

    it('equipment-only partial apply opens a visible report for missing exact variants', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([{
            id: 'tpl-v2-equip-warning',
            name: 'Equipment loadout',
            description: 'equipment-only',
            tags: [],
            filename: 'tpl-v2-equip-warning.json',
            createdAt: '2026-06-08T12:00:00Z',
            updatedAt: '2026-06-08T12:00:00Z',
            inventoryItems: 0,
            storageItems: 0,
            warnings: 0,
            version: 2,
            selectedSections: ['equipment'],
        }]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2FromLibraryToCharacter.mockResolvedValue(
            itemsApplyResultOK({
                preview: {
                    ok: true,
                    errors: [],
                    warnings: [{
                        severity: 'warning',
                        code: 'equipment_item_not_in_inventory',
                        container: 'weaponRightHand1',
                        message: 'requested upgrade +0; owned same-item variant: upgrade +25; slot skipped',
                    }],
                    summary: {},
                },
            }),
        );

        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });

        await screen.findByTestId('items-apply-result-modal');
        const missingEquipment = screen.getByTestId('items-apply-result-equipment-missing');
        expect(missingEquipment).toHaveTextContent(/upgrade \+0/i);
        expect(missingEquipment).toHaveTextContent(/upgrade \+25/i);
        expect(missingEquipment).toHaveClass('bg-amber-500/10');
        const warningItem = missingEquipment.querySelector('li');
        expect(warningItem).toHaveClass('text-foreground');
        expect(warningItem).not.toHaveClass('text-amber-100');
        expect(screen.queryByTestId('items-apply-result-inv-added')).not.toBeInTheDocument();
        expect(screen.queryByTestId('items-apply-result-sto-added')).not.toBeInTheDocument();
    });

    it('Phase 8D.3 — result modal collapses warning groups beyond the first 5 entries with a "+ N more (total: X)" line', async () => {
        const manyAlreadyPresent = Array.from({ length: 8 }).map((_, i) => ({
            severity: 'warning',
            code: 'items_already_present',
            container: i % 2 === 0 ? 'inventory' : 'storage',
            message: `entry "i_${i}" already present (uid=u${i})`,
        }));
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            itemsApplyResultOK({
                preview: {
                    ok: true,
                    errors: [],
                    warnings: manyAlreadyPresent,
                    summary: {},
                },
            }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await screen.findByTestId('items-apply-result-modal');
        const section = screen.getByTestId('items-apply-result-already-present');
        expect(section).toHaveTextContent(/already present.*\(8\)/i);
        const more = screen.getByTestId('items-apply-result-already-present-more');
        expect(more).toHaveTextContent(/\+ 3 more.*total: 8/);
    });

    it('Phase 8D.3 — template override ignored warnings stay non-spammy: grouped count + first 5', async () => {
        const manyOverrideIgnored = Array.from({ length: 12 }).map((_, i) => ({
            severity: 'warning',
            code: 'items_template_override_ignored',
            message: `applyOptions.weaponLevelOverride ignored (entry i_${i})`,
        }));
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            itemsApplyResultOK({
                preview: {
                    ok: true,
                    errors: [],
                    warnings: manyOverrideIgnored,
                    summary: {},
                },
            }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await screen.findByTestId('items-apply-result-modal');
        const section = screen.getByTestId('items-apply-result-template-override-ignored');
        expect(section).toHaveTextContent(/Template weapon override ignored.*\(12\)/i);
        const more = screen.getByTestId('items-apply-result-template-override-ignored-more');
        expect(more).toHaveTextContent(/\+ 7 more.*total: 12/);
    });

    it('Phase 8D.3 — layout-ignored warning group is marked as informational (data-warning-severity="info"), not as an error', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(itemsPreview(itemsCanonical()));
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-1' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            itemsApplyResultOK({
                preview: {
                    ok: true,
                    errors: [],
                    warnings: [
                        { severity: 'warning', code: 'items_layout_ignored', message: 'inventoryLayout dropped (Phase 8D.2)' },
                        { severity: 'warning', code: 'items_layout_ignored', message: 'storageLayout dropped (Phase 8D.2)' },
                    ],
                    summary: {},
                },
            }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await screen.findByTestId('items-apply-result-modal');
        const layout = screen.getByTestId('items-apply-result-layout-ignored');
        expect(layout).toHaveAttribute('data-warning-severity', 'info');
        expect(layout).toHaveTextContent(/Layout ignored/i);
    });
});

describe('TemplatesShellModal — Phase 8E.2 layout apply', () => {
    function layoutOnlyCanonical() {
        return JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: { inventoryLayout: { all: true }, storageLayout: { all: true } },
            sections: {
                inventoryLayout: { entries: [{ entryID: 'i_1', position: 0 }] },
                storageLayout: { entries: [{ entryID: 's_1', position: 0 }] },
            },
        });
    }

    function itemsPlusLayoutCanonical() {
        return JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: {
                items: { all: true },
                inventoryLayout: { all: true },
            },
            sections: {
                items: [
                    { entryID: 'i_1', itemID: 1, quantity: 1, location: 'inventory' },
                ],
                inventoryLayout: { entries: [{ entryID: 'i_1', position: 0 }] },
            },
        });
    }

    function layoutPreview(canonical: string, summaryOverrides: Record<string, unknown> = {}) {
        return {
            report: {
                ok: true,
                errors: [],
                warnings: [],
                summary: {
                    inventoryItems: 0,
                    storageItems: 0,
                    weapons: 0,
                    armor: 0,
                    talismans: 0,
                    stackables: 0,
                    aowAssignments: 0,
                    version: 2,
                    selectedSections: ['inventoryLayout', 'storageLayout'],
                    profileFieldsPresent: [],
                    itemsEntries: 0,
                    inventoryLayoutCount: 1,
                    storageLayoutCount: 1,
                    ...summaryOverrides,
                },
            },
            json: canonical,
            path: '/fake/layout.yaml',
        };
    }

    function layoutApplyResultOK(extra: Partial<Record<string, unknown>> = {}) {
        return {
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            applied: true,
            charIndex: 0,
            appliedFields: ['inventoryLayout', 'storageLayout'],
            skippedFields: [],
            inventoryItemsApplied: 0,
            storageItemsApplied: 0,
            equipmentSlotsApplied: 0,
            spellSlotsApplied: 0,
            layoutInventoryEntriesApplied: 2,
            layoutStorageEntriesApplied: 1,
            layoutInventoryEntriesMissing: 1,
            layoutStorageEntriesMissing: 0,
            layoutInventoryExtrasPreserved: 3,
            layoutStorageExtrasPreserved: 0,
            ...extra,
        };
    }

    it('layout-only imported preview applies without an active session', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            layoutPreview(layoutOnlyCanonical()),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue({ preview: { ok: true, errors: [], warnings: [], summary: {} }, applied: true, charIndex: 0, appliedFields: ['items'], skippedFields: [] });
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1));
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({ direct: true, sessionID: '' });
    });

    it('layout-only imported preview with an active session injects applyOptions.{inventory,storage}Layout.mode=reorderOnly onto the wire and opens the result modal', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            layoutPreview(layoutOnlyCanonical()),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-layout' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(layoutApplyResultOK());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        const payload = JSON.parse(call[1] as string);
        expect(payload?.applyOptions?.inventoryLayout?.mode).toBe('reorderOnly');
        expect(payload?.applyOptions?.storageLayout?.mode).toBe('reorderOnly');
        // No append/replace mode ever leaves the UI.
        expect(payload?.applyOptions?.inventoryLayout?.mode).not.toBe('append');
        expect(payload?.applyOptions?.storageLayout?.mode).not.toBe('replace');
        expect((call[2] as { sessionID: string }).sessionID).toBe('ses-layout');
        const modal = await screen.findByTestId('items-apply-result-modal');
        expect(modal).toBeInTheDocument();
        expect(screen.getByTestId('items-apply-result-layout-counters')).toBeInTheDocument();
        expect(screen.getByTestId('items-apply-result-layout-inv-applied')).toHaveTextContent('2');
        expect(screen.getByTestId('items-apply-result-layout-sto-applied')).toHaveTextContent('1');
        expect(screen.getByTestId('items-apply-result-layout-inv-missing')).toHaveTextContent('1');
        expect(screen.getByTestId('items-apply-result-layout-inv-extras')).toHaveTextContent('3');
    });

    it('items + layout imported preview injects both items.mode=addMissing and layout reorderOnly modes on the wire', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            layoutPreview(itemsPlusLayoutCanonical(), {
                selectedSections: ['items', 'inventoryLayout'],
                itemsEntries: 1,
                inventoryLayoutCount: 1,
                storageLayoutCount: 0,
            }),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-mix' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            layoutApplyResultOK({ inventoryItemsApplied: 1 }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        const btn = await screen.findByTestId('import-preview-apply-v2');
        await act(async () => {
            fireEvent.click(btn);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        const payload = JSON.parse(
            mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][1] as string,
        );
        expect(payload?.applyOptions?.items?.mode).toBe('addMissing');
        expect(payload?.applyOptions?.inventoryLayout?.mode).toBe('reorderOnly');
    });

    it('library layout-bearing entry routes through PreviewBuildTemplateFromLibrary + JSON apply with explicit reorderOnly', async () => {
        const v2LayoutEntry = {
            id: 'tpl-v2-layout',
            name: 'V2 Layout',
            description: 'layout-only',
            tags: [],
            filename: 'tpl-v2-layout.json',
            createdAt: '2026-06-08T12:00:00Z',
            updatedAt: '2026-06-08T12:00:00Z',
            inventoryItems: 0,
            storageItems: 0,
            warnings: 0,
            version: 2,
            selectedSections: ['inventoryLayout', 'storageLayout'],
        };
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LayoutEntry]);
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-lib-layout' });
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: {} },
            json: layoutOnlyCanonical(),
            path: 'tpl-v2-layout',
        });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(layoutApplyResultOK());
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON).toHaveBeenCalledTimes(1);
        });
        // Layout-bearing library entries route via JSON apply so explicit
        // reorderOnly rides the wire — mirroring the items routing.
        expect(mocks.ApplyBuildTemplateV2FromLibraryToCharacter).not.toHaveBeenCalled();
        expect(mocks.PreviewBuildTemplateFromLibrary).toHaveBeenCalledWith('tpl-v2-layout');
        const call = mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0];
        const payload = JSON.parse(call[1] as string);
        expect(payload?.applyOptions?.inventoryLayout?.mode).toBe('reorderOnly');
        expect(payload?.applyOptions?.storageLayout?.mode).toBe('reorderOnly');
        expect((call[2] as { sessionID: string }).sessionID).toBe('ses-lib-layout');
        await screen.findByTestId('items-apply-result-modal');
        expect(screen.getByTestId('items-apply-result-layout-counters')).toBeInTheDocument();
    });

    it('result modal groups layout warning codes: missing / ambiguous / sparse-normalized / extras-preserved / mode-unsupported', async () => {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(
            layoutPreview(layoutOnlyCanonical()),
        );
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-warn' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            layoutApplyResultOK({
                preview: {
                    ok: true,
                    errors: [],
                    warnings: [
                        { severity: 'warning', code: 'layout_entry_missing', message: 'entry i_X not found' },
                        { severity: 'warning', code: 'layout_entry_ambiguous', message: 'entry i_Y matched 2 live items' },
                        { severity: 'warning', code: 'layout_sparse_normalized', message: 'sparse positions normalized' },
                        { severity: 'warning', code: 'layout_extra_items_preserved', message: '3 extras appended' },
                        { severity: 'warning', code: 'layout_mode_unsupported', message: 'append mode skipped' },
                    ],
                    summary: {},
                },
            }),
        );
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await act(async () => {
            fireEvent.click(await screen.findByTestId('import-preview-apply-v2'));
        });
        await screen.findByTestId('items-apply-result-modal');
        expect(screen.getByTestId('items-apply-result-layout-missing')).toHaveTextContent(/missing/i);
        expect(screen.getByTestId('items-apply-result-layout-ambiguous')).toHaveTextContent(/ambiguous/i);
        expect(screen.getByTestId('items-apply-result-layout-sparse')).toHaveTextContent(/normalized/i);
        expect(screen.getByTestId('items-apply-result-layout-extras')).toHaveTextContent(/preserved|appended/i);
        expect(screen.getByTestId('items-apply-result-layout-mode-unsupported')).toHaveTextContent(/unsupported/i);
        // All five layout warning groups are informational, not fatal.
        for (const id of [
            'items-apply-result-layout-missing',
            'items-apply-result-layout-ambiguous',
            'items-apply-result-layout-sparse',
            'items-apply-result-layout-extras',
            'items-apply-result-layout-mode-unsupported',
        ]) {
            expect(screen.getByTestId(id)).toHaveAttribute('data-warning-severity', 'info');
        }
    });
});
