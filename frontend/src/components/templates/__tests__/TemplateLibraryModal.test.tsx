import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

vi.mock('../../../../wailsjs/go/main/App', () => ({
    ListBuildTemplateLibrary: vi.fn(),
    PreviewBuildTemplateFromLibrary: vi.fn(),
    ApplyBuildTemplateFromLibrary: vi.fn(),
    DeleteBuildTemplateFromLibrary: vi.fn(),
    RenameBuildTemplateInLibrary: vi.fn(),
    RebuildBuildTemplateLibraryIndex: vi.fn(),
    GetBuildTemplateLibraryPath: vi.fn(),
}));

import * as App from '../../../../wailsjs/go/main/App';
import { TemplateLibraryModal } from '../TemplateLibraryModal';

const mocks = App as unknown as Record<string, ReturnType<typeof vi.fn>>;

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
    {
        id: 'tpl-2',
        name: 'Trade Fodder',
        description: '',
        tags: [],
        filename: 'trade-fodder-tpl-2.json',
        createdAt: '2026-04-20T09:00:00Z',
        updatedAt: '2026-04-20T09:00:00Z',
        inventoryItems: 0,
        storageItems: 50,
        warnings: 0,
    },
];

beforeEach(() => {
    Object.values(mocks).forEach(m => typeof m?.mockReset === 'function' && m.mockReset());
    mocks.ListBuildTemplateLibrary.mockResolvedValue(sampleEntries);
    mocks.GetBuildTemplateLibraryPath.mockResolvedValue('/tmp/library');
});

afterEach(() => {
    vi.clearAllMocks();
});

function defaultProps(overrides: Partial<Parameters<typeof TemplateLibraryModal>[0]> = {}) {
    return {
        sessionID: 'ses-test',
        onClose: vi.fn(),
        onApplied: vi.fn(),
        onError: vi.fn(),
        ...overrides,
    };
}

describe('TemplateLibraryModal — listing', () => {
    it('renders entries from ListBuildTemplateLibrary', async () => {
        render(<TemplateLibraryModal {...defaultProps()} />);
        await waitFor(() => {
            expect(mocks.ListBuildTemplateLibrary).toHaveBeenCalled();
        });
        const entries = await screen.findAllByTestId('library-entry');
        expect(entries).toHaveLength(2);
        expect(entries[0]).toHaveTextContent('RL150 Greatsword');
        expect(entries[1]).toHaveTextContent('Trade Fodder');
    });

    it('shows empty state when the library has no entries', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([]);
        render(<TemplateLibraryModal {...defaultProps()} />);
        expect(await screen.findByTestId('library-empty')).toBeInTheDocument();
    });

    it('routes list errors through onError', async () => {
        mocks.ListBuildTemplateLibrary.mockRejectedValue(new Error('disk gone'));
        const onError = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onError })} />);
        await waitFor(() => {
            expect(onError).toHaveBeenCalled();
        });
    });
});

describe('TemplateLibraryModal — Preview', () => {
    it('calls PreviewBuildTemplateFromLibrary and forwards via onPreviewed', async () => {
        mocks.PreviewBuildTemplateFromLibrary.mockResolvedValue({
            report: { ok: true, errors: [], warnings: [], summary: {} },
            json: '{}',
            path: 'tpl-1',
        });
        const onPreviewed = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onPreviewed })} />);
        const btns = await screen.findAllByTestId('library-preview');
        await act(async () => {
            fireEvent.click(btns[0]);
        });
        await waitFor(() => {
            expect(mocks.PreviewBuildTemplateFromLibrary).toHaveBeenCalledWith('tpl-1');
        });
        expect(onPreviewed).toHaveBeenCalled();
        const [arg0, arg1] = onPreviewed.mock.calls[0];
        expect(arg0.json).toBe('{}');
        expect(arg1.id).toBe('tpl-1');
    });
});

describe('TemplateLibraryModal — Apply', () => {
    it('calls ApplyBuildTemplateFromLibrary with mode=append', async () => {
        mocks.ApplyBuildTemplateFromLibrary.mockResolvedValue({
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            workspace: { sessionID: 'ses-test' },
            applied: true,
        });
        const onApplied = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onApplied })} />);
        const btns = await screen.findAllByTestId('library-apply');
        await act(async () => {
            fireEvent.click(btns[0]);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateFromLibrary).toHaveBeenCalled();
        });
        const call = mocks.ApplyBuildTemplateFromLibrary.mock.calls[0];
        expect(call[0]).toBe('ses-test');
        expect(call[1]).toBe('tpl-1');
        expect((call[2] as { mode: string }).mode).toBe('append');
        expect(onApplied).toHaveBeenCalled();
    });

    it('disables Apply when no sessionID is present', async () => {
        render(<TemplateLibraryModal {...defaultProps({ sessionID: '' })} />);
        const btns = await screen.findAllByTestId('library-apply');
        expect(btns[0]).toBeDisabled();
    });

    it('passes the Apply result to onApplied even when applied=false', async () => {
        mocks.ApplyBuildTemplateFromLibrary.mockResolvedValue({
            preview: { ok: false, errors: [{ code: 'capacity_exceeded' }], warnings: [], summary: {} },
            workspace: { sessionID: 'ses-test' },
            applied: false,
        });
        const onApplied = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onApplied })} />);
        const btns = await screen.findAllByTestId('library-apply');
        await act(async () => {
            fireEvent.click(btns[0]);
        });
        await waitFor(() => {
            expect(onApplied).toHaveBeenCalled();
        });
        const [result] = onApplied.mock.calls[0];
        expect(result.applied).toBe(false);
    });
});

describe('TemplateLibraryModal — Delete with confirm', () => {
    it('opens a confirm row before calling Delete', async () => {
        render(<TemplateLibraryModal {...defaultProps()} />);
        const btns = await screen.findAllByTestId('library-delete');
        fireEvent.click(btns[0]);
        expect(await screen.findByTestId('library-delete-confirm')).toBeInTheDocument();
        expect(mocks.DeleteBuildTemplateFromLibrary).not.toHaveBeenCalled();
    });

    it('calls Delete and refreshes the list when confirm is clicked', async () => {
        mocks.DeleteBuildTemplateFromLibrary.mockResolvedValue(undefined);
        mocks.ListBuildTemplateLibrary
            .mockResolvedValueOnce(sampleEntries)
            .mockResolvedValueOnce([sampleEntries[1]]);
        const onDeleted = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onDeleted })} />);
        const btns = await screen.findAllByTestId('library-delete');
        fireEvent.click(btns[0]);
        await act(async () => {
            fireEvent.click(await screen.findByTestId('library-delete-confirm-yes'));
        });
        await waitFor(() => {
            expect(mocks.DeleteBuildTemplateFromLibrary).toHaveBeenCalledWith('tpl-1');
        });
        expect(onDeleted).toHaveBeenCalledWith('tpl-1');
        await waitFor(() => {
            expect(mocks.ListBuildTemplateLibrary).toHaveBeenCalledTimes(2);
        });
    });
});

describe('TemplateLibraryModal — inline Rename', () => {
    it('opens the inline rename form and calls Rename on save', async () => {
        mocks.RenameBuildTemplateInLibrary.mockResolvedValue({
            ...sampleEntries[0],
            name: 'New Name',
            description: 'updated',
            tags: ['fresh'],
        });
        render(<TemplateLibraryModal {...defaultProps()} />);
        const renames = await screen.findAllByTestId('library-rename');
        fireEvent.click(renames[0]);

        const nameInput = await screen.findByTestId('library-rename-name');
        fireEvent.change(nameInput, { target: { value: 'New Name' } });
        fireEvent.change(screen.getByTestId('library-rename-description'), { target: { value: 'updated' } });
        fireEvent.change(screen.getByTestId('library-rename-tags'), { target: { value: 'fresh' } });

        await act(async () => {
            fireEvent.click(screen.getByTestId('library-rename-save'));
        });
        await waitFor(() => {
            expect(mocks.RenameBuildTemplateInLibrary).toHaveBeenCalled();
        });
        const call = mocks.RenameBuildTemplateInLibrary.mock.calls[0];
        expect(call[0]).toBe('tpl-1');
        expect(call[1]).toBe('New Name');
        expect(call[2]).toBe('updated');
        expect(call[3]).toEqual(['fresh']);
    });
});

describe('TemplateLibraryModal — Refresh', () => {
    it('calls RebuildBuildTemplateLibraryIndex and replaces the list with returned entries', async () => {
        const rebuilt = [
            ...sampleEntries,
            {
                id: 'tpl-3',
                name: 'Dropped Template',
                description: 'manual drop',
                tags: [],
                filename: 'dropped-tpl-3.json',
                createdAt: '2026-05-15T12:00:00Z',
                updatedAt: '2026-05-15T12:00:00Z',
                inventoryItems: 4,
                storageItems: 0,
                warnings: 0,
            },
        ];
        mocks.RebuildBuildTemplateLibraryIndex.mockResolvedValue(rebuilt);
        const onRefreshed = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onRefreshed })} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-refresh'));
        });
        await waitFor(() => {
            expect(mocks.RebuildBuildTemplateLibraryIndex).toHaveBeenCalledTimes(1);
        });
        const entries = await screen.findAllByTestId('library-entry');
        expect(entries).toHaveLength(3);
        expect(onRefreshed).toHaveBeenCalled();
        const [list] = onRefreshed.mock.calls[0];
        expect(list).toHaveLength(3);
    });

    it('routes refresh errors through onError', async () => {
        mocks.RebuildBuildTemplateLibraryIndex.mockRejectedValue(new Error('disk full'));
        const onError = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onError })} />);
        await screen.findAllByTestId('library-entry');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-refresh'));
        });
        await waitFor(() => {
            expect(onError).toHaveBeenCalled();
        });
    });
});

describe('TemplateLibraryModal — Empty state and library path', () => {
    it('shows the new drop-and-refresh empty-state copy', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([]);
        render(<TemplateLibraryModal {...defaultProps()} />);
        const empty = await screen.findByTestId('library-empty');
        expect(empty).toHaveTextContent(/drop .json templates/i);
        expect(empty).toHaveTextContent(/Refresh/);
    });

    it('shows the resolved library path inside the empty state when available', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([]);
        mocks.GetBuildTemplateLibraryPath.mockResolvedValue('/Users/dev/library');
        render(<TemplateLibraryModal {...defaultProps()} />);
        const pathEl = await screen.findByTestId('library-empty-path');
        expect(pathEl).toHaveTextContent('/Users/dev/library');
    });

    it('renders the library path footer when entries are present', async () => {
        mocks.GetBuildTemplateLibraryPath.mockResolvedValue('/Users/dev/library');
        render(<TemplateLibraryModal {...defaultProps()} />);
        const footer = await screen.findByTestId('library-footer-path');
        expect(footer).toHaveTextContent('/Users/dev/library');
    });

    it('degrades gracefully when GetBuildTemplateLibraryPath fails', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([]);
        mocks.GetBuildTemplateLibraryPath.mockRejectedValue(new Error('no config dir'));
        render(<TemplateLibraryModal {...defaultProps()} />);
        await screen.findByTestId('library-empty');
        // Path element absent — no path-element render path crashes the modal.
        expect(screen.queryByTestId('library-empty-path')).not.toBeInTheDocument();
    });
});

describe('TemplateLibraryModal — allowApply gate', () => {
    it('renders Apply by default (existing caller behavior)', async () => {
        render(<TemplateLibraryModal {...defaultProps()} />);
        const applyBtns = await screen.findAllByTestId('library-apply');
        expect(applyBtns.length).toBeGreaterThan(0);
    });

    it('hides Apply when allowApply={false}', async () => {
        render(<TemplateLibraryModal {...defaultProps({ allowApply: false })} />);
        await screen.findAllByTestId('library-entry');
        expect(screen.queryByTestId('library-apply')).not.toBeInTheDocument();
    });

    it('keeps session-independent actions available when allowApply={false}', async () => {
        render(<TemplateLibraryModal {...defaultProps({ allowApply: false })} />);
        await screen.findAllByTestId('library-entry');
        expect(screen.getAllByTestId('library-preview').length).toBeGreaterThan(0);
        expect(screen.getAllByTestId('library-rename').length).toBeGreaterThan(0);
        expect(screen.getAllByTestId('library-delete').length).toBeGreaterThan(0);
        expect(screen.getByTestId('library-refresh')).toBeInTheDocument();
    });

    it('uses the custom title when provided', async () => {
        render(<TemplateLibraryModal {...defaultProps({ title: 'Templates' })} />);
        const dialog = await screen.findByRole('dialog');
        expect(dialog).toHaveAttribute('aria-label', 'Templates');
        expect(dialog).toHaveTextContent('Templates');
    });
});

describe('TemplateLibraryModal — Phase 3D.1 schema v2 surface', () => {
    const v1Entry = {
        id: 'tpl-v1',
        name: 'V1 Inventory Pack',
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
    const v2Entry = {
        id: 'tpl-v2',
        name: 'V2 Profile + Stats',
        description: 'schema v2 sample',
        tags: ['build'],
        filename: 'tpl-v2.json',
        createdAt: '2026-05-10T12:00:00Z',
        updatedAt: '2026-05-10T12:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['profile', 'stats'],
    };

    it('renders a v2 badge for entries with version >= 2 and none for v1', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v1Entry, v2Entry]);
        render(<TemplateLibraryModal {...defaultProps()} />);
        await screen.findAllByTestId('library-entry');
        const badges = screen.getAllByTestId('library-entry-v2-badge');
        expect(badges).toHaveLength(1);
        expect(badges[0]).toHaveTextContent(/v2/i);
        const v1Row = screen.getAllByTestId('library-entry')[0];
        expect(v1Row).not.toContainElement(badges[0]);
    });

    it('omits the v2 badge when entry.version is undefined (legacy entries)', async () => {
        render(<TemplateLibraryModal {...defaultProps()} />);
        await screen.findAllByTestId('library-entry');
        expect(screen.queryByTestId('library-entry-v2-badge')).not.toBeInTheDocument();
    });

    it('renders selectedSections list when present on the entry', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v1Entry, v2Entry]);
        render(<TemplateLibraryModal {...defaultProps()} />);
        await screen.findAllByTestId('library-entry');
        const sectionRows = screen.getAllByTestId('library-entry-sections');
        expect(sectionRows).toHaveLength(2);
        expect(sectionRows[0]).toHaveTextContent(/inventory\.workspace/);
        expect(sectionRows[1]).toHaveTextContent(/profile/);
        expect(sectionRows[1]).toHaveTextContent(/stats/);
    });

    it('disables Apply for v2 entries when no onApplyV2 handler is provided (legacy callers)', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2Entry]);
        const onApplied = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onApplied })} />);
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeDisabled();
        expect(applyBtn).toHaveAttribute('title', 'Apply handler is not available');
        expect(applyBtn).toHaveAttribute('aria-label', 'Apply handler is not available');
        fireEvent.click(applyBtn);
        expect(mocks.ApplyBuildTemplateFromLibrary).not.toHaveBeenCalled();
        expect(onApplied).not.toHaveBeenCalled();
    });

    it('keeps Apply enabled for v1 entries and still calls ApplyBuildTemplateFromLibrary', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v1Entry]);
        mocks.ApplyBuildTemplateFromLibrary.mockResolvedValue({
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            workspace: { sessionID: 'ses-test' },
            applied: true,
        });
        const onApplied = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onApplied })} />);
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        expect(applyBtn).not.toHaveAttribute('title', 'Apply not supported yet for schema v2');
        await act(async () => {
            fireEvent.click(applyBtn);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateFromLibrary).toHaveBeenCalledWith(
                'ses-test',
                'tpl-v1',
                expect.objectContaining({ mode: 'append' }),
            );
        });
        expect(onApplied).toHaveBeenCalled();
    });

    it('keeps Preview, Rename and Delete available on v2 entries', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2Entry]);
        const onExportAsYAML = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onExportAsYAML })} />);
        await screen.findAllByTestId('library-entry');
        expect(screen.getByTestId('library-preview')).toBeEnabled();
        expect(screen.getByTestId('library-export-yaml')).toBeEnabled();
        expect(screen.getByTestId('library-rename')).toBeEnabled();
        expect(screen.getByTestId('library-delete')).toBeEnabled();
    });
});

describe('TemplateLibraryModal — Phase 8A YAML-only public export', () => {
    it('does not render Export YAML when onExportAsYAML is not provided', async () => {
        render(<TemplateLibraryModal {...defaultProps()} />);
        await screen.findAllByTestId('library-entry');
        expect(screen.queryByTestId('library-export-yaml')).not.toBeInTheDocument();
    });

    it('renders Export YAML on each entry when onExportAsYAML is provided', async () => {
        const onExportAsYAML = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onExportAsYAML })} />);
        const yamlButtons = await screen.findAllByTestId('library-export-yaml');
        expect(yamlButtons).toHaveLength(sampleEntries.length);
    });

    it('Export YAML click forwards the entry to onExportAsYAML', async () => {
        const onExportAsYAML = vi.fn().mockResolvedValue(undefined);
        render(<TemplateLibraryModal {...defaultProps({ onExportAsYAML })} />);
        const btns = await screen.findAllByTestId('library-export-yaml');
        await act(async () => {
            fireEvent.click(btns[0]);
        });
        await waitFor(() => {
            expect(onExportAsYAML).toHaveBeenCalledTimes(1);
        });
        const [entry] = onExportAsYAML.mock.calls[0];
        expect(entry.id).toBe('tpl-1');
    });

    it('keeps Apply hidden when allowApply=false even with YAML export available', async () => {
        const onExportAsYAML = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ onExportAsYAML, allowApply: false })}
            />,
        );
        await screen.findAllByTestId('library-entry');
        expect(screen.queryByTestId('library-apply')).not.toBeInTheDocument();
        expect(screen.getAllByTestId('library-export-yaml').length).toBeGreaterThan(0);
    });

    it('routes Export YAML errors through onError', async () => {
        const onError = vi.fn();
        const onExportAsYAML = vi.fn().mockRejectedValue(new Error('disk full'));
        render(<TemplateLibraryModal {...defaultProps({ onError, onExportAsYAML })} />);
        const btns = await screen.findAllByTestId('library-export-yaml');
        await act(async () => {
            fireEvent.click(btns[0]);
        });
        await waitFor(() => {
            expect(onError).toHaveBeenCalled();
        });
    });
});

describe('TemplateLibraryModal — Phase 5D.1 v2 Apply (library)', () => {
    const v2ProfileStatsEntry = {
        id: 'tpl-v2-ps',
        name: 'V2 Profile + Stats',
        description: 'schema v2 sample',
        tags: [],
        filename: 'tpl-v2-ps.json',
        createdAt: '2026-05-10T12:00:00Z',
        updatedAt: '2026-05-10T12:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['profile', 'stats'],
    };
    const v2InventoryOnlyEntry = {
        ...v2ProfileStatsEntry,
        id: 'tpl-v2-inv',
        name: 'V2 Inventory Only',
        selectedSections: ['inventory.workspace'],
    };

    it('enables v2 Apply when saveLoaded + charIndex + onApplyV2 + profile/stats sections', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        expect(applyBtn).toHaveAttribute('title', 'Apply schema v2 template to character slot 1');
        expect(applyBtn).toHaveAttribute('aria-label', 'Apply');
    });

    it('disables v2 Apply without saveLoaded and surfaces the load-save tooltip', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: false, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeDisabled();
        expect(applyBtn).toHaveAttribute('title', 'Load a save to apply this template');
        expect(applyBtn).toHaveAttribute('aria-label', 'Load a save to apply this template');
    });

    it('disables v2 Apply without charIndex and surfaces the select-character tooltip', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeDisabled();
        expect(applyBtn).toHaveAttribute('title', 'Select a character to apply this template');
        expect(applyBtn).toHaveAttribute('aria-label', 'Select a character to apply this template');
    });

    // Phase 7a: inventory.workspace entries are now applyable. The
    // session lookup happens in the shell after the click, so the
    // library button itself stays enabled and surfaces the normal
    // "Apply schema v2 template..." tooltip. Equipment and spells apply
    // too (their writers shipped in Phase 7d.4b); the "not supported yet"
    // copy is reserved for any v2 section that still has no apply path.
    it('enables v2 Apply for inventory.workspace-only entries with the standard apply tooltip', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2InventoryOnlyEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        expect(applyBtn).toHaveAttribute('title', 'Apply schema v2 template to character slot 1');
        expect(applyBtn).toHaveAttribute('aria-label', 'Apply');
    });

    it('clicking v2 Apply opens the inline confirm row; Cancel closes it and never calls onApplyV2', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        fireEvent.click(applyBtn);
        const confirm = await screen.findByTestId('library-apply-v2-confirm');
        expect(confirm).toHaveTextContent('V2 Profile + Stats');
        expect(confirm).toHaveTextContent('slot 1');
        expect(screen.getByTestId('library-apply-v2-sections')).toHaveTextContent('profile, stats');
        expect(screen.getByTestId('library-apply-v2-class-skipped')).toHaveTextContent(/class/i);
        fireEvent.click(screen.getByTestId('library-apply-v2-cancel-button'));
        await waitFor(() => {
            expect(screen.queryByTestId('library-apply-v2-confirm')).not.toBeInTheDocument();
        });
        expect(onApplyV2).not.toHaveBeenCalled();
    });

    it('confirming v2 Apply calls onApplyV2 with the entry and closes the confirm row on success', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        const onApplyV2 = vi.fn().mockResolvedValue(undefined);
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 2, onApplyV2 })}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(onApplyV2).toHaveBeenCalledTimes(1);
        });
        expect(onApplyV2.mock.calls[0][0].id).toBe('tpl-v2-ps');
        await waitFor(() => {
            expect(screen.queryByTestId('library-apply-v2-confirm')).not.toBeInTheDocument();
        });
        // Backbone v1 path must not have been touched by v2 apply.
        expect(mocks.ApplyBuildTemplateFromLibrary).not.toHaveBeenCalled();
    });

    it('keeps the confirm row open when onApplyV2 throws so the user can react', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        const onApplyV2 = vi.fn().mockRejectedValue(new Error('apply failed'));
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        await act(async () => {
            fireEvent.click(screen.getByTestId('library-apply-v2-confirm-button'));
        });
        await waitFor(() => {
            expect(onApplyV2).toHaveBeenCalled();
        });
        // Confirm stays mounted; the caller surfaces the error toast.
        expect(screen.getByTestId('library-apply-v2-confirm')).toBeInTheDocument();
    });

    it('Phase 6: v2 profile/stats entry renders an Apply with overrides button that forwards the entry', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        const onApplyV2WithOverrides = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({
                    sessionID: '',
                    saveLoaded: true,
                    charIndex: 1,
                    onApplyV2: vi.fn(),
                    onApplyV2WithOverrides,
                })}
            />,
        );
        const btn = await screen.findByTestId('library-apply-overrides');
        expect(btn).toBeInTheDocument();
        expect(btn).toBeEnabled();
        expect(btn.getAttribute('title')).toMatch(/Edit values/i);
        fireEvent.click(btn);
        expect(onApplyV2WithOverrides).toHaveBeenCalledTimes(1);
        expect(onApplyV2WithOverrides.mock.calls[0][0].id).toBe('tpl-v2-ps');
    });

    // Phase 7a: inventory.workspace entries gain the overrides button
    // because the overrides modal can still edit any embedded
    // profile/stats fields the template carries; for inventory-only
    // templates the modal simply renders no editable rows, which is a
    // benign UX but does not violate the Phase 6 "overrides only edit
    // profile/stats" contract — the inventory.workspace section flows
    // through to the backend unchanged.
    it('Phase 7a: v2 inventory.workspace-only entry renders the overrides button', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2InventoryOnlyEntry]);
        render(
            <TemplateLibraryModal
                {...defaultProps({
                    sessionID: '',
                    saveLoaded: true,
                    charIndex: 0,
                    onApplyV2: vi.fn(),
                    onApplyV2WithOverrides: vi.fn(),
                })}
            />,
        );
        const btn = await screen.findByTestId('library-apply-overrides');
        expect(btn).toBeInTheDocument();
        expect(btn).toBeEnabled();
    });

    it('Phase 6: v1 entry does NOT render the overrides button', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([sampleEntries[0]]);
        render(
            <TemplateLibraryModal
                {...defaultProps({
                    sessionID: 'ses-test',
                    saveLoaded: true,
                    charIndex: 0,
                    onApplyV2: vi.fn(),
                    onApplyV2WithOverrides: vi.fn(),
                })}
            />,
        );
        await screen.findByTestId('library-apply');
        expect(screen.queryByTestId('library-apply-overrides')).not.toBeInTheDocument();
    });

    it('Phase 6: overrides button disabled without saveLoaded', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        render(
            <TemplateLibraryModal
                {...defaultProps({
                    sessionID: '',
                    saveLoaded: false,
                    charIndex: 0,
                    onApplyV2: vi.fn(),
                    onApplyV2WithOverrides: vi.fn(),
                })}
            />,
        );
        const btn = await screen.findByTestId('library-apply-overrides');
        expect(btn).toBeDisabled();
        expect(btn.getAttribute('title')).toMatch(/Load a save/i);
    });

    it('Phase 6: overrides button hidden when caller omits onApplyV2WithOverrides', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileStatsEntry]);
        render(
            <TemplateLibraryModal
                {...defaultProps({
                    sessionID: '',
                    saveLoaded: true,
                    charIndex: 0,
                    onApplyV2: vi.fn(),
                })}
            />,
        );
        await screen.findByTestId('library-apply');
        expect(screen.queryByTestId('library-apply-overrides')).not.toBeInTheDocument();
    });

    it('v1 Apply still calls ApplyBuildTemplateFromLibrary when onApplyV2 is also provided', async () => {
        const v1Sample = sampleEntries[0]; // no version field → treated as v1
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v1Sample]);
        mocks.ApplyBuildTemplateFromLibrary.mockResolvedValue({
            preview: { ok: true, errors: [], warnings: [], summary: {} },
            workspace: { sessionID: 'ses-test' },
            applied: true,
        });
        const onApplied = vi.fn();
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ onApplied, sessionID: 'ses-test', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        await act(async () => {
            fireEvent.click(applyBtn);
        });
        await waitFor(() => {
            expect(mocks.ApplyBuildTemplateFromLibrary).toHaveBeenCalledTimes(1);
        });
        const call = mocks.ApplyBuildTemplateFromLibrary.mock.calls[0];
        expect(call[0]).toBe('ses-test');
        expect((call[2] as { mode: string }).mode).toBe('append');
        expect(onApplied).toHaveBeenCalled();
        expect(onApplyV2).not.toHaveBeenCalled();
        // v1 path never opens the v2 confirm row.
        expect(screen.queryByTestId('library-apply-v2-confirm')).not.toBeInTheDocument();
    });
});

describe('TemplateLibraryModal — Phase 7b.1 equipment entries', () => {
    const v2EquipmentEntry = {
        id: 'tpl-v2-eq',
        name: 'V2 Equipment Loadout',
        description: 'schema v2 equipment-only',
        tags: [],
        filename: 'tpl-v2-eq.json',
        createdAt: '2026-06-01T12:00:00Z',
        updatedAt: '2026-06-01T12:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['equipment'],
    };

    it('enables v2 Apply for equipment-only entries (no session required)', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2EquipmentEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        expect(applyBtn).toHaveAttribute('title', 'Apply schema v2 template to character slot 1');
    });

    it('still disables Apply when save not loaded for equipment-only entry', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2EquipmentEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: false, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeDisabled();
    });
});

describe('TemplateLibraryModal — Phase 7d.4 spells entries', () => {
    const v2SpellsEntry = {
        id: 'tpl-v2-spells',
        name: 'V2 Spell Loadout',
        description: 'schema v2 spells-only',
        tags: [],
        filename: 'tpl-v2-spells.json',
        createdAt: '2026-06-01T12:00:00Z',
        updatedAt: '2026-06-01T12:00:00Z',
        inventoryItems: 0,
        storageItems: 0,
        warnings: 0,
        version: 2,
        selectedSections: ['spells'],
    };

    it('enables v2 Apply for spells-only entries (no session required)', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2SpellsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        expect(applyBtn).toHaveAttribute('title', 'Apply schema v2 template to character slot 1');
    });

    it('still disables Apply when save not loaded for spells-only entry', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2SpellsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: false, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeDisabled();
    });

    it('renders the spells label in the sections row', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2SpellsEntry]);
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2: vi.fn() })}
            />,
        );
        const sections = await screen.findByTestId('library-entry-sections');
        expect(sections).toHaveTextContent(/spells/);
    });
});

describe('TemplateLibraryModal — Phase 8D.2 items entries', () => {
    const v2ItemsEntry = {
        id: 'tpl-v2-items',
        name: 'V2 Items Pack',
        description: 'schema v2 items-only',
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
    const v2ItemsPlusLayoutEntry = {
        ...v2ItemsEntry,
        id: 'tpl-v2-items-layout',
        name: 'V2 Items + Layout',
        selectedSections: ['items', 'inventoryLayout', 'storageLayout'],
    };
    const v2LayoutOnlyEntry = {
        ...v2ItemsEntry,
        id: 'tpl-v2-layout-only',
        name: 'V2 Layout Only',
        selectedSections: ['inventoryLayout', 'storageLayout'],
    };

    it('Phase 8D.2 — items-only entry enables Apply and reveals the addMissing badge in the confirm row', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ItemsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        fireEvent.click(applyBtn);
        await screen.findByTestId('library-apply-v2-confirm');
        expect(screen.getByTestId('library-apply-v2-items-mode')).toHaveTextContent(
            /Add missing only/i,
        );
        expect(
            screen.queryByTestId('library-apply-v2-layout-ignored'),
        ).not.toBeInTheDocument();
    });

    it('Phase 8D.3 — items entry shows the Apply-with-overrides weapon hint in the confirm row', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ItemsEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        const hint = screen.getByTestId('library-apply-v2-weapon-hint');
        expect(hint).toHaveTextContent(/Apply with overrides/);
        expect(hint).toHaveTextContent(/weapon levels/i);
    });

    it('Phase 8D.3 — non-items v2 entry does NOT render the items weapon hint', async () => {
        const v2ProfileOnlyEntry = {
            ...v2ItemsEntry,
            id: 'tpl-v2-profile',
            name: 'V2 Profile Only',
            selectedSections: ['profile', 'stats'],
        };
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ProfileOnlyEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        fireEvent.click(await screen.findByTestId('library-apply'));
        await screen.findByTestId('library-apply-v2-confirm');
        expect(
            screen.queryByTestId('library-apply-v2-weapon-hint'),
        ).not.toBeInTheDocument();
        expect(
            screen.queryByTestId('library-apply-v2-items-mode'),
        ).not.toBeInTheDocument();
    });

    it('Phase 8E.2 — items + layout entry enables Apply and shows the reorder-only layout copy with items-first order in the confirm row', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2ItemsPlusLayoutEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        fireEvent.click(applyBtn);
        await screen.findByTestId('library-apply-v2-confirm');
        expect(screen.getByTestId('library-apply-v2-items-mode')).toBeInTheDocument();
        const layoutCopy = screen.getByTestId('library-apply-v2-layout-reorder-only');
        expect(layoutCopy).toHaveTextContent(/Reorder only/i);
        expect(layoutCopy).toHaveTextContent(/Missing items are added first, then layout is applied/i);
        expect(layoutCopy.textContent ?? '').not.toMatch(/ignored/i);
        expect(layoutCopy.textContent ?? '').not.toMatch(/export-only/i);
        // The old layout-ignored testid must not surface anymore.
        expect(
            screen.queryByTestId('library-apply-v2-layout-ignored'),
        ).not.toBeInTheDocument();
    });

    it('Phase 8E.2 — layout-only entry enables Apply and shows reorder-only / preserve-extras copy in the confirm row', async () => {
        mocks.ListBuildTemplateLibrary.mockResolvedValue([v2LayoutOnlyEntry]);
        const onApplyV2 = vi.fn();
        render(
            <TemplateLibraryModal
                {...defaultProps({ sessionID: '', saveLoaded: true, charIndex: 0, onApplyV2 })}
            />,
        );
        const applyBtn = await screen.findByTestId('library-apply');
        expect(applyBtn).toBeEnabled();
        expect(applyBtn.getAttribute('title') ?? '').not.toMatch(/export-only/i);
        expect(applyBtn.getAttribute('title') ?? '').not.toMatch(/no apply path/i);
        fireEvent.click(applyBtn);
        await screen.findByTestId('library-apply-v2-confirm');
        const layoutCopy = screen.getByTestId('library-apply-v2-layout-reorder-only');
        expect(layoutCopy).toHaveTextContent(/Reorder only/i);
        expect(layoutCopy).toHaveTextContent(/reorders the matching items the character has/i);
        expect(layoutCopy).toHaveTextContent(/Extras are preserved/i);
        expect(layoutCopy).toHaveTextContent(/skipped with warnings/i);
        // Layout-only entries do NOT show the items mode banner.
        expect(
            screen.queryByTestId('library-apply-v2-items-mode'),
        ).not.toBeInTheDocument();
    });

    it('closes on Escape', async () => {
        const onClose = vi.fn();
        render(<TemplateLibraryModal {...defaultProps({ onClose })} />);
        const dialog = await screen.findByTestId('template-library-modal');
        fireEvent.keyDown(dialog, { key: 'Escape' });
        expect(onClose).toHaveBeenCalledTimes(1);
    });
});
