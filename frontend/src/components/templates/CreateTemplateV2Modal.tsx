import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
    PreviewBuildTemplateV2FromCharacter,
    SaveImportedBuildTemplateJSONToLibrary,
} from '../../../wailsjs/go/main/App';
import { application as main, templates } from '../../../wailsjs/go/models';
import { ImportTemplatePreviewModal } from './ImportTemplatePreviewModal';
import { useModalEscape } from './useModalEscape';
import { WORLD_TEMPLATE_FIELDS, WORLD_TEMPLATE_GROUPS, type WorldFieldKey } from './worldFields';

// CreateTemplateV2Modal collects metadata + per-field profile/stats
// selection for a schema v2 build template, calls the preview backend
// from the currently-selected character, and (on a successful preview)
// hands off to ImportTemplatePreviewModal which surfaces the v2 metadata
// block from Phase 3D.1 and offers the Save to Library action.
//
// The component is intentionally self-contained: it owns its own form
// state, imports the Wails methods directly, and does not couple to the
// global Templates shell. Phase 3D.2b wires it into TemplatesShellModal.

// Profile field keys mirror backend/templates/schema.go:profileSelectionFields.
// IMPORTANT: the class key is exactly "class" — not "className" — because
// the backend allowlist rejects any other spelling. Do NOT add a mapping
// layer here; emit "class" verbatim into selection JSON.
const PROFILE_TEMPLATE_FIELDS = [
    { key: 'name', label: 'Name' },
    { key: 'level', label: 'Level' },
    { key: 'runes', label: 'Runes' },
    { key: 'soulMemory', label: 'Soul Memory' },
    { key: 'class', label: 'Class' },
    { key: 'clearCount', label: 'NG+ Cycle' },
    { key: 'scadutreeBlessing', label: 'Scadutree Blessing' },
    { key: 'shadowRealmBlessing', label: 'Shadow Realm Blessing' },
    { key: 'talismanSlots', label: 'Talisman Slots' },
    { key: 'memoryStones', label: 'Memory Stones' },
] as const;

const STATS_TEMPLATE_FIELDS = [
    { key: 'vigor', label: 'Vigor' },
    { key: 'mind', label: 'Mind' },
    { key: 'endurance', label: 'Endurance' },
    { key: 'strength', label: 'Strength' },
    { key: 'dexterity', label: 'Dexterity' },
    { key: 'intelligence', label: 'Intelligence' },
    { key: 'faith', label: 'Faith' },
    { key: 'arcane', label: 'Arcane' },
] as const;

type ProfileFieldKey = (typeof PROFILE_TEMPLATE_FIELDS)[number]['key'];
type StatsFieldKey = (typeof STATS_TEMPLATE_FIELDS)[number]['key'];

type SelectionMap<K extends string> = Partial<Record<K, boolean>>;

interface Props {
    charIndex: number;
    onClose: () => void;
    onSaved?: (entry: templates.LibraryTemplateEntry) => void;
    onError?: (err: unknown) => void;
}

// ContainerSelection bundles the container sections: items is the actual
// payload; inventoryLayout and storageLayout reference the
// items entries and require items to be selected first. The UI enforces
// the dependency by disabling the layout toggles when items is unchecked
// (matches the BuildV2Template guard in backend/templates/export_v2.go).
interface ContainerSelection {
    items?: boolean;
    inventoryLayout?: boolean;
    storageLayout?: boolean;
}

// LoadoutSelection bundles the two full-section toggles that capture the
// character's current equipment and equipped-spell loadout. Each is a plain
// boolean shortcut (All=true) — the backend emits up to 18 supported equipment
// slots (weapons, ammo, armor, and the talisman slots the source has unlocked)
// and 10 player-visible spell slots, or 12 with Moon of Nokstella. Empty slots
// are exported as explicit clears so applying the template also removes stale
// gear / spells.
interface LoadoutSelection {
    equipment?: boolean;
    spells?: boolean;
    quickSlots?: boolean;
    chestSync?: boolean;
}

// ItemScope narrows which items the template carries. The values mirror
// templateItemScope* in internal/application/app_templates_v2_source.go.
type ItemScope = 'all' | 'inventory' | 'storage' | 'equipped';

const ITEM_SCOPES: ReadonlyArray<{ key: ItemScope; label: string }> = [
    { key: 'all', label: 'Inventory and storage' },
    { key: 'inventory', label: 'Inventory only' },
    { key: 'storage', label: 'Storage only' },
    { key: 'equipped', label: 'Equipped items only' },
];

const scopeHasInventoryOrder = (scope: ItemScope) => scope === 'all' || scope === 'inventory';
const scopeHasStorageOrder = (scope: ItemScope) => scope === 'all' || scope === 'storage';

// PRESETS fill the checkboxes below for the common ways to share a build. They
// leave the character name out, because applying it would rename the target.
const PRESETS = [
    {
        key: 'character',
        label: 'Whole character',
        hint: 'Profile, stats, every item with its order, equipment, spells, quick slots, chest sync and World unlocks',
        character: true,
        scope: 'all',
        loadout: true,
    },
    {
        key: 'inventory',
        label: 'Inventory',
        hint: 'Every item carried, with its order',
        character: false,
        scope: 'inventory',
        loadout: false,
    },
    {
        key: 'storage',
        label: 'Storage',
        hint: 'Every item in the chest, with its order',
        character: false,
        scope: 'storage',
        loadout: false,
    },
    {
        key: 'build',
        label: 'Equipped build',
        hint: 'Stats plus only the items in use: equipment, spells, quick slots',
        character: false,
        scope: 'equipped',
        loadout: true,
    },
] as const satisfies ReadonlyArray<{
    key: string;
    label: string;
    hint: string;
    character: boolean;
    scope: ItemScope;
    loadout: boolean;
}>;

export function buildSelectionJSON(
    profile: SelectionMap<ProfileFieldKey>,
    stats: SelectionMap<StatsFieldKey>,
    containers: ContainerSelection = {},
    loadout: LoadoutSelection = {},
    world: SelectionMap<WorldFieldKey> = {},
): string {
    const out: Record<string, unknown> = {};
    const profilePairs: [string, boolean][] = [];
    for (const f of PROFILE_TEMPLATE_FIELDS) {
        if (profile[f.key] === true) profilePairs.push([f.key, true]);
    }
    const statsPairs: [string, boolean][] = [];
    for (const f of STATS_TEMPLATE_FIELDS) {
        if (stats[f.key] === true) statsPairs.push([f.key, true]);
    }
    if (profilePairs.length > 0) {
        out.profile = Object.fromEntries(profilePairs);
    }
    if (statsPairs.length > 0) {
        out.stats = Object.fromEntries(statsPairs);
    }
    if (containers.items === true) {
        out.items = true;
        if (containers.inventoryLayout === true) out.inventoryLayout = true;
        if (containers.storageLayout === true) out.storageLayout = true;
    }
    if (loadout.equipment === true) out.equipment = true;
    if (loadout.spells === true) out.spells = true;
    if (loadout.quickSlots === true) out.quickSlots = true;
    if (loadout.chestSync === true) out.chestSync = true;
    const worldKeys = WORLD_TEMPLATE_FIELDS.filter(f => world[f.key] === true).map(f => f.key);
    if (worldKeys.length > 0) out.world = Object.fromEntries(worldKeys.map(key => [key, true]));
    return JSON.stringify(out);
}

// Progress moves the story forward, so the Whole character preset leaves it to
// the user.
const WORLD_PRESET: SelectionMap<WorldFieldKey> = Object.fromEntries(
    WORLD_TEMPLATE_GROUPS.filter(group => group.key !== 'progress').flatMap(group =>
        group.fields.map(f => [f.key, true]),
    ),
);

export function parseTags(tagsText: string): string[] {
    return tagsText
        .split(',')
        .map(t => t.trim())
        .filter(t => t.length > 0);
}

export function CreateTemplateV2Modal({ charIndex, onClose, onSaved, onError }: Props) {
    const [name, setName] = useState('');
    const [description, setDescription] = useState('');
    const [author, setAuthor] = useState('');
    const [tagsText, setTagsText] = useState('');
    const [profileSelection, setProfileSelection] = useState<SelectionMap<ProfileFieldKey>>({});
    const [statsSelection, setStatsSelection] = useState<SelectionMap<StatsFieldKey>>({});
    const [includeItems, setIncludeItems] = useState(false);
    const [includeInventoryLayout, setIncludeInventoryLayout] = useState(false);
    const [includeStorageLayout, setIncludeStorageLayout] = useState(false);
    const [includeEquipment, setIncludeEquipment] = useState(false);
    const [includeSpells, setIncludeSpells] = useState(false);
    const [includeQuickSlots, setIncludeQuickSlots] = useState(false);
    const [includeChestSync, setIncludeChestSync] = useState(false);
    const [worldSelection, setWorldSelection] = useState<SelectionMap<WorldFieldKey>>({});
    const [itemScope, setItemScope] = useState<ItemScope>('all');
    const [skipKeyItems, setSkipKeyItems] = useState(false);
    const [previewing, setPreviewing] = useState(false);
    const [savingToLibrary, setSavingToLibrary] = useState(false);
    const [previewReport, setPreviewReport] = useState<templates.ImportPreviewReport | null>(null);
    // The exact canonical JSON returned by Preview. Saving persists THIS
    // payload (anti-TOCTOU): the library never re-reads the live character,
    // so the saved template is byte-identical to what the user reviewed even
    // if the character changed between Preview and Save.
    const [pendingJSON, setPendingJSON] = useState<string | null>(null);

    const dialogRef = useRef<HTMLDivElement | null>(null);
    const onDialogKeyDown = useModalEscape(onClose, previewing || savingToLibrary);
    useEffect(() => {
        dialogRef.current?.focus();
    }, []);

    const hasAnyProfile = useMemo(
        () => PROFILE_TEMPLATE_FIELDS.some(f => profileSelection[f.key] === true),
        [profileSelection],
    );
    const hasAnyStats = useMemo(
        () => STATS_TEMPLATE_FIELDS.some(f => statsSelection[f.key] === true),
        [statsSelection],
    );
    const hasAnyWorld = WORLD_TEMPLATE_FIELDS.some(f => worldSelection[f.key] === true);
    const canPreview =
        (hasAnyProfile ||
            hasAnyStats ||
            includeItems ||
            includeEquipment ||
            includeSpells ||
            includeQuickSlots ||
            includeChestSync ||
            hasAnyWorld) &&
        !previewing;
    const inventoryOrderAvailable = includeItems && scopeHasInventoryOrder(itemScope);
    const storageOrderAvailable = includeItems && scopeHasStorageOrder(itemScope);

    const selectAllProfile = useCallback(() => {
        const next: SelectionMap<ProfileFieldKey> = {};
        for (const f of PROFILE_TEMPLATE_FIELDS) next[f.key] = true;
        setProfileSelection(next);
    }, []);
    const clearProfile = useCallback(() => setProfileSelection({}), []);
    const selectAllStats = useCallback(() => {
        const next: SelectionMap<StatsFieldKey> = {};
        for (const f of STATS_TEMPLATE_FIELDS) next[f.key] = true;
        setStatsSelection(next);
    }, []);
    const clearStats = useCallback(() => setStatsSelection({}), []);

    const applyPreset = (preset: (typeof PRESETS)[number]) => {
        if (preset.character) {
            selectAllProfile();
            setProfileSelection(prev => ({ ...prev, name: false }));
        } else {
            clearProfile();
        }
        if (preset.character || preset.loadout) selectAllStats();
        else clearStats();
        setIncludeItems(true);
        setItemScope(preset.scope);
        setIncludeInventoryLayout(scopeHasInventoryOrder(preset.scope));
        setIncludeStorageLayout(scopeHasStorageOrder(preset.scope));
        setIncludeEquipment(preset.loadout);
        setIncludeSpells(preset.loadout);
        setIncludeQuickSlots(preset.loadout);
        setIncludeChestSync(preset.character);
        setWorldSelection(preset.character ? WORLD_PRESET : {});
    };

    const onPreview = useCallback(async () => {
        if (!canPreview) return;
        const selectionJSON = buildSelectionJSON(
            profileSelection,
            statsSelection,
            {
                items: includeItems,
                inventoryLayout: inventoryOrderAvailable && includeInventoryLayout,
                storageLayout: storageOrderAvailable && includeStorageLayout,
            },
            {
                equipment: includeEquipment,
                spells: includeSpells,
                quickSlots: includeQuickSlots,
                chestSync: includeChestSync,
            },
            worldSelection,
        );
        const opts = main.BuildTemplateV2ExportOptions.createFrom({
            name,
            description,
            author,
            tags: parseTags(tagsText),
            ...(includeItems && { itemScope, skipKeyItems }),
        });
        setPreviewing(true);
        try {
            const result = await PreviewBuildTemplateV2FromCharacter(charIndex, selectionJSON, opts);
            setPendingJSON(result.json ?? null);
            setPreviewReport(result.report);
        } catch (err) {
            onError?.(err);
        } finally {
            setPreviewing(false);
        }
    }, [
        charIndex,
        canPreview,
        includeItems,
        inventoryOrderAvailable,
        storageOrderAvailable,
        includeInventoryLayout,
        includeStorageLayout,
        includeEquipment,
        includeSpells,
        includeQuickSlots,
        includeChestSync,
        worldSelection,
        itemScope,
        skipKeyItems,
        profileSelection,
        statsSelection,
        name,
        description,
        author,
        tagsText,
        onError,
    ]);

    const handleSaveFromPreview = useCallback(async () => {
        if (pendingJSON === null) {
            onError?.(new Error('No preview available to save'));
            return;
        }
        setSavingToLibrary(true);
        try {
            // Persist the exact previewed payload — never re-derive from the
            // live character (that would reintroduce the Preview→Save TOCTOU).
            const entry = await SaveImportedBuildTemplateJSONToLibrary(pendingJSON);
            onSaved?.(entry);
            setPreviewReport(null);
            onClose();
        } catch (err) {
            onError?.(err);
        } finally {
            setSavingToLibrary(false);
        }
    }, [pendingJSON, onSaved, onClose, onError]);

    return (
        <div
            data-testid="create-template-v2-modal"
            role="dialog"
            aria-modal="true"
            aria-label="Create Build Template"
            ref={dialogRef}
            tabIndex={-1}
            onKeyDown={onDialogKeyDown}
            className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4"
        >
            <div className="w-full max-w-2xl rounded-lg bg-card border border-border/60 shadow-xl flex flex-col max-h-[85vh]">
                <div className="px-4 py-3 border-b border-border/60">
                    <h2 className="text-sm font-black uppercase tracking-wider">Create Build Template</h2>
                    <p className="mt-1 text-[11px] text-muted-foreground">
                        Pick a preset or tick the parts you want to share. The template carries only what is
                        ticked, taken from the current character.
                    </p>
                </div>

                <div className="px-4 py-3 space-y-4 overflow-y-auto text-[12px]">
                    <section aria-label="Presets" className="space-y-2">
                        <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                            Presets
                        </h3>
                        <div className="grid grid-cols-2 gap-2">
                            {PRESETS.map(preset => (
                                <button
                                    key={preset.key}
                                    type="button"
                                    data-testid={`create-template-v2-preset-${preset.key}`}
                                    onClick={() => applyPreset(preset)}
                                    className="rounded border border-border/60 bg-background/40 px-3 py-2 text-left hover:bg-muted/40 transition-all"
                                >
                                    <span className="block text-[12px] font-bold">{preset.label}</span>
                                    <span className="block text-[10px] text-muted-foreground">{preset.hint}</span>
                                </button>
                            ))}
                        </div>
                    </section>

                    <section aria-label="Metadata" className="space-y-2">
                        <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                            Metadata
                        </h3>
                        <label className="block">
                            <span className="text-[10px] uppercase tracking-wider text-muted-foreground">Name</span>
                            <input
                                type="text"
                                data-testid="create-template-v2-name"
                                value={name}
                                onChange={e => setName(e.target.value)}
                                className="mt-0.5 w-full rounded border border-border/60 bg-background/40 px-2 py-1 text-[12px]"
                            />
                        </label>
                        <label className="block">
                            <span className="text-[10px] uppercase tracking-wider text-muted-foreground">
                                Description
                            </span>
                            <input
                                type="text"
                                data-testid="create-template-v2-description"
                                value={description}
                                onChange={e => setDescription(e.target.value)}
                                className="mt-0.5 w-full rounded border border-border/60 bg-background/40 px-2 py-1 text-[12px]"
                            />
                        </label>
                        <label className="block">
                            <span className="text-[10px] uppercase tracking-wider text-muted-foreground">Author</span>
                            <input
                                type="text"
                                data-testid="create-template-v2-author"
                                value={author}
                                onChange={e => setAuthor(e.target.value)}
                                className="mt-0.5 w-full rounded border border-border/60 bg-background/40 px-2 py-1 text-[12px]"
                            />
                        </label>
                        <label className="block">
                            <span className="text-[10px] uppercase tracking-wider text-muted-foreground">Tags</span>
                            <input
                                type="text"
                                data-testid="create-template-v2-tags"
                                value={tagsText}
                                onChange={e => setTagsText(e.target.value)}
                                placeholder="comma-separated, e.g. pvp, rl150"
                                className="mt-0.5 w-full rounded border border-border/60 bg-background/40 px-2 py-1 text-[12px]"
                            />
                        </label>
                    </section>

                    <FieldSection
                        heading="Profile"
                        testidPrefix="create-template-v2-profile"
                        fields={PROFILE_TEMPLATE_FIELDS}
                        selection={profileSelection}
                        onToggle={(key, checked) =>
                            setProfileSelection(prev => ({ ...prev, [key]: checked }))
                        }
                        onSelectAll={selectAllProfile}
                        onClear={clearProfile}
                    />

                    <FieldSection
                        heading="Stats"
                        testidPrefix="create-template-v2-stats"
                        fields={STATS_TEMPLATE_FIELDS}
                        selection={statsSelection}
                        onToggle={(key, checked) =>
                            setStatsSelection(prev => ({ ...prev, [key]: checked }))
                        }
                        onSelectAll={selectAllStats}
                        onClear={clearStats}
                    />

                    <section aria-label="Items" className="space-y-2">
                        <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                            Items
                        </h3>
                        <p
                            data-testid="create-template-v2-containers-session-note"
                            className="text-[10px] text-muted-foreground"
                        >
                            Unsaved changes in the Sort Order workspace are not included.
                        </p>
                        <CheckRow
                            id="create-template-v2-items"
                            label="Items (inventory + storage contents)"
                            checked={includeItems}
                            onChange={next => {
                                setIncludeItems(next);
                                if (!next) {
                                    setIncludeInventoryLayout(false);
                                    setIncludeStorageLayout(false);
                                }
                            }}
                        />
                        <div className="ml-6 space-y-1">
                            <label className="flex items-center gap-2">
                                <span className={includeItems ? '' : 'text-muted-foreground/60'}>Take items from</span>
                                <select
                                    data-testid="create-template-v2-item-scope"
                                    value={itemScope}
                                    disabled={!includeItems}
                                    onChange={e => setItemScope(e.target.value as ItemScope)}
                                    className="rounded border border-border/60 bg-background/40 px-2 py-1 text-[12px] disabled:opacity-40"
                                >
                                    {ITEM_SCOPES.map(scope => (
                                        <option key={scope.key} value={scope.key}>
                                            {scope.label}
                                        </option>
                                    ))}
                                </select>
                            </label>
                            <CheckRow
                                id="create-template-v2-inventory-layout"
                                label="Keep inventory order"
                                checked={inventoryOrderAvailable && includeInventoryLayout}
                                disabled={!inventoryOrderAvailable}
                                onChange={setIncludeInventoryLayout}
                            />
                            <CheckRow
                                id="create-template-v2-storage-layout"
                                label="Keep storage order"
                                checked={storageOrderAvailable && includeStorageLayout}
                                disabled={!storageOrderAvailable}
                                onChange={setIncludeStorageLayout}
                            />
                            <CheckRow
                                id="create-template-v2-skip-key-items"
                                label="Leave out key items (cookbooks, maps, bell bearings, quest items)"
                                checked={includeItems && skipKeyItems}
                                disabled={!includeItems}
                                onChange={setSkipKeyItems}
                            />
                        </div>
                    </section>

                    <section aria-label="Loadout" className="space-y-2">
                        <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                            Loadout
                        </h3>
                        <p className="text-[10px] text-muted-foreground">
                            Empty equipment, spell and quick slots are stored too, so applying the template
                            clears them on the target.
                        </p>
                        {includeEquipment && !includeItems && (
                            <p
                                data-testid="create-template-v2-equipment-note"
                                className="text-[10px] text-warning-foreground"
                            >
                                Without Items, the target must already own the equipped items. Tick Items and
                                take “Equipped items only” to add them.
                            </p>
                        )}
                        <CheckRow
                            id="create-template-v2-equipment"
                            label="Equipment loadout (weapons, ammo, armor, talismans)"
                            checked={includeEquipment}
                            onChange={setIncludeEquipment}
                        />
                        <CheckRow
                            id="create-template-v2-spells"
                            label="Equipped spells (10 slots, or 12 with Moon of Nokstella)"
                            checked={includeSpells}
                            onChange={setIncludeSpells}
                        />
                        <CheckRow
                            id="create-template-v2-quick-slots"
                            label="Quick items, pouch and Physick mixture"
                            checked={includeQuickSlots}
                            onChange={setIncludeQuickSlots}
                        />
                        <CheckRow
                            id="create-template-v2-chest-sync"
                            label="Chest sync (which items the game refills from the chest)"
                            checked={includeChestSync}
                            onChange={setIncludeChestSync}
                        />
                    </section>

                    <p className="text-[10px] text-muted-foreground">
                        World parts only add what the target character is missing. Nothing it already has gets
                        locked, revived or undone.
                    </p>
                    {WORLD_TEMPLATE_GROUPS.map(group => (
                        <FieldSection
                            key={group.key}
                            heading={group.heading}
                            testidPrefix={`create-template-v2-world-${group.key}`}
                            fields={group.fields}
                            selection={worldSelection}
                            onToggle={(key, checked) => setWorldSelection(prev => ({ ...prev, [key]: checked }))}
                            onSelectAll={() =>
                                setWorldSelection(prev => ({
                                    ...prev,
                                    ...Object.fromEntries(group.fields.map(f => [f.key, true])),
                                }))
                            }
                            onClear={() =>
                                setWorldSelection(prev => ({
                                    ...prev,
                                    ...Object.fromEntries(group.fields.map(f => [f.key, false])),
                                }))
                            }
                        />
                    ))}
                    {(worldSelection.bosses || worldSelection.quests) && (
                        <p data-testid="create-template-v2-world-progress-note" className="text-[10px] text-warning-foreground">
                            Bosses and NPC Quests move the story of the target character forward. SaveForge knows
                            only the quest steps shown on the World tab.
                        </p>
                    )}
                </div>

                <div className="px-4 py-3 border-t border-border/60 flex items-center justify-end gap-2">
                    <button
                        type="button"
                        data-testid="create-template-v2-cancel"
                        onClick={onClose}
                        disabled={previewing || savingToLibrary}
                        className="px-3 py-1 text-[10px] font-black uppercase tracking-wider rounded border border-border/60 text-muted-foreground hover:text-foreground hover:bg-muted/40 transition-all disabled:opacity-40"
                    >
                        Cancel
                    </button>
                    <button
                        type="button"
                        data-testid="create-template-v2-preview"
                        onClick={onPreview}
                        disabled={!canPreview}
                        className={`px-3 py-1 text-[10px] font-black uppercase tracking-wider rounded transition-all ${
                            canPreview
                                ? 'bg-blue-700/80 text-white hover:bg-blue-700 shadow-sm'
                                : 'opacity-40 cursor-not-allowed bg-muted/20 text-muted-foreground'
                        }`}
                    >
                        {previewing ? 'Previewing…' : 'Preview'}
                    </button>
                </div>
            </div>

            {previewReport && (
                <ImportTemplatePreviewModal
                    report={previewReport}
                    onClose={() => setPreviewReport(null)}
                    onSaveToLibrary={handleSaveFromPreview}
                    savingToLibrary={savingToLibrary}
                />
            )}
        </div>
    );
}

function CheckRow({
    id,
    label,
    checked,
    disabled = false,
    onChange,
}: {
    id: string;
    label: string;
    checked: boolean;
    disabled?: boolean;
    onChange: (checked: boolean) => void;
}) {
    return (
        <div className="flex items-center gap-2">
            <input
                type="checkbox"
                id={id}
                data-testid={id}
                checked={checked}
                disabled={disabled}
                onChange={e => onChange(e.target.checked)}
            />
            <label
                htmlFor={id}
                className={`select-none ${disabled ? 'cursor-not-allowed text-muted-foreground/60' : 'cursor-pointer'}`}
            >
                {label}
            </label>
        </div>
    );
}

interface FieldSectionProps<K extends string> {
    heading: string;
    testidPrefix: string;
    fields: ReadonlyArray<{ key: K; label: string }>;
    selection: SelectionMap<K>;
    onToggle: (key: K, checked: boolean) => void;
    onSelectAll: () => void;
    onClear: () => void;
}

function FieldSection<K extends string>({
    heading,
    testidPrefix,
    fields,
    selection,
    onToggle,
    onSelectAll,
    onClear,
}: FieldSectionProps<K>) {
    return (
        <section aria-label={heading} className="space-y-2">
            <div className="flex items-center justify-between">
                <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">{heading}</h3>
                <div className="flex items-center gap-1">
                    <button
                        type="button"
                        data-testid={`${testidPrefix}-select-all`}
                        onClick={onSelectAll}
                        className="px-2 py-0.5 text-[10px] font-black uppercase tracking-wider rounded border border-border/60 text-muted-foreground hover:text-foreground hover:bg-muted/40 transition-all"
                    >
                        Select all {heading.toLowerCase()}
                    </button>
                    <button
                        type="button"
                        data-testid={`${testidPrefix}-clear`}
                        onClick={onClear}
                        className="px-2 py-0.5 text-[10px] font-black uppercase tracking-wider rounded border border-border/60 text-muted-foreground hover:text-foreground hover:bg-muted/40 transition-all"
                    >
                        Clear {heading.toLowerCase()}
                    </button>
                </div>
            </div>
            <ul className="grid grid-cols-2 gap-x-3 gap-y-1">
                {fields.map(f => (
                    <li key={f.key} className="flex items-center gap-2">
                        <input
                            type="checkbox"
                            id={`${testidPrefix}-${f.key}`}
                            data-testid={`${testidPrefix}-${f.key}`}
                            checked={selection[f.key] === true}
                            onChange={e => onToggle(f.key, e.target.checked)}
                        />
                        <label htmlFor={`${testidPrefix}-${f.key}`} className="cursor-pointer select-none">
                            {f.label}
                        </label>
                    </li>
                ))}
            </ul>
        </section>
    );
}
