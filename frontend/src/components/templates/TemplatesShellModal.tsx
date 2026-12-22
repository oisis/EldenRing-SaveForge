import { useCallback, useEffect, useRef, useState } from 'react';
import toast from '../../lib/toast';
import {
    ApplyBuildTemplateV2FromLibraryToCharacter,
    ApplyBuildTemplateV2ToCharacterJSON,
    ExportLibraryBuildTemplateAsYAMLToFile,
    GetActiveInventoryEditSessionForCharacter,
    PreviewBuildTemplateFromLibrary,
    PreviewBuildTemplateImportYAMLFromFile,
    PreviewBuildTemplateImportYAMLFromURL,
    SaveImportedBuildTemplateJSONToLibrary,
} from '../../../wailsjs/go/main/App';
import { application as main, templates } from '../../../wailsjs/go/models';
import { TemplateLibraryModal } from './TemplateLibraryModal';
import { ImportTemplatePreviewModal, isCancelledPreview } from './ImportTemplatePreviewModal';
import { CreateTemplateV2Modal } from './CreateTemplateV2Modal';
import { ApplyOverridesModal, CharacterOverridePayload } from './ApplyOverridesPanel';
import { WeaponOverridePayload } from './WeaponLevelOverridePanel';
import { ImportTemplateFromURLModal } from './ImportTemplateFromURLModal';
import { useModalEscape } from './useModalEscape';

// TemplatesShellModal is the sidebar-mounted Templates surface: the library,
// creating a template from the selected character, importing YAML from a file or
// URL, and applying a template to the selected character.
//
// Every apply goes straight to the character in memory as one undoable change
// (ApplyTemplateV2Options.direct). It needs no Sort Order workspace; the backend
// refuses only when one is open with unsaved changes.
//
// The canonical JSON a YAML preview returns is held in component state and
// passed on verbatim, so the file is never re-read between Preview and Save or
// Apply.

interface Props {
    onClose: () => void;
    // charIndex/saveLoaded gate the Phase 3D.2b "Create from Character…"
    // action and the Phase 5D.1 v2 library-apply confirm flow. The
    // library listing remains usable without a loaded save; only the
    // create and v2 apply buttons react to them.
    charIndex?: number;
    saveLoaded?: boolean;
    // onCharacterTemplateApplied fires after a successful v2 library
    // apply so App can refresh sidebar / undo depth / tab state. The
    // backend has already mutated the slot in RAM by this point; the
    // callback is the bridge from shell-local apply to global state.
    onCharacterTemplateApplied?: (charIndex: number) => void;
}

// ImportedYAMLPreview bundles the report with the canonical JSON the
// backend re-serialised from the parsed YAML. The string is fed back to
// SaveImportedBuildTemplateJSONToLibrary so the bytes that pass through
// validation in Preview are the exact bytes persisted at Save time.
interface ImportedYAMLPreview {
    report: templates.ImportPreviewReport;
    canonicalJSON: string;
    path: string;
}

// OverridesSource — Phase 6. Identifies which surface opened the
// overrides modal so the success / failure handler can:
//   * close the right parent state (importedPreview vs library row),
//   * surface the right label in the toast,
//   * leave fast-Apply paths from the library untouched.
type OverridesSource =
    | { kind: 'import'; canonicalJSON: string; sourceLabel: string; path: string }
    | { kind: 'library'; canonicalJSON: string; sourceLabel: string; entryID: string };

const ITEMS_SECTION = 'items';
const INVENTORY_LAYOUT_SECTION = 'inventoryLayout';
const STORAGE_LAYOUT_SECTION = 'storageLayout';
const ITEM_APPLY_MODE_ADD_MISSING = 'addMissing';
const LAYOUT_APPLY_MODE_REORDER_ONLY = 'reorderOnly';

// canonicalJSONHasSelection returns true when the canonical JSON's
// selection nominates the given section key. Truthy when the value is
// `true`, an object with `all: true`, or any object with at least one
// concrete child entry. Used to gate per-section rewrites (e.g. explicit
// mode injection) and the per-section session check on the JSON apply
// path.
function canonicalJSONHasSelection(canonical: string, sectionKey: string): boolean {
    if (!canonical) return false;
    try {
        const parsed = JSON.parse(canonical) as { selection?: Record<string, unknown> };
        const sel = parsed?.selection?.[sectionKey];
        if (sel === undefined || sel === null) return false;
        if (typeof sel === 'boolean') return sel;
        if (typeof sel === 'object') {
            const obj = sel as Record<string, unknown>;
            if (obj.all === true) return true;
            return Object.keys(obj).length > 0;
        }
        return false;
    } catch {
        return false;
    }
}

function canonicalJSONHasItems(canonical: string): boolean {
    return canonicalJSONHasSelection(canonical, ITEMS_SECTION);
}

function canonicalJSONHasInventoryLayout(canonical: string): boolean {
    return canonicalJSONHasSelection(canonical, INVENTORY_LAYOUT_SECTION);
}

function canonicalJSONHasStorageLayout(canonical: string): boolean {
    return canonicalJSONHasSelection(canonical, STORAGE_LAYOUT_SECTION);
}

function canonicalJSONHasAnyLayout(canonical: string): boolean {
    return (
        canonicalJSONHasInventoryLayout(canonical) ||
        canonicalJSONHasStorageLayout(canonical)
    );
}

// injectExplicitApplyDefaults rewrites the canonical JSON so its
// applyOptions block carries the UI's explicit defaults on the wire:
//   - items → mode = "addMissing"
//   - inventoryLayout → mode = "reorderOnly"
//   - storageLayout → mode = "reorderOnly"
// Phase 8D.1 / 8E.1 backends both default these modes when the option
// is nil, but the UI sends them explicitly so the intent is testable
// from the JSON payload itself. Pass-through on any parse error so the
// caller never blocks on a rewrite failure — the backend will surface
// the underlying issue.
function injectExplicitApplyDefaults(canonical: string): string {
    if (!canonical) return canonical;
    const wantItems = canonicalJSONHasItems(canonical);
    const wantInvLayout = canonicalJSONHasInventoryLayout(canonical);
    const wantStoLayout = canonicalJSONHasStorageLayout(canonical);
    if (!wantItems && !wantInvLayout && !wantStoLayout) return canonical;
    try {
        const parsed = JSON.parse(canonical) as Record<string, unknown>;
        const ao = (parsed.applyOptions as Record<string, unknown> | undefined) ?? {};
        let mutated = false;
        if (wantItems) {
            const items = (ao.items as Record<string, unknown> | undefined) ?? {};
            if (items.mode !== ITEM_APPLY_MODE_ADD_MISSING) {
                items.mode = ITEM_APPLY_MODE_ADD_MISSING;
                ao.items = items;
                mutated = true;
            }
        }
        if (wantInvLayout) {
            const il = (ao.inventoryLayout as Record<string, unknown> | undefined) ?? {};
            if (il.mode !== LAYOUT_APPLY_MODE_REORDER_ONLY) {
                il.mode = LAYOUT_APPLY_MODE_REORDER_ONLY;
                ao.inventoryLayout = il;
                mutated = true;
            }
        }
        if (wantStoLayout) {
            const sl = (ao.storageLayout as Record<string, unknown> | undefined) ?? {};
            if (sl.mode !== LAYOUT_APPLY_MODE_REORDER_ONLY) {
                sl.mode = LAYOUT_APPLY_MODE_REORDER_ONLY;
                ao.storageLayout = sl;
                mutated = true;
            }
        }
        if (!mutated) return canonical;
        parsed.applyOptions = ao;
        return JSON.stringify(parsed);
    } catch {
        return canonical;
    }
}

// fetchActiveSessionID resolves the current session ID for the given
// character via the read-only Wails endpoint, or undefined when there is none.
async function fetchActiveSessionID(charIndex: number): Promise<string | undefined> {
    try {
        const res = await GetActiveInventoryEditSessionForCharacter(charIndex);
        if (res && res.active && res.sessionID) {
            return res.sessionID;
        }
    } catch {
        // Best-effort: the backend checks the session itself.
    }
    return undefined;
}

// nothingToApply is a finished apply that found the character already matching
// the template: not applied, and no error either.
function nothingToApply(result: main.ApplyTemplateV2Result): boolean {
    return !result.applied && result.preview?.ok === true && (result.preview.errors?.length ?? 0) === 0;
}

const NOTHING_TO_APPLY_MESSAGE = 'Nothing to change: the character already has everything this template can apply.';

export function TemplatesShellModal({ onClose, charIndex, saveLoaded, onCharacterTemplateApplied }: Props) {
    const [libraryPreview, setLibraryPreview] = useState<templates.ImportPreviewReport | null>(null);
    const [importedPreview, setImportedPreview] = useState<ImportedYAMLPreview | null>(null);
    const [importing, setImporting] = useState(false);
    const [savingToLibrary, setSavingToLibrary] = useState(false);
    const [applyingV2FromImport, setApplyingV2FromImport] = useState(false);
    const [createTemplateOpen, setCreateTemplateOpen] = useState(false);
    const [urlImportOpen, setURLImportOpen] = useState(false);
    // Phase 6 — apply-with-overrides shared state. A single modal handles
    // both the direct-import and the library entry-points; the source
    // discriminator decides which parent state to close + which label to
    // surface in the toast.
    const [overridesSource, setOverridesSource] = useState<OverridesSource | null>(null);
    const [applyingV2WithOverrides, setApplyingV2WithOverrides] = useState(false);
    const [openingOverridesFromLibrary, setOpeningOverridesFromLibrary] = useState(false);
    // libraryReloadSignal tells TemplateLibraryModal to re-run its
    // ListBuildTemplateLibrary fetch without unmounting. Bumping the
    // signal after a successful YAML import surfaces the new entry
    // immediately while preserving the modal's existing state
    // (selection, edit mode, etc.).
    const [libraryReloadSignal, setLibraryReloadSignal] = useState(0);
    // Apply result modal state. Items/layout applies always open it for
    // counts; every other apply opens it when the backend returned warnings.
    // This prevents fail-soft equipment/spell skips from being hidden behind
    // an otherwise-successful toast.
    const [applyResult, setApplyResult] = useState<
        | {
              sourceLabel: string;
              charIndex: number;
              result: main.ApplyTemplateV2Result;
              showItemCounts: boolean;
          }
        | null
    >(null);

    const refreshLibrary = useCallback(() => {
        setLibraryReloadSignal(s => s + 1);
    }, []);

    const onExportAsYAML = useCallback(
        async (entry: templates.LibraryTemplateEntry) => {
            const result = await ExportLibraryBuildTemplateAsYAMLToFile(entry.id);
            // Backend returns an empty Path when the user cancelled the
            // native save-file dialog. Silent no-op for cancel, toast on
            // real success.
            if (result?.path) {
                toast.success(`Template "${entry.name || entry.id}" exported as YAML to ${result.path}`);
            }
        },
        [],
    );

    // Phase 9 — URL import. The modal owns input + in-flight state +
    // inline error rendering; the shell owns the Wails call and the
    // downstream importedPreview state. On success we close the URL
    // modal and let the existing ImportTemplatePreviewModal take over,
    // identically to the file-import path. On guard rejection the
    // backend returns a LoadedTemplatePreview with Report.OK=false and
    // a single error — we surface it back to the URL modal so the user
    // can fix and retry without losing their URL.
    const onURLImportPreview = useCallback(
        async (rawURL: string): Promise<{ ok: true } | { ok: false; error: string }> => {
            try {
                const bundle = await PreviewBuildTemplateImportYAMLFromURL(rawURL);
                if (!bundle) {
                    return { ok: false, error: 'Empty response from backend.' };
                }
                const reportOK = bundle.report?.ok === true;
                if (!reportOK) {
                    const firstErr = bundle.report?.errors?.[0]?.message ?? 'URL import was rejected.';
                    return { ok: false, error: firstErr };
                }
                setImportedPreview({
                    report: bundle.report,
                    canonicalJSON: bundle.json ?? '',
                    path: bundle.path ?? rawURL,
                });
                setURLImportOpen(false);
                return { ok: true };
            } catch (err) {
                return { ok: false, error: String(err) };
            }
        },
        [],
    );

    const onImportYAML = useCallback(async () => {
        if (importing) return;
        setImporting(true);
        try {
            const bundle = await PreviewBuildTemplateImportYAMLFromFile();
            if (!bundle || isCancelledPreview(bundle.report)) {
                // User backed out of the open-file dialog. Silent no-op.
                return;
            }
            setImportedPreview({
                report: bundle.report,
                canonicalJSON: bundle.json ?? '',
                path: bundle.path ?? '',
            });
        } catch (err) {
            toast.error(`Templates: ${String(err)}`);
        } finally {
            setImporting(false);
        }
    }, [importing]);

    const onLibraryError = useCallback((err: unknown) => toast.error(`Templates: ${String(err)}`), []);
    const onLibraryApplied = useCallback(() => {
        /* v1 Apply requires sessionID; shell passes "" so v1 Apply is
           always disabled here. v2 entries route through onApplyV2
           instead, so this v1 callback never fires from the shell. */
    }, []);
    const onLibraryPreviewed = useCallback((preview: main.LoadedTemplatePreview) => {
        // Preview of an existing library entry — read-only, no Save to
        // Library, no Apply. Routed to a separate state slot so the
        // imported-YAML preview cannot be confused with it.
        setLibraryPreview(preview.report);
    }, []);
    const onLibraryDeleted = useCallback(
        (id: string) => toast.success(`Template ${id} deleted from library.`),
        [],
    );
    const onLibraryRefreshed = useCallback(
        (list: templates.LibraryTemplateEntry[]) => toast.success(`Template library refreshed (${list.length} entries).`),
        [],
    );

    const handleApplyV2FromLibrary = useCallback(
        async (entry: templates.LibraryTemplateEntry, replaceItems: boolean) => {
            // The library modal disables the button under the same
            // conditions, but the guard belongs here too — the parent
            // owns the bindings call and must never invoke it without a
            // loaded save + selected character.
            if (!saveLoaded || charIndex === undefined) {
                const msg = 'Load a save and select a character before applying a v2 template.';
                toast.error(`Templates: ${msg}`);
                throw new Error(msg);
            }
            const selectedSections = entry.selectedSections ?? [];
            const hasItems = selectedSections.includes(ITEMS_SECTION);
            const hasLayout =
                selectedSections.includes(INVENTORY_LAYOUT_SECTION) ||
                selectedSections.includes(STORAGE_LAYOUT_SECTION);
            const sessionID = await fetchActiveSessionID(charIndex);
            // Phase 8D.3 / 8E.2 — for items- or layout-bearing library
            // entries we want applyOptions.items.mode and
            // applyOptions.{inventory,storage}Layout.mode to land on
            // the wire explicitly, mirroring the imported preview /
            // overrides apply paths.
            // ApplyBuildTemplateV2FromLibraryToCharacter accepts only
            // (charIdx, id, opts) and the entry's stored applyOptions
            // are read inside the backend with no per-call override
            // hook, so we route via PreviewBuildTemplateFromLibrary
            // (which returns canonical JSON) + the JSON apply binding.
            // Profile/stats/equipment/spells-only entries skip the
            // round-trip and stay on the FromLibrary path. The two
            // backends share applyBuildTemplateV2 internally —
            // switching paths does not change semantics.
            const needsJSONRoute = hasItems || hasLayout;
            let result: main.ApplyTemplateV2Result;
            try {
                if (needsJSONRoute) {
                    const preview = await PreviewBuildTemplateFromLibrary(entry.id);
                    if (!preview.report?.ok) {
                        const firstErr =
                            preview.report?.errors?.[0]?.message ?? 'Library preview rejected.';
                        toast.error(`Templates: ${firstErr}`);
                        throw new Error(firstErr);
                    }
                    const payloadJSON = injectExplicitApplyDefaults(preview.json ?? '');
                    result = await ApplyBuildTemplateV2ToCharacterJSON(
                        charIndex,
                        payloadJSON,
                        main.ApplyTemplateV2Options.createFrom({
                            mode: 'append',
                            sessionID: sessionID ?? '',
                            direct: true,
                            replaceItems,
                        }),
                    );
                } else {
                    result = await ApplyBuildTemplateV2FromLibraryToCharacter(
                        charIndex,
                        entry.id,
                        main.ApplyTemplateV2Options.createFrom({
                            mode: 'append',
                            sessionID: sessionID ?? '',
                            direct: true,
                            replaceItems,
                        }),
                    );
                }
            } catch (err) {
                toast.error(`Templates: ${String(err)}`);
                throw err;
            }
            if (nothingToApply(result)) {
                toast(NOTHING_TO_APPLY_MESSAGE);
                if ((result.preview?.warnings?.length ?? 0) > 0) {
                    setApplyResult({ sourceLabel: entry.name || entry.id, charIndex, result, showItemCounts: hasItems });
                }
                return;
            }
            if (!result.applied) {
                const firstErr = result.preview?.errors?.[0]?.message ?? 'Apply did not complete.';
                toast.error(`Templates: ${firstErr}`);
                throw new Error(firstErr);
            }
            const sourceLabel = entry.name || entry.id;
            toast.success(`Applied "${sourceLabel}" to character slot ${charIndex + 1}.`);
            if ((result.skippedFields ?? []).includes('profile.class')) {
                // toast() is the info channel in this codebase — see lib/toast.ts.
                toast('The starting class was not changed.');
            }
            onCharacterTemplateApplied?.(charIndex);
            if (hasItems || hasLayout || (result.preview?.warnings?.length ?? 0) > 0) {
                setApplyResult({ sourceLabel, charIndex, result, showItemCounts: hasItems });
            }
        },
        [saveLoaded, charIndex, onCharacterTemplateApplied],
    );

    const onCreateV2Saved = useCallback(
        (entry: templates.LibraryTemplateEntry) => {
            toast.success(`Template "${entry.name || entry.id}" saved to library.`);
            setCreateTemplateOpen(false);
            refreshLibrary();
        },
        [refreshLibrary],
    );
    const onCreateV2Error = useCallback((err: unknown) => {
        toast.error(`Templates: ${String(err)}`);
    }, []);

    const createDisabled = !saveLoaded || charIndex === undefined;
    const createTitle = !saveLoaded
        ? 'Load a save to create a character template'
        : charIndex === undefined
            ? 'Select a character to create a template'
            : 'Create template from selected character';

    const onSaveImportedToLibrary = useCallback(async () => {
        if (!importedPreview) return;
        if (!importedPreview.report.ok) return;
        if (!importedPreview.canonicalJSON) return;
        if (savingToLibrary) return;
        setSavingToLibrary(true);
        try {
            const entry = await SaveImportedBuildTemplateJSONToLibrary(importedPreview.canonicalJSON);
            toast.success(`Template "${entry.name || entry.id}" saved to library.`);
            setImportedPreview(null);
            refreshLibrary();
        } catch (err) {
            toast.error(`Templates: ${String(err)}`);
        } finally {
            setSavingToLibrary(false);
        }
    }, [importedPreview, savingToLibrary, refreshLibrary]);

    const handleOpenOverridesFromImport = useCallback(() => {
        if (!importedPreview) return;
        if (!importedPreview.report.ok) return;
        if (!importedPreview.canonicalJSON) return;
        if (!saveLoaded || charIndex === undefined) return;
        if (applyingV2FromImport) return;
        setOverridesSource({
            kind: 'import',
            canonicalJSON: importedPreview.canonicalJSON,
            sourceLabel: importedPreview.path
                ? `Imported YAML — ${importedPreview.path}`
                : 'Imported YAML',
            path: importedPreview.path,
        });
    }, [importedPreview, saveLoaded, charIndex, applyingV2FromImport]);

    const handleOpenOverridesFromLibrary = useCallback(
        async (entry: templates.LibraryTemplateEntry) => {
            if (!saveLoaded || charIndex === undefined) {
                toast.error('Templates: Load a save and select a character before applying a v2 template.');
                return;
            }
            if (openingOverridesFromLibrary) return;
            setOpeningOverridesFromLibrary(true);
            try {
                const preview = await PreviewBuildTemplateFromLibrary(entry.id);
                const canonical = preview?.json ?? '';
                if (!canonical) {
                    toast.error('Templates: Library entry has no canonical JSON to edit.');
                    return;
                }
                if (preview && !preview.report.ok) {
                    const firstErr = preview.report.errors?.[0]?.message ?? 'Library entry failed validation.';
                    toast.error(`Templates: ${firstErr}`);
                    return;
                }
                setOverridesSource({
                    kind: 'library',
                    canonicalJSON: canonical,
                    sourceLabel: `Library — ${entry.name || entry.id}`,
                    entryID: entry.id,
                });
            } catch (err) {
                toast.error(`Templates: ${String(err)}`);
            } finally {
                setOpeningOverridesFromLibrary(false);
            }
        },
        [saveLoaded, charIndex, openingOverridesFromLibrary],
    );

    const handleConfirmOverrides = useCallback(
        async (
            mutatedJSON: string,
            weaponOverride: WeaponOverridePayload,
            characterOverride: CharacterOverridePayload,
            replaceItems: boolean,
        ) => {
            if (!overridesSource) return;
            if (!saveLoaded || charIndex === undefined) return;
            if (applyingV2WithOverrides) return;
            const hasItems = canonicalJSONHasItems(mutatedJSON);
            const hasLayout = canonicalJSONHasAnyLayout(mutatedJSON);
            const sessionID = await fetchActiveSessionID(charIndex);
            // Phase 8D.2 / 8E.2 — surface the explicit addMissing and
            // layout reorderOnly modes on the wire when their respective
            // sections are part of this apply. injectExplicitApplyDefaults
            // is a no-op when none of items / inventoryLayout /
            // storageLayout are selected.
            const payloadJSON =
                hasItems || hasLayout
                    ? injectExplicitApplyDefaults(mutatedJSON)
                    : mutatedJSON;
            setApplyingV2WithOverrides(true);
            try {
                // Phase 7a.2 — runtime weapon level override travels as
                // an ApplyTemplateV2Options field, not inside the
                // canonical JSON. Profile/stats-only templates skip the
                // weapon panel entirely and weaponOverride is undefined;
                // the createFrom call passes through omitted fields
                // unchanged.
                const result = await ApplyBuildTemplateV2ToCharacterJSON(
                    charIndex,
                    payloadJSON,
                    main.ApplyTemplateV2Options.createFrom({
                        mode: 'append',
                        sessionID: sessionID ?? '',
                        direct: true,
                        replaceItems,
                        weaponLevelOverride: weaponOverride,
                        deriveLevelFromStats: characterOverride.deriveLevelFromStats,
                        classOverride: characterOverride.classOverride,
                    }),
                );
                if (nothingToApply(result)) {
                    toast(NOTHING_TO_APPLY_MESSAGE);
                    const sourceLabel = overridesSource.sourceLabel;
                    setOverridesSource(null);
                    if ((result.preview?.warnings?.length ?? 0) > 0) {
                        setApplyResult({ sourceLabel, charIndex, result, showItemCounts: hasItems });
                    }
                    return;
                }
                if (!result.applied) {
                    const firstErr = result.preview?.errors?.[0]?.message ?? 'Apply did not complete.';
                    toast.error(`Templates: ${firstErr}`);
                    return;
                }
                toast.success(
                    `Applied ${overridesSource.sourceLabel} with overrides to character slot ${charIndex + 1}.`,
                );
                onCharacterTemplateApplied?.(charIndex);
                if (overridesSource.kind === 'import') {
                    setImportedPreview(null);
                }
                const sourceLabel = overridesSource.sourceLabel;
                setOverridesSource(null);
                if (hasItems || hasLayout || (result.preview?.warnings?.length ?? 0) > 0) {
                    setApplyResult({ sourceLabel, charIndex, result, showItemCounts: hasItems });
                }
            } catch (err) {
                toast.error(`Templates: ${String(err)}`);
            } finally {
                setApplyingV2WithOverrides(false);
            }
        },
        [overridesSource, saveLoaded, charIndex, applyingV2WithOverrides, onCharacterTemplateApplied],
    );

    const handleCancelOverrides = useCallback(() => {
        if (applyingV2WithOverrides) return;
        setOverridesSource(null);
    }, [applyingV2WithOverrides]);

    const handleApplyV2FromImportedPreview = useCallback(async (replaceItems: boolean) => {
        // Defensive parent-side guards. The modal already disables the
        // button under the same conditions, but we never want to invoke
        // the v2 apply binding without a loaded save + selected character
        // + non-empty canonical JSON from the preview.
        if (!importedPreview) return;
        if (!importedPreview.report.ok) return;
        if (!importedPreview.canonicalJSON) return;
        if (!saveLoaded || charIndex === undefined) return;
        if (applyingV2FromImport) return;
        const selectedSections = importedPreview.report.summary?.selectedSections ?? [];
        const hasItems = selectedSections.includes(ITEMS_SECTION);
        const hasLayout =
            selectedSections.includes(INVENTORY_LAYOUT_SECTION) ||
            selectedSections.includes(STORAGE_LAYOUT_SECTION);
        const sessionID = await fetchActiveSessionID(charIndex);
        // Phase 8D.2 / 8E.2 — make addMissing (items) and reorderOnly
        // (inventoryLayout / storageLayout) intents explicit on the
        // wire. injectExplicitApplyDefaults is a no-op when none of
        // these sections are selected.
        const payloadJSON =
            hasItems || hasLayout
                ? injectExplicitApplyDefaults(importedPreview.canonicalJSON)
                : importedPreview.canonicalJSON;
        setApplyingV2FromImport(true);
        try {
            const result = await ApplyBuildTemplateV2ToCharacterJSON(
                charIndex,
                payloadJSON,
                main.ApplyTemplateV2Options.createFrom({
                    mode: 'append',
                    sessionID: sessionID ?? '',
                    direct: true,
                    replaceItems,
                }),
            );
            if (nothingToApply(result)) {
                toast(NOTHING_TO_APPLY_MESSAGE);
                if ((result.preview?.warnings?.length ?? 0) > 0) {
                    setApplyResult({ sourceLabel: 'imported template', charIndex, result, showItemCounts: hasItems });
                }
                return;
            }
            if (!result.applied) {
                const firstErr = result.preview?.errors?.[0]?.message ?? 'Apply did not complete.';
                toast.error(`Templates: ${firstErr}`);
                return;
            }
            const label = importedPreview.path
                ? `imported template (${importedPreview.path})`
                : 'imported template';
            toast.success(`Applied ${label} to character slot ${charIndex + 1}.`);
            if ((result.skippedFields ?? []).includes('profile.class')) {
                toast('The starting class was not changed.');
            }
            onCharacterTemplateApplied?.(charIndex);
            setImportedPreview(null);
            // Items/layout always show their counters. Other sections show
            // this report only when fail-soft warnings need user attention.
            if (hasItems || hasLayout || (result.preview?.warnings?.length ?? 0) > 0) {
                setApplyResult({
                    sourceLabel: label,
                    charIndex,
                    result,
                    showItemCounts: hasItems,
                });
            }
        } catch (err) {
            toast.error(`Templates: ${String(err)}`);
        } finally {
            setApplyingV2FromImport(false);
        }
    }, [importedPreview, saveLoaded, charIndex, applyingV2FromImport, onCharacterTemplateApplied]);

    return (
        <>
            <TemplateLibraryModal
                sessionID=""
                allowApply
                title="Templates"
                onClose={onClose}
                onApplied={onLibraryApplied}
                onError={onLibraryError}
                onPreviewed={onLibraryPreviewed}
                onExportAsYAML={onExportAsYAML}
                reloadSignal={libraryReloadSignal}
                onDeleted={onLibraryDeleted}
                onRefreshed={onLibraryRefreshed}
                charIndex={charIndex}
                saveLoaded={saveLoaded}
                onApplyV2={handleApplyV2FromLibrary}
                onApplyV2WithOverrides={handleOpenOverridesFromLibrary}
                headerExtras={
                    <>
                        <button
                            type="button"
                            data-testid="templates-shell-create-v2"
                            onClick={() => setCreateTemplateOpen(true)}
                            disabled={createDisabled}
                            title={createTitle}
                            aria-label={createTitle}
                            className="px-3 py-1 text-[10px] font-black uppercase tracking-wider rounded border border-border/60 text-muted-foreground hover:text-foreground hover:bg-muted/40 transition-all disabled:opacity-40"
                        >
                            Create from Character…
                        </button>
                        <button
                            type="button"
                            data-testid="templates-shell-import-yaml"
                            onClick={onImportYAML}
                            disabled={importing}
                            title="Read a public Build Template YAML file and preview before saving to your library."
                            className="px-3 py-1 text-[10px] font-black uppercase tracking-wider rounded border border-border/60 text-muted-foreground hover:text-foreground hover:bg-muted/40 transition-all disabled:opacity-40"
                        >
                            {importing ? 'Opening…' : 'Import YAML from File…'}
                        </button>
                        <button
                            type="button"
                            data-testid="templates-shell-import-url"
                            onClick={() => setURLImportOpen(true)}
                            title="Fetch a public Build Template YAML from an https:// URL under strict SSRF guards."
                            className="px-3 py-1 text-[10px] font-black uppercase tracking-wider rounded border border-border/60 text-muted-foreground hover:text-foreground hover:bg-muted/40 transition-all"
                        >
                            Import from URL…
                        </button>
                    </>
                }
            />
            {libraryPreview && (
                <ImportTemplatePreviewModal
                    report={libraryPreview}
                    onClose={() => setLibraryPreview(null)}
                />
            )}
            {importedPreview && (
                <ImportTemplatePreviewModal
                    report={importedPreview.report}
                    onClose={() => setImportedPreview(null)}
                    onSaveToLibrary={onSaveImportedToLibrary}
                    savingToLibrary={savingToLibrary}
                    onApplyV2={handleApplyV2FromImportedPreview}
                    applyingV2={applyingV2FromImport}
                    charIndex={charIndex}
                    saveLoaded={saveLoaded}
                    onApplyV2WithOverrides={handleOpenOverridesFromImport}
                />
            )}
            {overridesSource && (
                <ApplyOverridesModal
                    sourceLabel={overridesSource.sourceLabel}
                    canonicalJSON={overridesSource.canonicalJSON}
                    charIndex={charIndex}
                    onCancel={handleCancelOverrides}
                    onConfirm={handleConfirmOverrides}
                    applying={applyingV2WithOverrides}
                />
            )}
            {urlImportOpen && (
                <ImportTemplateFromURLModal
                    onPreview={onURLImportPreview}
                    onCancel={() => setURLImportOpen(false)}
                />
            )}
            {createTemplateOpen && saveLoaded && charIndex !== undefined && (
                <CreateTemplateV2Modal
                    charIndex={charIndex}
                    onClose={() => setCreateTemplateOpen(false)}
                    onSaved={onCreateV2Saved}
                    onError={onCreateV2Error}
                />
            )}
            {applyResult && (
                <ApplyResultModal
                    sourceLabel={applyResult.sourceLabel}
                    charIndex={applyResult.charIndex}
                    result={applyResult.result}
                    showItemCounts={applyResult.showItemCounts}
                    onClose={() => setApplyResult(null)}
                />
            )}
        </>
    );
}

// ApplyResultModal surfaces actionable ApplyTemplateV2Result detail.
// Items/layout applies show counters; any template section can open the modal
// when preview.warnings contains a fail-soft skip. This is especially important
// for equipment, where one missing exact item variant skips only that slot.
//
// Phase 8D.4 follow-up: backend AppliedFields currently emits the
// literal "items" string rather than per-entry IDs. Once that lands,
// the Added section can list the actual entryIDs that materialised
// (today only counts come from inventoryItemsApplied /
// storageItemsApplied). Warnings already carry entryID prefixes in
// their `message` field — we render those as-is.
interface ApplyResultModalProps {
    sourceLabel: string;
    charIndex: number;
    result: main.ApplyTemplateV2Result;
    showItemCounts: boolean;
    onClose: () => void;
}

// WARNING_PREVIEW_LIMIT — Phase 8D.3 polish: cap each warning section
// at this many lines, with a "+ N more (total: X)" suffix when the
// real list is longer. Limit chosen so a 200-entry add-missing apply
// with a fully-occupied inventory still fits on a single 80-vh modal
// without scrolling jail.
const WARNING_PREVIEW_LIMIT = 5;

interface WarningGroupProps {
    testId: string;
    title: string;
    items: templates.ImportPreviewIssue[];
    tone: 'muted' | 'amber';
    showCodePrefix?: boolean;
}

function WarningGroup({
    testId,
    title,
    items,
    tone,
    showCodePrefix = false,
}: WarningGroupProps) {
    if (items.length === 0) return null;
    const visible = items.slice(0, WARNING_PREVIEW_LIMIT);
    const hiddenCount = Math.max(0, items.length - visible.length);
    const headerClass =
        tone === 'amber'
            ? 'text-[10px] font-bold uppercase tracking-wider text-amber-800 dark:text-amber-300'
            : 'text-[10px] font-bold uppercase tracking-wider text-muted-foreground';
    const itemClass = tone === 'amber' ? 'text-foreground' : 'text-muted-foreground';
    const sectionClass =
        tone === 'amber'
            ? 'space-y-1 rounded border border-amber-500/40 bg-amber-500/10 p-2'
            : 'space-y-1';
    return (
        <section
            data-testid={testId}
            aria-label={title}
            data-warning-severity="info"
            className={sectionClass}
        >
            <h3 className={headerClass}>
                {title} ({items.length})
            </h3>
            <ul className="space-y-0.5 list-disc pl-5">
                {visible.map((w, i) => (
                    <li key={i} className={itemClass}>
                        {showCodePrefix && (
                            <span className="font-mono text-[10px] text-muted-foreground">
                                [{w.code}]
                            </span>
                        )}
                        {showCodePrefix ? ' ' : ''}
                        {w.container ? (
                            <span className="font-mono text-[10px] text-muted-foreground">
                                ({w.container}){' '}
                            </span>
                        ) : null}
                        {w.message}
                    </li>
                ))}
                {hiddenCount > 0 && (
                    <li
                        data-testid={`${testId}-more`}
                        className="text-[10px] text-muted-foreground italic list-none -ml-5"
                    >
                        + {hiddenCount} more (total: {items.length})
                    </li>
                )}
            </ul>
        </section>
    );
}

function ApplyResultModal({
    sourceLabel,
    charIndex,
    result,
    showItemCounts,
    onClose,
}: ApplyResultModalProps) {
    const dialogRef = useRef<HTMLDivElement | null>(null);
    const onDialogKeyDown = useModalEscape(onClose);
    useEffect(() => {
        dialogRef.current?.focus();
    }, []);
    const warnings = result.preview?.warnings ?? [];
    const skippedFields = result.skippedFields ?? [];
    const grouped = new Map<string, templates.ImportPreviewIssue[]>();
    for (const w of warnings) {
        const arr = grouped.get(w.code) ?? [];
        arr.push(w);
        grouped.set(w.code, arr);
    }
    const layoutIgnored = grouped.get('items_layout_ignored') ?? [];
    const alreadyPresent = grouped.get('items_already_present') ?? [];
    const unsupportedCategory = grouped.get('unsupported_category') ?? [];
    const weaponClamped = [
        ...(grouped.get('weapon_level_clamped') ?? []),
        ...(grouped.get('weapon_unupgradeable') ?? []),
    ];
    const templateOverrideIgnored = grouped.get('items_template_override_ignored') ?? [];
    const equipmentItemMissing = grouped.get('equipment_item_not_in_inventory') ?? [];
    // Phase 8E.2 — layout warning groups. layout_entry_missing and
    // layout_entry_ambiguous are amber (user-actionable: template
    // referenced something the live workspace can't resolve).
    // layout_sparse_normalized and layout_extra_items_preserved are
    // informational ("nothing went wrong, but here's what the writer
    // did"). layout_mode_unsupported flags a skipped layout section
    // (append/replace/etc.) that the UI never sends — it can still
    // surface from hand-authored YAML.
    const layoutEntryMissing = grouped.get('layout_entry_missing') ?? [];
    const layoutEntryAmbiguous = grouped.get('layout_entry_ambiguous') ?? [];
    const layoutSparseNormalized = grouped.get('layout_sparse_normalized') ?? [];
    const layoutExtraItemsPreserved = grouped.get('layout_extra_items_preserved') ?? [];
    const layoutModeUnsupported = grouped.get('layout_mode_unsupported') ?? [];
    const KNOWN_CODES = new Set([
        'items_layout_ignored',
        'items_already_present',
        'unsupported_category',
        'weapon_level_clamped',
        'weapon_unupgradeable',
        'items_template_override_ignored',
        'equipment_item_not_in_inventory',
        'layout_entry_missing',
        'layout_entry_ambiguous',
        'layout_sparse_normalized',
        'layout_extra_items_preserved',
        'layout_mode_unsupported',
    ]);
    const otherWarnings = warnings.filter(w => !KNOWN_CODES.has(w.code));
    // Phase 8E.2 — layout counters are non-zero only when the apply
    // touched inventoryLayout / storageLayout. Show the layout block
    // whenever any of the counters or warnings is non-zero so the
    // modal stays quiet for items-only applies.
    const layoutInventoryApplied = result.layoutInventoryEntriesApplied ?? 0;
    const layoutStorageApplied = result.layoutStorageEntriesApplied ?? 0;
    const layoutInventoryMissing = result.layoutInventoryEntriesMissing ?? 0;
    const layoutStorageMissing = result.layoutStorageEntriesMissing ?? 0;
    const layoutInventoryExtras = result.layoutInventoryExtrasPreserved ?? 0;
    const layoutStorageExtras = result.layoutStorageExtrasPreserved ?? 0;
    const showLayoutCounters =
        layoutInventoryApplied > 0 ||
        layoutStorageApplied > 0 ||
        layoutInventoryMissing > 0 ||
        layoutStorageMissing > 0 ||
        layoutInventoryExtras > 0 ||
        layoutStorageExtras > 0 ||
        layoutEntryMissing.length > 0 ||
        layoutEntryAmbiguous.length > 0 ||
        layoutSparseNormalized.length > 0 ||
        layoutExtraItemsPreserved.length > 0 ||
        layoutModeUnsupported.length > 0;
    return (
        <div
            data-testid="items-apply-result-modal"
            role="dialog"
            aria-modal="true"
            aria-label="Template apply result"
            ref={dialogRef}
            tabIndex={-1}
            onKeyDown={onDialogKeyDown}
            className="fixed inset-0 z-[70] flex items-center justify-center bg-black/60 p-4"
        >
            <div className="w-full max-w-xl rounded-lg bg-card border border-border/60 shadow-xl flex flex-col max-h-[80vh]">
                <div className="px-4 py-3 border-b border-border/60">
                    <h2 className="text-sm font-black uppercase tracking-wider">
                        Template apply result
                    </h2>
                    <p
                        data-testid="items-apply-result-source"
                        className="mt-1 text-[11px] text-muted-foreground break-all"
                    >
                        {sourceLabel} — character slot {charIndex + 1}
                    </p>
                </div>
                <div className="px-4 py-3 space-y-3 overflow-y-auto text-[12px]">
                    {showItemCounts && (
                        <section aria-label="Applied counts" className="space-y-0.5">
                            <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                                Added
                            </h3>
                            <div data-testid="items-apply-result-inv-added">
                                Inventory:{' '}
                                <span className="font-bold">
                                    {result.inventoryItemsApplied}
                                </span>
                            </div>
                            <div data-testid="items-apply-result-sto-added">
                                Storage:{' '}
                                <span className="font-bold">{result.storageItemsApplied}</span>
                            </div>
                            {(result.itemsRemoved ?? 0) > 0 && (
                                <div data-testid="items-apply-result-removed">
                                    Removed: <span className="font-bold">{result.itemsRemoved}</span>
                                </div>
                            )}
                        </section>
                    )}
                    {showLayoutCounters && (
                        <section
                            data-testid="items-apply-result-layout-counters"
                            aria-label="Layout reorder counts"
                            className="space-y-0.5"
                        >
                            <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                                Layout reordered
                            </h3>
                            <div data-testid="items-apply-result-layout-inv-applied">
                                Inventory entries applied:{' '}
                                <span className="font-bold">{layoutInventoryApplied}</span>
                            </div>
                            <div data-testid="items-apply-result-layout-sto-applied">
                                Storage entries applied:{' '}
                                <span className="font-bold">{layoutStorageApplied}</span>
                            </div>
                            <div data-testid="items-apply-result-layout-inv-missing">
                                Inventory entries missing (skipped):{' '}
                                <span className="font-bold">{layoutInventoryMissing}</span>
                            </div>
                            <div data-testid="items-apply-result-layout-sto-missing">
                                Storage entries missing (skipped):{' '}
                                <span className="font-bold">{layoutStorageMissing}</span>
                            </div>
                            <div data-testid="items-apply-result-layout-inv-extras">
                                Inventory extras preserved (appended):{' '}
                                <span className="font-bold">{layoutInventoryExtras}</span>
                            </div>
                            <div data-testid="items-apply-result-layout-sto-extras">
                                Storage extras preserved (appended):{' '}
                                <span className="font-bold">{layoutStorageExtras}</span>
                            </div>
                            <p
                                data-testid="items-apply-result-layout-note"
                                className="mt-1 text-[10px] text-muted-foreground"
                            >
                                The order step moves items only. Items the template does not list
                                follow after it.
                            </p>
                        </section>
                    )}
                    <WarningGroup
                        testId="items-apply-result-already-present"
                        title="Skipped — already present"
                        items={alreadyPresent}
                        tone="muted"
                    />
                    <WarningGroup
                        testId="items-apply-result-unsupported-category"
                        title="Skipped — unsupported category"
                        items={unsupportedCategory}
                        tone="amber"
                    />
                    <WarningGroup
                        testId="items-apply-result-layout-ignored"
                        title="Layout ignored (items+layout interop)"
                        items={layoutIgnored}
                        tone="amber"
                    />
                    <WarningGroup
                        testId="items-apply-result-layout-missing"
                        title="Layout entries missing — skipped"
                        items={layoutEntryMissing}
                        tone="amber"
                    />
                    <WarningGroup
                        testId="items-apply-result-layout-ambiguous"
                        title="Layout entries ambiguous — first match used"
                        items={layoutEntryAmbiguous}
                        tone="amber"
                    />
                    <WarningGroup
                        testId="items-apply-result-layout-sparse"
                        title="Layout normalized (sparse positions)"
                        items={layoutSparseNormalized}
                        tone="muted"
                    />
                    <WarningGroup
                        testId="items-apply-result-layout-extras"
                        title="Extras preserved (appended)"
                        items={layoutExtraItemsPreserved}
                        tone="muted"
                    />
                    <WarningGroup
                        testId="items-apply-result-layout-mode-unsupported"
                        title="Layout mode unsupported — section skipped"
                        items={layoutModeUnsupported}
                        tone="amber"
                    />
                    <WarningGroup
                        testId="items-apply-result-weapon-warnings"
                        title="Weapon level overrides"
                        items={weaponClamped}
                        tone="amber"
                    />
                    <WarningGroup
                        testId="items-apply-result-template-override-ignored"
                        title="Template weapon override ignored"
                        items={templateOverrideIgnored}
                        tone="muted"
                    />
                    <WarningGroup
                        testId="items-apply-result-equipment-missing"
                        title="Equipment slots skipped — exact item variant missing"
                        items={equipmentItemMissing}
                        tone="amber"
                    />
                    <WarningGroup
                        testId="items-apply-result-other-warnings"
                        title="Other warnings"
                        items={otherWarnings}
                        tone="amber"
                        showCodePrefix
                    />
                    {skippedFields.length > 0 && (
                        <section
                            data-testid="items-apply-result-skipped-fields"
                            aria-label="Skipped fields"
                            className="space-y-1"
                        >
                            <h3 className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                                Skipped fields ({skippedFields.length})
                            </h3>
                            <ul className="space-y-0.5 list-disc pl-5">
                                {skippedFields.map((f, i) => (
                                    <li key={i} className="text-muted-foreground font-mono text-[10px]">
                                        {f}
                                    </li>
                                ))}
                            </ul>
                        </section>
                    )}
                </div>
                <div className="px-4 py-3 border-t border-border/60 flex items-center justify-end gap-2">
                    <button
                        type="button"
                        data-testid="items-apply-result-close"
                        onClick={onClose}
                        className="px-3 py-1 text-[10px] font-black uppercase tracking-wider rounded border border-border/60 text-muted-foreground hover:text-foreground hover:bg-muted/40 transition-all"
                    >
                        Close
                    </button>
                </div>
            </div>
        </div>
    );
}
