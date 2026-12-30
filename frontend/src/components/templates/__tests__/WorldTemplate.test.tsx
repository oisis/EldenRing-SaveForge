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
    for (const id of clicks) fireEvent.click(screen.getByTestId(`create-template-v2-${id}`));
    await act(async () => {
        fireEvent.click(screen.getByTestId('create-template-v2-preview'));
    });
    return JSON.parse(preview.mock.calls[0][1]);
}

it('one World section can be the only part of a template', async () => {
    expect(await selectionAfter('world-exploration-graces')).toEqual({ world: { graces: true } });
});

it('sections of different sub-tabs are chosen independently', async () => {
    expect(
        await selectionAfter('world-exploration-select-all', 'world-exploration-map', 'world-progress-bosses', 'world-unlocks-cookbooks'),
    ).toEqual({
        world: { graces: true, colosseums: true, summoningPools: true, invasionRegions: true, bosses: true, cookbooks: true },
    });
});

it('Clear drops only its own group', async () => {
    expect(await selectionAfter('world-unlocks-select-all', 'world-progress-quests', 'world-unlocks-clear')).toEqual({
        world: { quests: true },
    });
});

it('Whole character takes the unlocks and leaves out bosses and quests', async () => {
    const { world } = await selectionAfter('preset-character');
    expect(Object.keys(world).sort()).toEqual(
        ['bellBearings', 'colosseums', 'cookbooks', 'gestures', 'graces', 'invasionRegions', 'map', 'steedAttires', 'summoningPools', 'whetblades'],
    );
});

it('Equipped build has no World sections', async () => {
    expect(await selectionAfter('preset-character', 'preset-build')).not.toHaveProperty('world');
});

it('warns about story progress only when it is ticked', () => {
    render(<CreateTemplateV2Modal charIndex={0} onClose={vi.fn()} />);
    expect(screen.queryByTestId('create-template-v2-world-progress-note')).toBeNull();
    fireEvent.click(screen.getByTestId('create-template-v2-world-progress-bosses'));
    expect(screen.getByTestId('create-template-v2-world-progress-note')).toBeInTheDocument();
});

it('the import preview counts every World section', () => {
    const worldFieldValues = [
        { key: 'graces', value: '417' },
        { key: 'steedAttires', value: '0' },
    ];
    render(<ImportTemplatePreviewModal report={summary({ version: 2, worldFieldValues })} onClose={() => {}} />);
    expect(screen.getByTestId('import-preview-world')).toHaveTextContent('World: Sites of Grace 417, Spectral Steed Attire 0');
});
