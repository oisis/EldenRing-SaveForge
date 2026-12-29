import { act, fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';

vi.mock('../../../../wailsjs/go/main/App', () => ({
    PreviewBuildTemplateV2FromCharacter: vi.fn(),
}));

import * as App from '../../../../wailsjs/go/main/App';
import { templates } from '../../../../wailsjs/go/models';
import { CreateTemplateV2Modal } from '../CreateTemplateV2Modal';
import { ImportTemplatePreviewModal } from '../ImportTemplatePreviewModal';

const summary = (extra: Record<string, unknown>) =>
    templates.ImportPreviewReport.createFrom({ ok: true, errors: [], warnings: [], summary: { ...extra } });

async function selectionAfter(...clicks: string[]) {
    const preview = App.PreviewBuildTemplateV2FromCharacter as unknown as ReturnType<typeof vi.fn>;
    preview.mockReset().mockResolvedValue({ report: summary({}), json: '{}' });
    render(<CreateTemplateV2Modal charIndex={0} onClose={vi.fn()} onSaved={vi.fn()} onError={vi.fn()} />);
    for (const id of clicks) fireEvent.click(screen.getByTestId(id));
    await act(async () => {
        fireEvent.click(screen.getByTestId('create-template-v2-preview'));
    });
    return JSON.parse(preview.mock.calls[0][1]);
}

it('chest sync can be the only part of a template', async () => {
    expect(await selectionAfter('create-template-v2-chest-sync')).toEqual({ chestSync: true });
});

it('Whole character includes chest sync and it can be unticked', async () => {
    expect(await selectionAfter('create-template-v2-preset-character', 'create-template-v2-chest-sync')).not.toHaveProperty('chestSync');
});

it('Whole character includes chest sync', async () => {
    expect(await selectionAfter('create-template-v2-preset-character')).toMatchObject({ chestSync: true });
});

it('Equipped build does not include chest sync', async () => {
    expect(await selectionAfter('create-template-v2-preset-build')).not.toHaveProperty('chestSync');
});

it('the import preview counts the switches', () => {
    render(<ImportTemplatePreviewModal report={summary({ version: 2, chestSyncEnabled: 3, chestSyncDisabled: 2 })} onClose={() => {}} />);
    expect(screen.getByTestId('import-preview-chest-sync')).toHaveTextContent('Chest sync: 3 on, 2 off');
});
