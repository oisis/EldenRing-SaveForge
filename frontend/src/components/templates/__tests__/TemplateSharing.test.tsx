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
import toast from '../../../lib/toast';
import { CreateTemplateV2Modal } from '../CreateTemplateV2Modal';
import { ItemsApplyMode } from '../ItemsApplyMode';
import { TemplatesShellModal } from '../TemplatesShellModal';

const mocks = App as unknown as Record<string, ReturnType<typeof vi.fn>>;

const okReport = (summary: Record<string, unknown> = {}) => ({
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
        ...summary,
    },
});

const appliedResult = (extra: Record<string, unknown> = {}) => ({
    preview: { ok: true, errors: [], warnings: [], summary: {} },
    applied: true,
    charIndex: 0,
    appliedFields: ['items'],
    skippedFields: [],
    inventoryItemsApplied: 1,
    storageItemsApplied: 0,
    itemsRemoved: 0,
    ...extra,
});

function wholeBuildPreview(sections: string[]) {
    return {
        report: okReport({ selectedSections: sections, itemsEntries: 1 }),
        json: JSON.stringify({
            schema: 'saveforge.build-template',
            version: 2,
            selection: Object.fromEntries(sections.map(s => [s, true])),
            sections: { items: { entries: [] } },
        }),
        path: '/fake/build.yaml',
    };
}

beforeEach(() => {
    Object.values(mocks).forEach(m => typeof m?.mockReset === 'function' && m.mockReset());
    mocks.ListBuildTemplateLibrary.mockResolvedValue([]);
    mocks.GetBuildTemplateLibraryPath.mockResolvedValue('/fake');
    mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: false, sessionID: '' });
});

afterEach(() => vi.clearAllMocks());

describe('Create template: what to share', () => {
    async function previewAfter(clicks: string[]) {
        mocks.PreviewBuildTemplateV2FromCharacter.mockResolvedValue({ report: okReport(), json: '{}' });
        render(<CreateTemplateV2Modal charIndex={3} onClose={vi.fn()} onSaved={vi.fn()} onError={vi.fn()} />);
        for (const id of clicks) fireEvent.click(screen.getByTestId(id));
        await act(async () => {
            fireEvent.click(screen.getByTestId('create-template-v2-preview'));
        });
        const [charIndex, selection, opts] = mocks.PreviewBuildTemplateV2FromCharacter.mock.calls[0];
        expect(charIndex).toBe(3);
        return { selection: JSON.parse(selection), opts };
    }

    it('Whole character takes everything except the name', async () => {
        const { selection, opts } = await previewAfter(['create-template-v2-preset-character']);
        expect(selection).toMatchObject({
            items: true,
            inventoryLayout: true,
            storageLayout: true,
            equipment: true,
            spells: true,
            quickSlots: true,
        });
        expect(selection.profile).toMatchObject({ level: true, memoryStones: true, talismanSlots: true });
        expect(selection.profile).not.toHaveProperty('name');
        expect(Object.keys(selection.stats)).toHaveLength(8);
        expect(opts).toMatchObject({ itemScope: 'all', skipKeyItems: false });
    });

    it.each([
        ['inventory', { items: true, inventoryLayout: true }, 'inventory'],
        ['storage', { items: true, storageLayout: true }, 'storage'],
    ])('%s takes one container with its order and nothing else', async (preset, want, scope) => {
        const { selection, opts } = await previewAfter([
            'create-template-v2-preset-character',
            `create-template-v2-preset-${preset}`,
        ]);
        expect(selection).toEqual(want);
        expect(opts.itemScope).toBe(scope);
    });

    it('Equipped build takes the items in use without any container order', async () => {
        const { selection, opts } = await previewAfter(['create-template-v2-preset-build']);
        expect(selection).toMatchObject({ items: true, equipment: true, spells: true, quickSlots: true });
        expect(selection).not.toHaveProperty('inventoryLayout');
        expect(selection).not.toHaveProperty('storageLayout');
        expect(selection).not.toHaveProperty('profile');
        expect(opts.itemScope).toBe('equipped');
    });

    it('sends no item options when items are not part of the template', async () => {
        const { selection, opts } = await previewAfter(['create-template-v2-equipment']);
        expect(selection).toEqual({ equipment: true });
        expect(opts.itemScope).toBeUndefined();
    });

    it('Equipment and Items can be shared together', async () => {
        const { selection } = await previewAfter(['create-template-v2-equipment', 'create-template-v2-items']);
        expect(selection).toMatchObject({ equipment: true, items: true });
    });
});

describe('ItemsApplyMode', () => {
    it.each([
        [['items', 'inventoryLayout'], 'Replace the inventory'],
        [['items', 'storageLayout'], 'Replace the storage'],
        [['items', 'inventoryLayout', 'storageLayout'], 'Replace the inventory and storage'],
    ])('names exactly the containers it would replace: %j', (sections, label) => {
        render(<ItemsApplyMode sections={sections} replace={false} onChange={vi.fn()} />);
        expect(screen.getByText(label)).toBeInTheDocument();
        expect(screen.getByTestId('items-apply-mode-add')).toBeChecked();
    });

    it.each([[['items']], [['inventoryLayout']], [['profile', 'equipment']]])(
        'offers no replace when no whole container is described: %j',
        sections => {
            render(<ItemsApplyMode sections={sections} replace={false} onChange={vi.fn()} />);
            expect(screen.queryByTestId('items-apply-mode')).toBeNull();
        },
    );
});

describe('Applying a shared template', () => {
    async function importAndApply(sections: string[], beforeApply?: () => void) {
        mocks.PreviewBuildTemplateImportYAMLFromFile.mockResolvedValue(wholeBuildPreview(sections));
        const onApplied = vi.fn();
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded onCharacterTemplateApplied={onApplied} />);
        await act(async () => {
            fireEvent.click(screen.getByTestId('templates-shell-import-yaml'));
        });
        await screen.findByTestId('import-preview-apply-v2');
        beforeApply?.();
        await act(async () => {
            fireEvent.click(screen.getByTestId('import-preview-apply-v2'));
        });
        return onApplied;
    }

    it.each([[['items']], [['items', 'inventoryLayout', 'equipment']], [['inventory.workspace']]])(
        'needs no open Sort Order workspace: %j',
        async sections => {
            mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(appliedResult());
            const onApplied = await importAndApply(sections);
            await waitFor(() => expect(onApplied).toHaveBeenCalled());
            expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({
                direct: true,
                replaceItems: false,
            });
        },
    );

    it('replaces items only after the user picks it', async () => {
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(appliedResult({ itemsRemoved: 4 }));
        await importAndApply(['items', 'inventoryLayout'], () => {
            fireEvent.click(screen.getByTestId('items-apply-mode-replace'));
        });
        expect(mocks.ApplyBuildTemplateV2ToCharacterJSON.mock.calls[0][2]).toMatchObject({
            direct: true,
            replaceItems: true,
        });
    });

    it('shows why the backend refused and keeps the preview open', async () => {
        const toastError = toast.error as unknown as ReturnType<typeof vi.fn>;
        mocks.GetActiveInventoryEditSessionForCharacter.mockResolvedValue({ active: true, sessionID: 'ses-dirty' });
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            appliedResult({
                applied: false,
                preview: {
                    ok: false,
                    errors: [{ severity: 'error', code: 'structure_invalid', message: 'the Sort Order workspace has unsaved changes' }],
                    warnings: [],
                    summary: {},
                },
            }),
        );
        const onApplied = await importAndApply(['items']);
        const seen = () =>
            toastError.mock.calls.some(c => /unsaved changes/.test(String(c[0]))) ||
            screen.queryAllByText(/unsaved changes/).length > 0;
        await waitFor(() => expect(seen()).toBe(true));
        expect(onApplied).not.toHaveBeenCalled();
    });

    it('says so when the character already matches, and still shows the warnings', async () => {
        const toastError = toast.error as unknown as ReturnType<typeof vi.fn>;
        mocks.ApplyBuildTemplateV2ToCharacterJSON.mockResolvedValue(
            appliedResult({
                applied: false,
                preview: {
                    ok: true,
                    errors: [],
                    warnings: [{ severity: 'warning', code: 'item_not_applied', message: 'Mystery Item was skipped' }],
                    summary: {},
                },
            }),
        );
        const onApplied = await importAndApply(['items']);
        expect(await screen.findByText(/Mystery Item was skipped/)).toBeInTheDocument();
        expect((toast as unknown as ReturnType<typeof vi.fn>).mock.calls.some(c => /Nothing to change/.test(String(c[0])))).toBe(true);
        expect(toastError).not.toHaveBeenCalled();
        expect(onApplied).not.toHaveBeenCalled();
    });

    it.each([
        [['quickSlots'], false],
        [['somethingNewer'], true],
    ])('library Apply for %j: disabled=%s', async (selectedSections, disabled) => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([
            { id: 'a', name: 'Quick', filename: 'a.json', tags: [], version: 2, selectedSections },
        ]);
        render(<TemplatesShellModal onClose={vi.fn()} charIndex={0} saveLoaded />);
        const entry = await screen.findByTestId('library-entry');
        const apply = Array.from(entry.querySelectorAll('button')).find(b => b.textContent === 'Apply');
        expect(apply?.disabled).toBe(disabled);
    });
});
