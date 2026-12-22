import { ComponentProps } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { db, vm } from '../../../../wailsjs/go/models';
import {
    ApplyOverridesModal as RealApplyOverridesModal,
    ApplyOverridesPanel as RealApplyOverridesPanel,
    applyOverridesToCanonical,
} from '../ApplyOverridesPanel';

const TEST_CHARACTER = new vm.CharacterViewModel({
    name: 'Target',
    level: 9,
    souls: 1234,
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
    scadutreeBlessing: 3,
    shadowRealmBlessing: 2,
    memoryStones: 0,
    gender: 0,
    soulMemory: 999999,
    inventory: [],
    storage: [],
    attachedItems: [],
    warnings: [],
    eventFlagsAvailable: true,
    classBaseStats: {},
    useTechnicalItemCaps: false,
});

const TEST_CLASSES = [
    new db.ClassStats({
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
    }),
    new db.ClassStats({
        id: 1,
        name: 'Warrior',
        level: 8,
        vigor: 11,
        mind: 12,
        endurance: 11,
        strength: 10,
        dexterity: 16,
        intelligence: 10,
        faith: 8,
        arcane: 9,
    }),
];

function ApplyOverridesPanel(
    props: Omit<ComponentProps<typeof RealApplyOverridesPanel>, 'character' | 'startingClasses'>,
) {
    return (
        <RealApplyOverridesPanel
            {...props}
            character={TEST_CHARACTER}
            startingClasses={TEST_CLASSES}
        />
    );
}

function ApplyOverridesModal(
    props: Omit<ComponentProps<typeof RealApplyOverridesModal>, 'character' | 'startingClasses'>,
) {
    return (
        <RealApplyOverridesModal
            {...props}
            character={TEST_CHARACTER}
            startingClasses={TEST_CLASSES}
        />
    );
}

const baseTemplate = {
    schema: 'saveforge.build-template',
    version: 2,
    selection: {
        profile: { level: true, name: true },
        stats: { vigor: true, faith: true },
    },
    sections: {
        profile: { name: 'Tarnished', level: 50, class: 'Vagabond' },
        stats: { vigor: 25, faith: 18 },
    },
};

function canonicalJSON(overrides?: Partial<typeof baseTemplate>) {
    return JSON.stringify({ ...baseTemplate, ...(overrides ?? {}) });
}

describe('ApplyOverridesPanel — rendering', () => {
    it('renders editable profile + stats inputs seeded from the canonical JSON', () => {
        render(
            <ApplyOverridesPanel
                canonicalJSON={canonicalJSON()}
                onMutatedChange={() => {}}
            />,
        );
        expect(screen.queryByTestId('apply-overrides-profile-input-level')).not.toBeInTheDocument();
        expect(screen.getByTestId('apply-overrides-calculated-level')).toHaveTextContent(
            'Calculated Level: 28',
        );
        expect(screen.getByTestId('apply-overrides-profile-input-name')).toHaveValue('Tarnished');
        expect(screen.getByTestId('apply-overrides-stats-input-vigor')).toHaveValue(25);
        expect(screen.getByTestId('apply-overrides-stats-input-faith')).toHaveValue(18);
    });

    it('renders profile.class as an enabled dropdown when selected by the template', () => {
        const template = {
            ...baseTemplate,
            selection: {
                ...baseTemplate.selection,
                profile: { ...baseTemplate.selection.profile, class: true },
            },
        };
        render(
            <ApplyOverridesPanel
                canonicalJSON={JSON.stringify(template)}
                onMutatedChange={() => {}}
            />,
        );
        expect(screen.getByTestId('apply-overrides-profile-toggle-class')).toBeChecked();
        expect(screen.getByTestId('apply-overrides-profile-input-class')).toHaveValue('0');
    });

    it('renders an unchecked class override when class is absent from the template', () => {
        const tpl = {
            schema: 'saveforge.build-template',
            version: 2,
            selection: { profile: { level: true } },
            sections: { profile: { level: 10 } },
        };
        render(
            <ApplyOverridesPanel
                canonicalJSON={JSON.stringify(tpl)}
                onMutatedChange={() => {}}
            />,
        );
        expect(screen.getByTestId('apply-overrides-profile-toggle-class')).not.toBeChecked();
        expect(screen.getByTestId('apply-overrides-profile-input-class')).toBeDisabled();
    });

    it('does not render any field outside the profile/stats overridable list', () => {
        const tpl = {
            schema: 'saveforge.build-template',
            version: 2,
            selection: { profile: { level: true } },
            sections: {
                profile: { level: 10 },
                equipment: { weapon: 'fake' }, // outside scope
                spells: { fireball: 1 },        // outside scope
            },
        };
        render(
            <ApplyOverridesPanel
                canonicalJSON={JSON.stringify(tpl)}
                onMutatedChange={() => {}}
            />,
        );
        // Only profile + stats grids are rendered. The grid lists the
        // overridable fields by key as the testid suffix; no equipment /
        // spells row should appear.
        expect(screen.queryByTestId('apply-overrides-profile-row-weapon')).not.toBeInTheDocument();
        expect(screen.queryByTestId('apply-overrides-stats-row-fireball')).not.toBeInTheDocument();
    });

    it('renders the invalid-json banner when canonical JSON is not parsable', () => {
        render(
            <ApplyOverridesPanel
                canonicalJSON="not-json"
                onMutatedChange={() => {}}
            />,
        );
        const panel = screen.getByTestId('apply-overrides-panel');
        expect(panel).toHaveAttribute('data-state', 'invalid-json');
        expect(panel).toHaveTextContent(/Could not parse template JSON/);
    });
});

describe('ApplyOverridesPanel — mutation', () => {
    it('emits a mutated canonical JSON when a selected stat value is changed', () => {
        const onMutatedChange = vi.fn();
        render(
            <ApplyOverridesPanel
                canonicalJSON={canonicalJSON()}
                onMutatedChange={onMutatedChange}
            />,
        );
        onMutatedChange.mockClear();
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        const lastCall = onMutatedChange.mock.calls.at(-1);
        expect(lastCall).toBeDefined();
        const [json, invalid] = lastCall!;
        expect(invalid).toBe(false);
        const parsed = JSON.parse(json as string);
        expect(parsed.sections.stats.vigor).toBe(40);
        expect(parsed.selection.stats.vigor).toBe(true);
    });

    it('clamps stat number input to [class minimum, 99]', () => {
        const onMutatedChange = vi.fn();
        render(
            <ApplyOverridesPanel
                canonicalJSON={canonicalJSON()}
                onMutatedChange={onMutatedChange}
            />,
        );
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '200' },
        });
        const lastCall = onMutatedChange.mock.calls.at(-1);
        expect(lastCall).toBeDefined();
        const [json, invalid] = lastCall!;
        expect(invalid).toBe(false);
        expect(JSON.parse(json as string).sections.stats.vigor).toBe(99);
        expect(screen.getByTestId('apply-overrides-stats-input-vigor')).toHaveValue(99);
    });

    it('disables input for an unselected field; toggle on enables editing and selection', () => {
        const tpl = {
            schema: 'saveforge.build-template',
            version: 2,
            selection: { profile: { level: true } },
            sections: { profile: { level: 50 } },
        };
        const onMutatedChange = vi.fn();
        render(
            <ApplyOverridesPanel
                canonicalJSON={JSON.stringify(tpl)}
                onMutatedChange={onMutatedChange}
            />,
        );
        const vigorInput = screen.getByTestId('apply-overrides-stats-input-vigor');
        expect(vigorInput).toBeDisabled();
        const vigorToggle = screen.getByTestId('apply-overrides-stats-toggle-vigor');
        fireEvent.click(vigorToggle);
        expect(screen.getByTestId('apply-overrides-stats-input-vigor')).not.toBeDisabled();
        // Enabling without a value yields invalid (Value required) until user types.
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '15' },
        });
        const lastCall = onMutatedChange.mock.calls.at(-1);
        const [json, invalid] = lastCall!;
        expect(invalid).toBe(false);
        const parsed = JSON.parse(json as string);
        expect(parsed.selection.stats.vigor).toBe(true);
        expect(parsed.sections.stats.vigor).toBe(15);
    });

    it('toggling off an originally-present field removes it from sections + selection', () => {
        const onMutatedChange = vi.fn();
        render(
            <ApplyOverridesPanel
                canonicalJSON={canonicalJSON()}
                onMutatedChange={onMutatedChange}
            />,
        );
        fireEvent.click(screen.getByTestId('apply-overrides-stats-toggle-vigor'));
        const lastCall = onMutatedChange.mock.calls.at(-1);
        const [json, invalid] = lastCall!;
        expect(invalid).toBe(false);
        const parsed = JSON.parse(json as string);
        expect(parsed.sections.stats?.vigor).toBeUndefined();
        expect(parsed.selection.stats?.vigor).toBeUndefined();
        // faith was originally selected; should remain
        expect(parsed.sections.stats.faith).toBe(18);
    });

    it('preserves non-profile/non-stats sections verbatim', () => {
        const tpl = {
            schema: 'saveforge.build-template',
            version: 2,
            selection: {
                profile: { level: true, name: true },
                inventory: { workspace: true },
            },
            sections: {
                profile: { level: 50, name: 'Before' },
                inventory: { workspace: { entries: [{ id: 'item1' }] } },
            },
        };
        const onMutatedChange = vi.fn();
        render(
            <ApplyOverridesPanel
                canonicalJSON={JSON.stringify(tpl)}
                onMutatedChange={onMutatedChange}
            />,
        );
        fireEvent.change(screen.getByTestId('apply-overrides-profile-input-name'), {
            target: { value: 'After' },
        });
        const lastCall = onMutatedChange.mock.calls.at(-1);
        const [json] = lastCall!;
        const parsed = JSON.parse(json as string);
        expect(parsed.sections.inventory).toEqual({ workspace: { entries: [{ id: 'item1' }] } });
        expect(parsed.selection.inventory).toEqual({ workspace: true });
    });

    it('clearCount field enforces [0, 7] range', () => {
        const tpl = {
            schema: 'saveforge.build-template',
            version: 2,
            selection: { profile: { clearCount: true } },
            sections: { profile: { clearCount: 3 } },
        };
        render(
            <ApplyOverridesPanel
                canonicalJSON={JSON.stringify(tpl)}
                onMutatedChange={() => {}}
            />,
        );
        fireEvent.change(screen.getByTestId('apply-overrides-profile-input-clearCount'), {
            target: { value: '8' },
        });
        expect(screen.getByTestId('apply-overrides-profile-error-clearCount')).toHaveTextContent(/0–7|0-7/);
    });

    it('runes soft-cap surfaces an amber warning without invalidating the field', () => {
        const tpl = {
            schema: 'saveforge.build-template',
            version: 2,
            selection: { profile: { runes: true } },
            sections: { profile: { runes: 1_000_000 } },
        };
        const onMutatedChange = vi.fn();
        render(
            <ApplyOverridesPanel
                canonicalJSON={JSON.stringify(tpl)}
                onMutatedChange={onMutatedChange}
            />,
        );
        fireEvent.change(screen.getByTestId('apply-overrides-profile-input-runes'), {
            target: { value: '1500000000' },
        });
        const lastCall = onMutatedChange.mock.calls.at(-1);
        const [json, invalid] = lastCall!;
        expect(invalid).toBe(false);
        expect(JSON.parse(json as string).sections.profile.runes).toBe(1_500_000_000);
        expect(screen.getByTestId('apply-overrides-profile-soft-warning-runes')).toBeInTheDocument();
    });

    it('changing class raises and enables stats below the new class minimums', () => {
        render(
            <ApplyOverridesPanel
                canonicalJSON={canonicalJSON()}
                onMutatedChange={() => {}}
            />,
        );
        fireEvent.click(screen.getByTestId('apply-overrides-profile-toggle-class'));
        fireEvent.change(screen.getByTestId('apply-overrides-profile-input-class'), {
            target: { value: '1' },
        });

        expect(screen.getByTestId('apply-overrides-stats-toggle-dexterity')).toBeChecked();
        expect(screen.getByTestId('apply-overrides-stats-toggle-dexterity')).toBeDisabled();
        expect(screen.getByTestId('apply-overrides-stats-input-dexterity')).toHaveValue(16);
        expect(screen.getByTestId('apply-overrides-stats-toggle-intelligence')).toBeChecked();
        expect(screen.getByTestId('apply-overrides-stats-toggle-intelligence')).toBeDisabled();
        expect(screen.getByTestId('apply-overrides-stats-input-intelligence')).toHaveValue(10);
        expect(screen.getByTestId('apply-overrides-stats-toggle-arcane')).toBeChecked();
        expect(screen.getByTestId('apply-overrides-stats-toggle-arcane')).toBeDisabled();
        expect(screen.getByTestId('apply-overrides-stats-input-arcane')).toHaveValue(9);
    });
});

describe('applyOverridesToCanonical — direct helper', () => {
    it('returns null on invalid input JSON', () => {
        const result = applyOverridesToCanonical('not-json', { profile: {}, stats: {} });
        expect(result.json).toBeNull();
        expect(result.hasInvalid).toBe(true);
    });

    it('removes manual profile.level while preserving the remaining template', () => {
        const json = canonicalJSON();
        const result = applyOverridesToCanonical(json, {
            profile: {},
            stats: {},
        });
        expect(result.json).not.toBeNull();
        const parsed = JSON.parse(result.json!);
        expect(parsed.sections.profile.level).toBeUndefined();
        expect(parsed.selection.profile.level).toBeUndefined();
        expect(parsed.sections.profile.name).toBe('Tarnished');
        expect(parsed.sections.stats).toEqual({ vigor: 25, faith: 18 });
    });
});

describe('ApplyOverridesModal — modal wrapper', () => {
    it('renders the panel inside a dialog with the source label', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML — /tmp/test.yaml"
                canonicalJSON={canonicalJSON()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        expect(screen.getByTestId('apply-overrides-modal')).toBeInTheDocument();
        expect(screen.getByTestId('apply-overrides-source-label')).toHaveTextContent(/test\.yaml/);
        expect(screen.getByTestId('apply-overrides-panel')).toBeInTheDocument();
    });

    it('Apply button is enabled when overrides are valid and clicking forwards mutated JSON', async () => {
        const onConfirm = vi.fn();
        render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={() => {}}
                onConfirm={onConfirm}
            />,
        );
        const applyBtn = screen.getByTestId('apply-overrides-apply');
        expect(applyBtn).toBeEnabled();
        fireEvent.change(screen.getByTestId('apply-overrides-stats-input-vigor'), {
            target: { value: '40' },
        });
        fireEvent.click(applyBtn);
        expect(onConfirm).toHaveBeenCalledTimes(1);
        const arg = onConfirm.mock.calls[0][0];
        const parsed = JSON.parse(arg as string);
        expect(parsed.sections.stats.vigor).toBe(40);
    });

    it('Apply button disables when any field is invalid', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        fireEvent.click(screen.getByTestId('apply-overrides-profile-toggle-soulMemory'));
        fireEvent.change(screen.getByTestId('apply-overrides-profile-input-soulMemory'), {
            target: { value: '1' },
        });
        const applyBtn = screen.getByTestId('apply-overrides-apply');
        expect(applyBtn).toBeDisabled();
        expect(applyBtn.getAttribute('title')).toMatch(/fix/i);
        expect(screen.getByTestId('apply-overrides-status')).toHaveTextContent(/need attention/i);
    });

    it('Cancel button calls onCancel and does not call onConfirm', () => {
        const onCancel = vi.fn();
        const onConfirm = vi.fn();
        render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={onCancel}
                onConfirm={onConfirm}
            />,
        );
        fireEvent.click(screen.getByTestId('apply-overrides-cancel'));
        expect(onCancel).toHaveBeenCalledTimes(1);
        expect(onConfirm).not.toHaveBeenCalled();
    });

    it('forwards class ID 0 as an explicit runtime override', () => {
        const onConfirm = vi.fn();
        render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={() => {}}
                onConfirm={onConfirm}
            />,
        );
        fireEvent.click(screen.getByTestId('apply-overrides-profile-toggle-class'));
        fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        expect(onConfirm).toHaveBeenCalledTimes(1);
        expect(onConfirm.mock.calls[0][2]).toMatchObject({
            deriveLevelFromStats: true,
            classOverride: { classID: 0 },
        });
    });

    it('Escape closes the modal, but not while apply is busy', () => {
        const onCancel = vi.fn();
        const { rerender } = render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={onCancel}
                onConfirm={() => {}}
            />,
        );
        fireEvent.keyDown(screen.getByTestId('apply-overrides-modal'), { key: 'Escape' });
        expect(onCancel).toHaveBeenCalledTimes(1);

        rerender(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={onCancel}
                onConfirm={() => {}}
                applying
            />,
        );
        fireEvent.keyDown(screen.getByTestId('apply-overrides-modal'), { key: 'Escape' });
        expect(onCancel).toHaveBeenCalledTimes(1);
    });

    it('Apply button label switches to "Applying…" and disables while applying', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={() => {}}
                onConfirm={() => {}}
                applying
            />,
        );
        const applyBtn = screen.getByTestId('apply-overrides-apply');
        expect(applyBtn).toBeDisabled();
        expect(applyBtn).toHaveTextContent(/Applying/);
        expect(screen.getByTestId('apply-overrides-cancel')).toBeDisabled();
    });
});

// Phase 7a.2 — weapon level override panel inside ApplyOverridesModal.
// Renders only when canonical JSON selects inventory.workspace. The
// override travels as the second argument of onConfirm — NOT inside the
// mutated canonical JSON — because it is a runtime apply option, not a
// JSON-mutable template field.

function inventoryCanonical() {
    return JSON.stringify({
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
                inventoryItems: [],
                storageItems: [],
            },
        },
    });
}

function inventoryOnlyCanonical() {
    return JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: { 'inventory.workspace': { all: true } },
        sections: {
            'inventory.workspace': {
                inventoryItems: [],
                storageItems: [],
            },
        },
    });
}

describe('ApplyOverridesModal — Phase 7a.2 weapon override', () => {
    it('renders the weapon override panel when canonical JSON selects inventory.workspace', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Build A"
                canonicalJSON={inventoryCanonical()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        expect(screen.getByTestId('apply-overrides-weapon-panel')).toBeInTheDocument();
    });

    it('does NOT render the weapon override panel for profile/stats-only templates', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Imported YAML"
                canonicalJSON={canonicalJSON()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        expect(screen.queryByTestId('apply-overrides-weapon-panel')).not.toBeInTheDocument();
    });

    it('renders the weapon override panel for inventory-only templates', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Inventory only"
                canonicalJSON={inventoryOnlyCanonical()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        expect(screen.getByTestId('apply-overrides-weapon-panel')).toBeInTheDocument();
    });

    it('disables the Apply button when the weapon override is invalid', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Build A"
                canonicalJSON={inventoryCanonical()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        fireEvent.click(screen.getByTestId('apply-overrides-weapon-enabled'));
        // enabled + both empty → invalid
        expect(screen.getByTestId('apply-overrides-weapon-error')).toBeInTheDocument();
        const applyBtn = screen.getByTestId('apply-overrides-apply');
        expect(applyBtn).toBeDisabled();
        expect(screen.getByTestId('apply-overrides-status')).toHaveTextContent(/weapon level override/i);
    });

    it('forwards the weapon override as the second argument of onConfirm', () => {
        const onConfirm = vi.fn();
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Build A"
                canonicalJSON={inventoryCanonical()}
                onCancel={() => {}}
                onConfirm={onConfirm}
            />,
        );
        fireEvent.click(screen.getByTestId('apply-overrides-weapon-enabled'));
        fireEvent.change(screen.getByTestId('apply-overrides-weapon-standard'), {
            target: { value: '25' },
        });
        fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        expect(onConfirm).toHaveBeenCalledTimes(1);
        const [mutated, override] = onConfirm.mock.calls[0];
        expect(typeof mutated).toBe('string');
        // mutated JSON keeps the inventory.workspace selection intact —
        // the override travels separately, never inside JSON.
        const parsed = JSON.parse(mutated as string);
        expect(parsed.selection['inventory.workspace']).toBeDefined();
        expect(override).toEqual({ enabled: true, standardLevel: 25 });
    });

    it('passes undefined for the override when the weapon panel stays disabled', () => {
        const onConfirm = vi.fn();
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Build A"
                canonicalJSON={inventoryCanonical()}
                onCancel={() => {}}
                onConfirm={onConfirm}
            />,
        );
        // do not touch the weapon panel
        fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        expect(onConfirm).toHaveBeenCalledTimes(1);
        expect(onConfirm.mock.calls[0][1]).toBeUndefined();
    });
});

// Phase 8D.2 — sections.items joins inventory.workspace as a trigger
// for both the weapon override panel and a dedicated items-mode badge
// (addMissing). When layout sections ride alongside items, an
// amber-coloured layout-ignored note appears in the same section.
function itemsOnlyCanonical() {
    return JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: { items: { all: true } },
        sections: {
            items: [{ entryID: 'i_1', itemID: 1, quantity: 1, location: 'inventory' }],
        },
    });
}

function itemsPlusLayoutCanonical() {
    return JSON.stringify({
        schema: 'saveforge.build-template',
        version: 2,
        selection: {
            items: { all: true },
            inventoryLayout: true,
            storageLayout: true,
        },
        sections: {
            items: [{ entryID: 'i_1', itemID: 1, quantity: 1, location: 'inventory' }],
            inventoryLayout: { order: [] },
            storageLayout: { order: [] },
        },
    });
}

describe('ApplyOverridesModal — Phase 8D.2 items section', () => {
    it('renders the weapon override panel when sections.items is selected', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Items A"
                canonicalJSON={itemsOnlyCanonical()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        expect(screen.getByTestId('apply-overrides-weapon-panel')).toBeInTheDocument();
    });

    it('renders the Items mode badge with addMissing copy when items is selected', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Items A"
                canonicalJSON={itemsOnlyCanonical()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        expect(screen.getByTestId('apply-overrides-items-mode')).toHaveTextContent(
            /Add missing only/i,
        );
        expect(
            screen.queryByTestId('apply-overrides-items-layout-ignored'),
        ).not.toBeInTheDocument();
    });

    it('offers replace when items rides alongside inventoryLayout / storageLayout', () => {
        const onConfirm = vi.fn();
        render(
            <ApplyOverridesModal
                sourceLabel="Library — Items + Layout"
                canonicalJSON={itemsPlusLayoutCanonical()}
                onCancel={() => {}}
                onConfirm={onConfirm}
            />,
        );
        expect(screen.getByTestId('apply-overrides-items-mode')).toBeInTheDocument();
        // The order is applied, so nothing may claim that it is ignored.
        expect(screen.queryByTestId('apply-overrides-items-layout-ignored')).not.toBeInTheDocument();
        expect(screen.queryByText(/layout sections will be ignored/i)).not.toBeInTheDocument();
        expect(screen.getByTestId('items-apply-mode-add')).toBeChecked();
        fireEvent.click(screen.getByTestId('items-apply-mode-replace'));
        fireEvent.click(screen.getByTestId('apply-overrides-apply'));
        expect(onConfirm).toHaveBeenCalledTimes(1);
        expect(onConfirm.mock.calls[0].at(-1)).toBe(true);
    });

    it('does NOT render the items mode badge for profile/stats-only templates', () => {
        render(
            <ApplyOverridesModal
                sourceLabel="Profile only"
                canonicalJSON={canonicalJSON()}
                onCancel={() => {}}
                onConfirm={() => {}}
            />,
        );
        expect(
            screen.queryByTestId('apply-overrides-items-mode'),
        ).not.toBeInTheDocument();
    });
});
