import {useCallback, useEffect, useRef, useState} from 'react';
import {createPortal} from 'react-dom';
import {GetGraces, SetGraceVisited, GetBosses, SetBossDefeated, SetBossesDefeated, GetSummoningPools, SetSummoningPoolActivated, GetColosseums, SetColosseumUnlocked, GetMapProgress, SetMapFlag, SetMapRegionFlags, RevealAllMap, ResetMapExploration, RemoveFogOfWar, GetCookbooks, SetCookbookUnlocked, BulkSetCookbooksUnlocked, GetGestures, SetGestureUnlocked, BulkSetGesturesUnlocked, GetQuestNPCs, GetQuestProgress, SetQuestStep, GetBellBearings, SetBellBearingUnlocked, BulkSetBellBearings, GetWhetblades, SetWhetbladeUnlocked, GetUnlockedRegions, SetRegionUnlocked, BulkSetUnlockedRegions, RecordDiagnosticWorldAction, GetSpectralSteedAttire, SetSpectralSteedAttire, LockAllSpectralSteedAttires, AddItemsToCharacter} from '../../wailsjs/go/main/App';
import type {AddSettings} from '../App';
import {db} from '../../wailsjs/go/models';
import toast from '../lib/toast';
import {AccordionSection} from './AccordionSection';
import {RiskInfoIcon} from './RiskInfoIcon';
import {RiskActionButton} from './RiskActionButton';
import {RiskSectionBanner} from './RiskSectionBanner';
import {WorldChangeConfirmModal} from './WorldChangeConfirmModal';
import {RISK_INFO, RiskKey} from '../data/riskInfo';

interface WorldTabProps {
    charIdx: number;
    /** Kept for call-site compatibility; no World action depends on the platform. */
    platform?: string | null;
    showFlaggedItems?: boolean;
    saveLoadKey?: number;
    saveDataRevision?: number;
    onMutate?: () => void;
    addSettings?: AddSettings;
}

const MiniProgress = ({current, total}: {current: number; total: number}) => {
    const pct = total > 0 ? Math.round((current / total) * 100) : 0;
    return (
        <div className="flex items-center gap-1.5 ml-auto">
            <div className="w-16 h-3 bg-border rounded-full overflow-hidden">
                <div className="h-full bg-primary rounded-full transition-all duration-300" style={{width: `${pct}%`}} />
            </div>
            <span className="text-[11px] font-mono text-muted-foreground">{current}/{total}</span>
        </div>
    );
};

const Chk = ({checked, onChange, disabled}: {checked: boolean; onChange: (v: boolean) => void; disabled?: boolean}) => (
    <div className="relative flex items-center justify-center">
        <input type="checkbox" checked={checked} disabled={disabled} onChange={e => onChange(e.target.checked)}
            className={`peer appearance-none w-3.5 h-3.5 rounded border border-border bg-background checked:bg-primary checked:border-primary transition-all ${disabled ? 'opacity-30 cursor-not-allowed' : 'cursor-pointer'}`} />
        <svg className="absolute w-2 h-2 text-white pointer-events-none hidden peer-checked:block" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="3.5" d="M5 13l4 4L19 7"></path>
        </svg>
    </div>
);

const ChkX = ({checked, onChange}: {checked: boolean; onChange: (v: boolean) => void}) => (
    <div className="relative flex items-center justify-center">
        <input type="checkbox" checked={checked} onChange={e => onChange(e.target.checked)}
            className="peer appearance-none w-3.5 h-3.5 rounded border border-border bg-background checked:bg-red-500 checked:border-red-500 transition-all cursor-pointer" />
        <svg className="absolute w-2 h-2 text-white pointer-events-none hidden peer-checked:block" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="3.5" d="M6 18L18 6M6 6l12 12"></path>
        </svg>
    </div>
);

const btnSm = "text-[11px] font-black uppercase tracking-widest text-muted-foreground border border-foreground/30 bg-foreground/5 px-2 py-0.5 rounded transition-all";

const worldActionFailureReason = (error: unknown): string => {
    const message = String(error).toLowerCase();
    if (message.includes('no save loaded')) return 'no_active_save';
    if (message.includes('invalid slot index')) return 'invalid_character';
    if (message.includes('event flags offset')) return 'event_flags_unavailable';
    return 'world_operation_failed';
};

export function WorldTab({charIdx, showFlaggedItems, saveLoadKey, saveDataRevision = 0, onMutate, addSettings}: WorldTabProps) {
    const [graces, setGraces] = useState<db.GraceEntry[]>([]);
    const [bosses, setBosses] = useState<db.BossEntry[]>([]);
    const [pools, setPools] = useState<db.SummoningPoolEntry[]>([]);
    const [colosseums, setColosseums] = useState<db.ColosseumEntry[]>([]);
    const [mapEntries, setMapEntries] = useState<db.MapEntry[]>([]);
    const [cookbooks, setCookbooks] = useState<db.CookbookEntry[]>([]);
    const [gestures, setGesturesList] = useState<db.GestureEntry[]>([]);
    const [loading, setLoading] = useState(false);
    const [expandedRegions, setExpandedRegions] = useState<Record<string, boolean>>({});
    const [expandedBossRegions, setExpandedBossRegions] = useState<Record<string, boolean>>({});
    const [expandedPoolRegions, setExpandedPoolRegions] = useState<Record<string, boolean>>({});
    const [selectedMap, setSelectedMap] = useState<{name: string, path: string} | null>(null);
    const [bossFilter, setBossFilter] = useState<'all' | 'main' | 'field'>('all');
    const [bossSort, setBossSort] = useState<'name' | 'defeated'>('name');
    const [bossSearch, setBossSearch] = useState('');
    const [pendingBossKill, setPendingBossKill] = useState<{bosses: db.BossEntry[]; proceed: () => void} | null>(null);
    const [bellBearings, setBellBearings] = useState<db.BellBearingEntry[]>([]);
    const [whetblades, setWhetblades] = useState<db.WhetbladeEntry[]>([]);
    const [attire, setAttire] = useState<db.SpectralSteedAttireState | null>(null);
    const [attireAddWarningAcknowledged, setAttireAddWarningAcknowledged] = useState(false);
    const [zoomedAttire, setZoomedAttire] = useState<{name: string; path: string} | null>(null);
    const [regionEntries, setRegionEntries] = useState<db.RegionEntry[]>([]);
    const [expandedBBCategories, setExpandedBBCategories] = useState<Record<string, boolean>>({});
    const [expandedCookbookCategories, setExpandedCookbookCategories] = useState<Record<string, boolean>>({});
    const [expandedRegionAreas, setExpandedRegionAreas] = useState<Record<string, boolean>>({});
    const [expandedMapAreas, setExpandedMapAreas] = useState<Record<string, boolean>>({});
    const [skipBossArenas, setSkipBossArenas] = useState(true);
    const [questNPCs, setQuestNPCs] = useState<string[]>([]);
    const [selectedNPC, setSelectedNPC] = useState<string>('');
    const [questProgress, setQuestProgress] = useState<db.QuestNPC | null>(null);
    const [expandedSteps, setExpandedSteps] = useState<Record<number, boolean>>({});
    const [questLoading, setQuestLoading] = useState(false);
    const [activeSubTab, setActiveSubTab] = useState<'exploration' | 'progress' | 'unlocks'>('exploration');

    // Characters whose map system flags were already normalised, so that undo is not re-overwritten.
    const normalizedSystemFlags = useRef(new Set<string>());

    // Lets an async reload detect that the character changed while it was running.
    const activeCharIdx = useRef(charIdx);
    activeCharIdx.current = charIdx;

    const runWorldAction = async (action: string, requestedCount: number, mutate: () => Promise<void>) => {
        // Keep the durable intent ahead of every save mutation. The backend
        // accepts only a closed action vocabulary and aggregate counts.
        await RecordDiagnosticWorldAction(action, 'requested', charIdx, requestedCount, 0, '').catch(() => {});
        try {
            await mutate();
            RecordDiagnosticWorldAction(action, 'succeeded', charIdx, requestedCount, requestedCount, '').catch(() => {});
        } catch (error) {
            RecordDiagnosticWorldAction(action, 'error', charIdx, requestedCount, -1, worldActionFailureReason(error)).catch(() => {});
            throw error;
        }
    };

    // Only the latest read of the bosses may update the list.
    const bossReload = useRef(0);

    const loadExplorationData = useCallback(() => {
        const reload = ++bossReload.current;
        setLoading(true);
        Promise.all([
            GetGraces(charIdx).then(res => setGraces(res || [])),
            GetBosses(charIdx).then(res => { if (reload === bossReload.current) setBosses(res || []); }),
            GetSummoningPools(charIdx).then(res => setPools(res || [])),
            GetColosseums(charIdx).then(res => setColosseums(res || [])),
            GetUnlockedRegions(charIdx).then(res => setRegionEntries(res || [])),
            GetMapProgress(charIdx).then(async (res) => {
                const entries = res || [];
                const systemFlags = entries.filter(e => e.category === 'system' && !e.enabled);
                const normalizedKey = `${saveLoadKey}:${charIdx}`;
                if (systemFlags.length > 0 && !normalizedSystemFlags.current.has(normalizedKey)) {
                    normalizedSystemFlags.current.add(normalizedKey);
                    await runWorldAction('map_system_flags_normalized', systemFlags.length,
                        () => Promise.all(systemFlags.map(e => SetMapFlag(charIdx, e.id, true))).then(() => undefined));
                    for (const sf of systemFlags) {
                        const idx = entries.findIndex(e => e.id === sf.id);
                        if (idx >= 0) entries[idx] = {...entries[idx], enabled: true};
                    }
                }
                setMapEntries(entries);
            }),
        ]).finally(() => setLoading(false));
    }, [charIdx, saveLoadKey, saveDataRevision]);

    const loadProgressData = useCallback(() => {
        setLoading(true);
        Promise.all([
            GetQuestNPCs().then(res => setQuestNPCs(res || [])),
        ]).finally(() => setLoading(false));
    }, []);

    const loadUnlocksData = useCallback(() => {
        setLoading(true);
        Promise.all([
            GetCookbooks(charIdx).then(res => setCookbooks(res || [])),
            GetGestures(charIdx).then(res => setGesturesList(res || [])),
            GetBellBearings(charIdx).then(res => setBellBearings(res || [])),
            GetWhetblades(charIdx).then(res => setWhetblades(res || [])),
            GetSpectralSteedAttire(charIdx).then(res => setAttire(res || null)).catch(err => {
                // An unreadable flag region must not render as a valid state.
                setAttire(null);
                toast.error(`Failed to load Spectral Steed Attire: ${String(err)}`);
            }),
        ]).finally(() => setLoading(false));
    }, [charIdx, saveDataRevision]);

    useEffect(() => { loadExplorationData(); }, [loadExplorationData]);
    useEffect(() => { if (activeSubTab === 'progress') loadProgressData(); }, [activeSubTab, loadProgressData]);
    useEffect(() => { if (activeSubTab === 'unlocks') loadUnlocksData(); }, [activeSubTab, loadUnlocksData]);

    // --- Grace logic ---
    const regions = graces.reduce((acc, g) => { const r = g.region || 'Unknown'; (acc[r] ??= []).push(g); return acc; }, {} as Record<string, db.GraceEntry[]>);
    const handleGraceToggle = async (grace: db.GraceEntry, visited: boolean) => { await runWorldAction('grace_set', 1, () => SetGraceVisited(charIdx, grace.id, visited)); setGraces(prev => prev.map(g => g.id === grace.id ? {...g, visited} : g)); onMutate?.(); };
    const handleUnlockRegionGraces = async (rg: db.GraceEntry[]) => { const targets = rg.filter(g => !g.visited); if (!targets.length) return; await runWorldAction('graces_unlock_region', targets.length, () => Promise.all(targets.map(g => SetGraceVisited(charIdx, g.id, true))).then(() => undefined)); const ids = new Set(rg.map(g => g.id)); setGraces(prev => prev.map(g => ids.has(g.id) ? {...g, visited: true} : g)); onMutate?.(); };
    // Unlocked graces are sent too: the backend adds the grace-list entry that older versions left out.
    const handleUnlockAllGraces = async () => { const u = graces.filter(g => g.visited || ((!skipBossArenas || !g.isBossArena) && (addSettings?.includeAshenCapital || g.region !== 'Leyndell, Ashen Capital'))); if (!u.length) return; await runWorldAction('graces_unlock_all', u.length, () => Promise.all(u.map(g => SetGraceVisited(charIdx, g.id, true))).then(() => undefined)); const ids = new Set(u.map(g => g.id)); setGraces(prev => prev.map(g => ids.has(g.id) ? {...g, visited: true} : g)); onMutate?.(); };
    const handleLockAllGraces = async () => { const u = graces.filter(g => g.visited); if (!u.length) return; await runWorldAction('graces_lock_all', u.length, () => Promise.all(u.map(g => SetGraceVisited(charIdx, g.id, false))).then(() => undefined)); const ids = new Set(u.map(g => g.id)); setGraces(prev => prev.map(g => ids.has(g.id) ? {...g, visited: false} : g)); onMutate?.(); };

    // --- Boss logic ---
    const bossQuery = bossSearch.trim().toLowerCase();
    const filteredBosses = bosses.filter(b => (bossFilter === 'all' || b.type === bossFilter)
        && (b.name.toLowerCase().includes(bossQuery) || b.region.toLowerCase().includes(bossQuery)));
    const sortedFilteredBosses = [...filteredBosses].sort((a, b) => { if (bossSort === 'defeated' && a.defeated !== b.defeated) return a.defeated ? -1 : 1; return a.name.localeCompare(b.name); });
    const bossRegions = sortedFilteredBosses.reduce((acc, b) => { const r = b.region || 'Unknown'; (acc[r] ??= []).push(b); return acc; }, {} as Record<string, db.BossEntry[]>);

    // Partial bosses are targets of both actions, so either one makes their flags agree again.
    const isKillTarget = (b: db.BossEntry) => !b.defeated || b.partial;
    const isRespawnTarget = (b: db.BossEntry) => b.defeated || b.partial;

    // One kill can change other bosses, graces and quest states, so all of them
    // are re-read instead of patched.
    const reloadAfterBossChange = async () => {
        const reload = ++bossReload.current;
        const [bossList, graceList] = await Promise.all([GetBosses(charIdx), GetGraces(charIdx)]);
        if (activeCharIdx.current !== charIdx || reload !== bossReload.current) return;
        setBosses(bossList || []);
        setGraces(graceList || []);
        await loadQuestProgress(selectedNPC);
    };
    const changeBosses = async (action: string, requestedCount: number, mutate: () => Promise<void>) => {
        try {
            await runWorldAction(action, requestedCount, mutate);
        } catch (err) {
            toast.error(`Failed to change bosses: ${String(err)}`);
            return;
        }
        onMutate?.();
        await reloadAfterBossChange().catch(err => toast.error(`Failed to reload bosses: ${String(err)}`));
    };
    const confirmWorldChange = (targets: db.BossEntry[], proceed: () => void) => {
        const changing = targets.filter(b => b.worldChange && isKillTarget(b));
        if (changing.length) setPendingBossKill({bosses: changing, proceed});
        else proceed();
    };
    const setManyBosses = (action: string, targets: db.BossEntry[], defeated: boolean) => {
        if (!targets.length) return;
        const run = () => void changeBosses(action, targets.length, () => SetBossesDefeated(charIdx, targets.map(b => b.id), defeated));
        if (defeated) confirmWorldChange(targets, run);
        else run();
    };
    const handleBossToggle = (boss: db.BossEntry, defeated: boolean) => {
        const run = () => void changeBosses('boss_set_defeated', 1, () => SetBossDefeated(charIdx, boss.id, defeated));
        if (defeated) confirmWorldChange([boss], run);
        else run();
    };
    const handleKillAll = (rb: db.BossEntry[]) => setManyBosses('bosses_kill_region', rb.filter(isKillTarget), true);
    const handleRespawnAll = (rb: db.BossEntry[]) => setManyBosses('bosses_respawn_region', rb.filter(isRespawnTarget), false);
    const handleGlobalKillAll = () => setManyBosses('bosses_kill_filtered', filteredBosses.filter(isKillTarget), true);
    const handleGlobalRespawnAll = () => setManyBosses('bosses_respawn_filtered', filteredBosses.filter(isRespawnTarget), false);

    useEffect(() => {
        setPendingBossKill(null);
    }, [charIdx, saveLoadKey, saveDataRevision]);
    useEffect(() => {
        setBossSearch('');
    }, [charIdx, saveLoadKey]);

    // --- Pool logic ---
    const poolRegions = pools.reduce((acc, p) => { const r = p.region || 'Unknown'; (acc[r] ??= []).push(p); return acc; }, {} as Record<string, db.SummoningPoolEntry[]>);
    const handlePoolToggle = async (pool: db.SummoningPoolEntry, activated: boolean) => { await runWorldAction('summoning_pool_set', 1, () => SetSummoningPoolActivated(charIdx, pool.id, activated)); setPools(prev => prev.map(p => p.id === pool.id ? {...p, activated} : p)); onMutate?.(); };
    const handleActivateAllPools = async (rp: db.SummoningPoolEntry[]) => { const targets = rp.filter(p => !p.activated); if (!targets.length) return; await runWorldAction('summoning_pools_activate_region', targets.length, () => Promise.all(targets.map(p => SetSummoningPoolActivated(charIdx, p.id, true))).then(() => undefined)); const ids = new Set(rp.map(p => p.id)); setPools(prev => prev.map(p => ids.has(p.id) ? {...p, activated: true} : p)); onMutate?.(); };
    const handleGlobalActivateAllPools = async () => { const i = pools.filter(p => !p.activated); if (!i.length) return; await runWorldAction('summoning_pools_activate_all', i.length, () => Promise.all(i.map(p => SetSummoningPoolActivated(charIdx, p.id, true))).then(() => undefined)); const ids = new Set(i.map(p => p.id)); setPools(prev => prev.map(p => ids.has(p.id) ? {...p, activated: true} : p)); onMutate?.(); };
    const handleGlobalDeactivateAllPools = async () => { const a = pools.filter(p => p.activated); if (!a.length) return; await runWorldAction('summoning_pools_deactivate_all', a.length, () => Promise.all(a.map(p => SetSummoningPoolActivated(charIdx, p.id, false))).then(() => undefined)); const ids = new Set(a.map(p => p.id)); setPools(prev => prev.map(p => ids.has(p.id) ? {...p, activated: false} : p)); onMutate?.(); };

    // --- Colosseum logic ---
    const handleColosseumToggle = async (c: db.ColosseumEntry, unlocked: boolean) => { await runWorldAction('colosseum_set', 1, () => SetColosseumUnlocked(charIdx, c.id, unlocked)); setColosseums(prev => prev.map(x => x.id === c.id ? {...x, unlocked} : x)); onMutate?.(); };
    const handleUnlockAllColosseums = async () => { const l = colosseums.filter(c => !c.unlocked); if (!l.length) return; await runWorldAction('colosseums_unlock_all', l.length, () => Promise.all(l.map(c => SetColosseumUnlocked(charIdx, c.id, true))).then(() => undefined)); setColosseums(prev => prev.map(c => ({...c, unlocked: true}))); onMutate?.(); };
    const handleLockAllColosseums = async () => { const u = colosseums.filter(c => c.unlocked); if (!u.length) return; await runWorldAction('colosseums_lock_all', u.length, () => Promise.all(u.map(c => SetColosseumUnlocked(charIdx, c.id, false))).then(() => undefined)); setColosseums(prev => prev.map(c => ({...c, unlocked: false}))); onMutate?.(); };

    // --- Gesture logic ---
    const handleGestureToggle = async (g: db.GestureEntry, unlocked: boolean) => { await runWorldAction('gesture_set', 1, () => SetGestureUnlocked(charIdx, g.id, unlocked)); setGesturesList(prev => prev.map(x => x.id === g.id ? {...x, unlocked} : x)); onMutate?.(); };
    // Visible list = all gestures unless showFlaggedItems is off, in which case ban_risk entries are hidden.
    // Unlock All operates on the visible list and additionally skips ban_risk (so even with the toggle on, a single click never adds cut/pre-order content unless the user picks them individually).
    // Lock All sends every known gesture so legacy "even body-type" garbage in the save also gets cleared.
    const visibleGestures = gestures.filter(g => showFlaggedItems || !g.flags?.includes('ban_risk'));
    // The game shows both copies of a gesture that exists twice, so only one may be unlocked.
    const otherGestureCopyUnlocked = (g: db.GestureEntry) => !g.unlocked && gestures.some(o => o.id === g.otherCopy && o.unlocked);
    const handleUnlockAllGestures = async () => { const l = visibleGestures.filter(g => !g.unlocked && !g.flags?.includes('ban_risk') && !otherGestureCopyUnlocked(g)); if (!l.length) return; await runWorldAction('gestures_unlock_all', l.length, () => BulkSetGesturesUnlocked(charIdx, l.map(g => g.id), true)); const ids = new Set(l.map(g => g.id)); setGesturesList(prev => prev.map(g => ids.has(g.id) ? {...g, unlocked: true} : g)); onMutate?.(); };
    const handleLockAllGestures = async () => { if (!gestures.length) return; await runWorldAction('gestures_lock_all', gestures.length, () => BulkSetGesturesUnlocked(charIdx, gestures.map(g => g.id), false)); setGesturesList(prev => prev.map(g => ({...g, unlocked: false}))); onMutate?.(); };
    const unlockedGestures = visibleGestures.filter(g => g.unlocked).length;

    // --- Cookbook logic ---
    const cookbookCategories = cookbooks.reduce((acc, c) => { const cat = c.category || 'Other'; (acc[cat] ??= []).push(c); return acc; }, {} as Record<string, db.CookbookEntry[]>);
    const handleCookbookToggle = async (c: db.CookbookEntry, unlocked: boolean) => { await runWorldAction('cookbook_set', 1, () => SetCookbookUnlocked(charIdx, c.id, unlocked)); setCookbooks(prev => prev.map(x => x.id === c.id ? {...x, unlocked} : x)); onMutate?.(); };
    const handleUnlockAllCookbooks = async () => { const l = cookbooks.filter(c => !c.unlocked); if (!l.length) return; await runWorldAction('cookbooks_unlock_all', l.length, () => BulkSetCookbooksUnlocked(charIdx, l.map(c => c.id), true)); setCookbooks(prev => prev.map(c => ({...c, unlocked: true}))); onMutate?.(); };
    const handleLockAllCookbooks = async () => { const u = cookbooks.filter(c => c.unlocked); if (!u.length) return; await runWorldAction('cookbooks_lock_all', u.length, () => BulkSetCookbooksUnlocked(charIdx, u.map(c => c.id), false)); setCookbooks(prev => prev.map(c => ({...c, unlocked: false}))); onMutate?.(); };
    const unlockedCookbooks = cookbooks.filter(c => c.unlocked).length;

    // --- Bell Bearing logic ---
    const bbCategories = bellBearings.reduce((acc, b) => { const cat = b.category || 'Other'; (acc[cat] ??= []).push(b); return acc; }, {} as Record<string, db.BellBearingEntry[]>);
    const handleBBToggle = async (b: db.BellBearingEntry, unlocked: boolean) => { await runWorldAction('bell_bearing_set', 1, () => SetBellBearingUnlocked(charIdx, b.id, unlocked)); setBellBearings(prev => prev.map(x => x.id === b.id ? {...x, unlocked} : x)); onMutate?.(); };
    const handleUnlockAllBBs = async () => { const l = bellBearings.filter(b => !b.unlocked); if (!l.length) return; await runWorldAction('bell_bearings_unlock_all', l.length, () => BulkSetBellBearings(charIdx, l.map(b => b.id), true)); setBellBearings(prev => prev.map(b => ({...b, unlocked: true}))); onMutate?.(); };
    const handleLockAllBBs = async () => { const u = bellBearings.filter(b => b.unlocked); if (!u.length) return; await runWorldAction('bell_bearings_lock_all', u.length, () => BulkSetBellBearings(charIdx, u.map(b => b.id), false)); setBellBearings(prev => prev.map(b => ({...b, unlocked: false}))); onMutate?.(); };
    const unlockedBBs = bellBearings.filter(b => b.unlocked).length;

    // --- Whetblade logic ---
    const handleWBToggle = async (w: db.WhetbladeEntry, unlocked: boolean) => { await runWorldAction('whetblade_set', 1, async () => { await SetWhetbladeUnlocked(charIdx, w.id, unlocked); }); setWhetblades(prev => prev.map(x => x.id === w.id ? {...x, unlocked} : x)); onMutate?.(); };
    const handleUnlockAllWBs = async () => { const l = whetblades.filter(w => !w.unlocked); if (!l.length) return; await runWorldAction('whetblades_unlock_all', l.length, async () => { for (const w of l) await SetWhetbladeUnlocked(charIdx, w.id, true); }); setWhetblades(prev => prev.map(w => ({...w, unlocked: true}))); onMutate?.(); };
    const handleLockAllWBs = async () => { const u = whetblades.filter(w => w.unlocked); if (!u.length) return; await runWorldAction('whetblades_lock_all', u.length, async () => { for (const w of u) await SetWhetbladeUnlocked(charIdx, w.id, false); }); setWhetblades(prev => prev.map(w => ({...w, unlocked: false}))); onMutate?.(); };
    const unlockedWBs = whetblades.filter(w => w.unlocked).length;

    // --- Spectral Steed Attire logic (Regulation 1.17) ---
    // PC and PS4/PS5 saves decode into the same slot model, so 6700-6703 behave
    // identically; only ownership and the active appearance gate the buttons.
    const attireActiveId = attire?.status === 'resolved' ? attire.activeId : 0;
    const attireOwnedCount = attire?.entries.filter(e => e.owned).length ?? 0;
    const attireTotalCount = attire?.entries.length ?? 0;
    const missingAttires = attire?.entries.filter(e => e.itemId !== 0 && !e.owned) ?? [];
    const ownedDlcAttires = attire?.entries.filter(e => e.itemId !== 0 && e.owned) ?? [];
    const refreshAttire = async () => { setAttire(await GetSpectralSteedAttire(charIdx)); };
    const handleAttireAdd = async (e: db.SpectralSteedAttireEntry) => {
        try {
            await runWorldAction('spectral_steed_attire_add', 1, async () => {
                const res = await AddItemsToCharacter(charIdx, [e.itemId], 0, 0, 0, 0, 1, 0);
                if (!res || res.added < 1) throw new Error(res?.capHit || 'item was not added');
            });
            await refreshAttire();
            onMutate?.();
            toast.success(`${e.name} added to inventory`);
        } catch (err) {
            toast.error(`Failed to add ${e.name}: ${String(err)}`);
        }
    };
    const handleAttireSet = async (e: db.SpectralSteedAttireEntry) => {
        try {
            await runWorldAction('spectral_steed_attire_set', 1, () => SetSpectralSteedAttire(charIdx, e.id));
            await refreshAttire();
            onMutate?.();
            toast.success(`${e.name} is now active`);
        } catch (err) {
            toast.error(`Failed to activate ${e.name}: ${String(err)}`);
        }
    };
    const handleAttireUnlockAll = async () => {
        if (!missingAttires.length) return;
        try {
            const itemIDs = missingAttires.map(e => e.itemId);
            await runWorldAction('spectral_steed_attire_unlock_all', itemIDs.length, async () => {
                const res = await AddItemsToCharacter(charIdx, itemIDs, 0, 0, 0, 0, 1, 0);
                if (!res || res.added < itemIDs.length) throw new Error(res?.capHit || 'not all attire items were added');
            });
            await refreshAttire();
            onMutate?.();
            toast.success('All Spectral Steed Attire unlocked');
        } catch (err) {
            toast.error(`Failed to unlock all Spectral Steed Attire: ${String(err)}`);
        }
    };
    const handleAttireLockAll = async () => {
        if (!ownedDlcAttires.length) return;
        try {
            await runWorldAction('spectral_steed_attire_lock_all', ownedDlcAttires.length, () => LockAllSpectralSteedAttires(charIdx));
            await refreshAttire();
            onMutate?.();
            toast.success('Spectral Steed Attire reset to default');
        } catch (err) {
            toast.error(`Failed to lock all Spectral Steed Attire: ${String(err)}`);
        }
    };
    const acknowledgeAttireAddWarning = (action: () => void | Promise<void>) => {
        setAttireAddWarningAcknowledged(true);
        void action();
    };

    useEffect(() => {
        setAttireAddWarningAcknowledged(false);
    }, [charIdx, saveLoadKey]);

    // --- Quest logic ---
    const loadQuestProgress = async (npc: string, resetExpanded = false) => {
        if (!npc) { setQuestProgress(null); return; }
        setQuestLoading(true);
        try {
            const p = await GetQuestProgress(charIdx, npc);
            setQuestProgress(p);
            if (resetExpanded) setExpandedSteps({});
        }
        catch { setQuestProgress(null); }
        finally { setQuestLoading(false); }
    };
    // Steps and flags on screen belong to one character; never carry them to another.
    useEffect(() => {
        setQuestProgress(null);
        loadQuestProgress(selectedNPC);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [charIdx, saveDataRevision]);

    const handleSelectNPC = (npc: string) => {
        setSelectedNPC(npc);
        setQuestProgress(null);
        loadQuestProgress(npc, true);
    };
    const handleSetQuestStep = async (stepIndex: number) => {
        if (!selectedNPC || questLoading) return;
        setQuestLoading(true);
        try {
            await runWorldAction('quest_set_step', 1, () => SetQuestStep(charIdx, selectedNPC, stepIndex));
            await loadQuestProgress(selectedNPC);
            onMutate?.();
        } finally {
            setQuestLoading(false);
        }
    };
    const handleUnsetQuestStep = async (step: db.QuestStep) => {
        if (!selectedNPC || !step.flags?.length || questLoading) return;
        setQuestLoading(true);
        try {
            await runWorldAction('quest_unset_step', step.flags.length, async () => {
                for (const flag of step.flags) await SetMapFlag(charIdx, flag.id, flag.target !== 1);
            });
            await loadQuestProgress(selectedNPC);
            onMutate?.();
        } finally {
            setQuestLoading(false);
        }
    };
    const handleQuestFlagToggle = async (flag: db.QuestFlagState) => {
        if (!selectedNPC || questLoading) return;
        setQuestLoading(true);
        try {
            await runWorldAction('quest_toggle_flag', 1, () => SetMapFlag(charIdx, flag.id, !flag.current));
            await loadQuestProgress(selectedNPC);
            onMutate?.();
        } finally {
            setQuestLoading(false);
        }
    };
    const questCompletedSteps = questProgress?.steps?.filter(s => s.complete).length ?? 0;
    const questTotalSteps = questProgress?.steps?.length ?? 0;

    // --- Map logic ---
    const mapRegionEntries = mapEntries.filter(e => e.category === 'visible');
    const mapSystemEntries = mapEntries.filter(e => e.category === 'system');
    const mapAreas = mapRegionEntries.reduce((acc, e) => { const a = e.area || 'Unknown'; (acc[a] ??= []).push(e); return acc; }, {} as Record<string, db.MapEntry[]>);
    const handleMapRegionToggle = async (entry: db.MapEntry, enabled: boolean) => {
        await runWorldAction('map_region_set', 1, async () => {
            await SetMapRegionFlags(charIdx, entry.id, enabled);
            if (enabled) await RemoveFogOfWar(charIdx);
        });
        const acquiredId = entry.id + 1000;
        setMapEntries(prev => prev.map(e => { if (e.id === entry.id) return {...e, enabled}; if (e.id === acquiredId && e.category === 'acquired') return {...e, enabled}; return e; }));
        onMutate?.();
    };
    const handleSystemFlagToggle = async (entry: db.MapEntry, enabled: boolean) => { await runWorldAction('map_system_flag_set', 1, () => SetMapFlag(charIdx, entry.id, enabled)); setMapEntries(prev => prev.map(e => e.id === entry.id ? {...e, enabled} : e)); onMutate?.(); };
    const handleRevealAllMap = async () => { await runWorldAction('map_reveal_all', mapEntries.filter(e => !e.enabled).length, async () => { await RevealAllMap(charIdx); await RemoveFogOfWar(charIdx); }); setMapEntries(prev => prev.map(e => ({...e, enabled: true}))); onMutate?.(); };
    const handleResetMap = async () => { await runWorldAction('map_reset', 1, () => ResetMapExploration(charIdx)); loadExplorationData(); onMutate?.(); };
    const totalMapRegions = mapRegionEntries.length;
    const enabledMapRegions = mapRegionEntries.filter(e => e.enabled).length;

    const REGION_MAP_ALIASES: Record<string, string | null> = {
        'limgrave': 'limgrave', 'limgrave, west': 'limgrave', 'limgrave, east': 'limgrave',
        'liurnia of the lakes': 'liurnia_of_the_lakes', 'liurnia, north': 'liurnia_of_the_lakes', 'liurnia, east': 'liurnia_of_the_lakes', 'liurnia, west': 'liurnia_of_the_lakes',
        'weeping peninsula': null, 'crumbling farum azula': null, "miquella's haligtree": null, 'shadow of the erdtree': null,
    };
    const getRegionMapPath = (region: string): string | null => {
        const k = region.toLowerCase();
        if (k in REGION_MAP_ALIASES) { const v = REGION_MAP_ALIASES[k]; return v ? `maps/${v}.jpg` : null; }
        return `maps/${k.replace(/'/g, '').replace(/,/g, '').replace(/\s+/g, '_')}.jpg`;
    };

    // Stats
    const visitedGraces = graces.filter(g => g.visited).length;
    const defeatedBosses = bosses.filter(b => b.defeated).length;
    const mainBosses = bosses.filter(b => b.type === 'main');
    const defeatedMain = mainBosses.filter(b => b.defeated).length;
    const activatedPools = pools.filter(p => p.activated).length;
    const unlockedColosseums = colosseums.filter(c => c.unlocked).length;

    // --- Invasion Regions ---
    const regionAreas = regionEntries.reduce((acc, r) => {
        const a = r.area || 'Other';
        (acc[a] ??= []).push(r);
        return acc;
    }, {} as Record<string, db.RegionEntry[]>);
    const unlockedRegionsCount = regionEntries.filter(r => r.unlocked).length;

    const handleRegionToggle = async (r: db.RegionEntry, unlocked: boolean) => {
        await runWorldAction('invasion_region_set', 1, () => SetRegionUnlocked(charIdx, r.id, unlocked));
        setRegionEntries(prev => prev.map(x => x.id === r.id ? {...x, unlocked} : x));
        onMutate?.();
    };
    const handleUnlockAreaRegions = async (area: string) => {
        const next = regionEntries.filter(r => r.unlocked || r.area === area).map(r => r.id);
        await runWorldAction('invasion_regions_unlock_area', regionEntries.filter(r => !r.unlocked && r.area === area).length, () => BulkSetUnlockedRegions(charIdx, next));
        setRegionEntries(prev => prev.map(r => r.area === area ? {...r, unlocked: true} : r));
        onMutate?.();
    };
    const handleLockAreaRegions = async (area: string) => {
        const next = regionEntries.filter(r => r.unlocked && r.area !== area).map(r => r.id);
        await runWorldAction('invasion_regions_lock_area', regionEntries.filter(r => r.unlocked && r.area === area).length, () => BulkSetUnlockedRegions(charIdx, next));
        setRegionEntries(prev => prev.map(r => r.area === area ? {...r, unlocked: false} : r));
        onMutate?.();
    };
    const handleUnlockAllRegions = async () => {
        if (!regionEntries.length) return;
        await runWorldAction('invasion_regions_unlock_all', regionEntries.filter(r => !r.unlocked).length, () => BulkSetUnlockedRegions(charIdx, regionEntries.map(r => r.id)));
        setRegionEntries(prev => prev.map(r => ({...r, unlocked: true})));
        onMutate?.();
    };
    const handleLockAllRegions = async () => {
        if (!regionEntries.some(r => r.unlocked)) return;
        await runWorldAction('invasion_regions_lock_all', regionEntries.filter(r => r.unlocked).length, () => BulkSetUnlockedRegions(charIdx, []));
        setRegionEntries(prev => prev.map(r => ({...r, unlocked: false})));
        onMutate?.();
    };

    if (loading) return (
        <div className="py-16 flex flex-col items-center justify-center space-y-3">
            <div className="w-5 h-5 border-2 border-foreground/20 border-t-foreground rounded-full animate-spin" />
            <p className="text-[11px] font-bold text-muted-foreground uppercase tracking-widest">Scanning...</p>
        </div>
    );

    return (
        <div className="flex-1 min-h-0 space-y-3 animate-in fade-in slide-in-from-bottom-4 duration-700 pb-8 overflow-y-auto custom-scrollbar pr-2">
            {/* Map Popover */}
            {selectedMap && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-background/90 backdrop-blur-sm animate-in fade-in duration-300 p-4 md:p-8" onClick={() => setSelectedMap(null)}>
                    <div className="relative max-w-4xl w-full h-full flex flex-col items-center justify-center animate-in zoom-in-95 duration-300">
                        <img src={selectedMap.path} alt={selectedMap.name} className="max-w-full max-h-full object-contain rounded-lg shadow-2xl border border-border/50" onError={e => (e.currentTarget.src = '/src/assets/images/logo-universal.png')} />
                        <div className="absolute bottom-3 left-1/2 -translate-x-1/2 bg-background/80 backdrop-blur-md px-4 py-2 rounded-full border border-border/50 shadow-xl">
                            <h3 className="text-xs font-black uppercase tracking-widest text-foreground text-center">{selectedMap.name}</h3>
                        </div>
                    </div>
                </div>
            )}

            {zoomedAttire && createPortal(
                <div role="dialog" aria-label="Spectral Steed Attire preview"
                    className="fixed inset-0 z-[100] flex cursor-pointer items-center justify-center bg-black/85 backdrop-blur-sm"
                    onClick={() => setZoomedAttire(null)}>
                    <img src={zoomedAttire.path} alt={zoomedAttire.name}
                        className="h-96 w-96 max-h-[85vh] max-w-[85vw] rounded-xl object-contain shadow-2xl animate-in zoom-in-90 duration-300"
                        onClick={event => event.stopPropagation()} />
                    <button type="button" aria-label="Close attire preview" onClick={() => setZoomedAttire(null)}
                        className="absolute right-6 top-6 text-white/70 transition-colors hover:text-white">
                        <svg className="h-8 w-8" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2" d="M6 18L18 6M6 6l12 12" />
                        </svg>
                    </button>
                </div>,
                document.body,
            )}

            {pendingBossKill && (
                <WorldChangeConfirmModal
                    bosses={pendingBossKill.bosses}
                    onCancel={() => setPendingBossKill(null)}
                    onConfirm={() => { setPendingBossKill(null); pendingBossKill.proceed(); }}
                />
            )}

            {/* Sub-tab selector */}
            <div className="inline-flex gap-1.5 p-1 bg-muted/30 rounded-lg border border-border/50">
                {(['exploration', 'progress', 'unlocks'] as const).map(st => (
                    <button key={st} onClick={() => setActiveSubTab(st)}
                        className={`px-4 py-1.5 rounded-md text-[10px] font-black uppercase tracking-wider transition-all ${activeSubTab === st ? 'bg-green-700/80 shadow-sm text-white' : 'text-muted-foreground hover:text-foreground hover:bg-muted/40'}`}>
                        {st}
                    </button>
                ))}
            </div>

            {/* ═══════════════════════════════════════════
                EXPLORATION SUB-TAB
               ═══════════════════════════════════════════ */}
            {activeSubTab === 'exploration' && (
                <div className="space-y-3 animate-in fade-in duration-200">
                    {/* Map */}
                    <AccordionSection id="world-map" title="Map" progress={{current: enabledMapRegions, total: totalMapRegions}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="map_reveal_full" onConfirm={handleRevealAllMap} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Reveal All</RiskActionButton>
                            <button onClick={handleResetMap} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Reset</button>
                        </>}>
                        <RiskSectionBanner riskKey="map_reveal_full" className="mb-3" />
                        {mapSystemEntries.length > 0 && (
                            <div className="flex items-center flex-wrap gap-x-4 gap-y-1 mb-2 pb-2 border-b border-border/30">
                                {mapSystemEntries.map(e => (
                                    <label key={e.id} className="flex items-center space-x-1.5 group cursor-pointer">
                                        <Chk checked={e.enabled} onChange={v => handleSystemFlagToggle(e, v)} />
                                        <span className={`text-[11px] font-bold uppercase tracking-widest ${e.enabled ? 'text-foreground' : 'text-muted-foreground'}`}>{e.name}</span>
                                    </label>
                                ))}
                            </div>
                        )}
                        <div className="grid grid-cols-2 gap-x-4 gap-y-1">
                            {Object.entries(mapAreas).sort(([a], [b]) => a.localeCompare(b)).map(([area, ae]) => (
                                <div key={area} className="break-inside-avoid">
                                    <button onClick={() => setExpandedMapAreas(p => ({...p, [area]: !p[area]}))}
                                        className="w-full flex items-center gap-1.5 py-1 hover:bg-muted/20 rounded transition-all">
                                        <svg className={`w-2.5 h-2.5 transition-transform ${expandedMapAreas[area] ? 'rotate-90 text-primary' : 'text-muted-foreground'}`}
                                            fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2.5" d="M9 5l7 7-7 7" /></svg>
                                        <span className="text-[11px] font-bold uppercase tracking-wider text-foreground">{area}</span>
                                        <MiniProgress current={ae.filter(e => e.enabled).length} total={ae.length} />
                                    </button>
                                    {expandedMapAreas[area] && ae.map(e => (
                                        <label key={e.id} className="flex items-center space-x-2 py-0.5 px-4 cursor-pointer hover:bg-muted/20 rounded">
                                            <Chk checked={e.enabled} onChange={v => handleMapRegionToggle(e, v)} />
                                            <span className={`text-[10px] font-semibold truncate ${e.enabled ? 'text-foreground' : 'text-muted-foreground'}`}>{e.name}</span>
                                        </label>
                                    ))}
                                </div>
                            ))}
                        </div>
                    </AccordionSection>

                    {/* Sites of Grace */}
                    <AccordionSection id="world-graces" title="Sites of Grace" progress={{current: visitedGraces, total: graces.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_grace_unlock" onConfirm={handleUnlockAllGraces} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock All</RiskActionButton>
                            <button onClick={handleLockAllGraces} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                            <label className="flex items-center space-x-1 cursor-pointer" title="Unlock All leaves boss-arena graces (marked B) locked. It does not defeat bosses or change boss flags.">
                                <Chk checked={skipBossArenas} onChange={setSkipBossArenas} />
                                <span className="text-[11px] font-black uppercase tracking-widest text-muted-foreground">Skip Boss Arenas</span>
                            </label>
                        </>}>
                        <div className="accordion-grid">
                            {Object.entries(regions).sort().map(([region, rg]) => {
                                const vc = rg.filter(g => g.visited).length;
                                const mapPath = getRegionMapPath(region);
                                return (
                                    <div key={region} className="accordion-grid-item border border-border/50 rounded-lg overflow-hidden">
                                        <div className="flex items-center justify-between px-2 py-1.5 bg-muted/10 hover:bg-muted/20 transition-all">
                                            <button onClick={() => setExpandedRegions(p => ({...p, [region]: !p[region]}))} className="flex items-center gap-1.5 flex-1 text-left">
                                                <svg className={`w-2.5 h-2.5 transition-transform ${expandedRegions[region] ? 'rotate-90 text-primary' : 'text-muted-foreground'}`}
                                                    fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2.5" d="M9 5l7 7-7 7" /></svg>
                                                <span className="text-[11px] font-bold uppercase tracking-wider">{region}</span>
                                            </button>
                                            <div className="flex items-center gap-1.5">
                                                {vc < rg.length && <button onClick={() => handleUnlockRegionGraces(rg)} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock</button>}
                                                {mapPath && (
                                                    <button onClick={() => setSelectedMap({name: region, path: mapPath})}
                                                        className="w-5 h-5 rounded bg-muted/50 border border-border/50 overflow-hidden hover:border-primary/50 transition-all">
                                                        <img src={mapPath} alt="" className="w-full h-full object-cover opacity-60 hover:opacity-100" onError={e => (e.currentTarget.style.display = 'none')} />
                                                    </button>
                                                )}
                                                <MiniProgress current={vc} total={rg.length} />
                                            </div>
                                        </div>
                                        {expandedRegions[region] && (
                                            <div className="px-2 py-1 space-y-0.5">
                                                {rg.map(g => (
                                                    <label key={g.id} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/30 cursor-pointer">
                                                        <Chk checked={g.visited} onChange={v => handleGraceToggle(g, v)} />
                                                        <span className={`text-[10px] truncate font-semibold ${g.visited ? 'text-foreground' : 'text-muted-foreground'}`}>{g.name}</span>
                                                        {g.isBossArena && <span className="text-[11px] font-black text-amber-500 bg-amber-500/10 px-1 rounded">B</span>}
                                                    </label>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                );
                            })}
                        </div>
                        <p className="text-[10px] text-muted-foreground/60 px-1 pt-1">
                            Sites of Grace unlocked here will appear on the map and become available for fast travel, with no need to activate them on the first visit. If the game still asks you to touch graces unlocked by an older version, use Unlock All again.
                        </p>
                    </AccordionSection>

                    {/* Colosseums */}
                    <AccordionSection id="world-colosseums" title="Colosseums" progress={{current: unlockedColosseums, total: colosseums.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_colosseum" onConfirm={handleUnlockAllColosseums} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock All</RiskActionButton>
                            <button onClick={handleLockAllColosseums} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                        </>}>
                        <div className="grid grid-cols-1 md:grid-cols-3 gap-2">
                            {colosseums.map(c => (
                                <label key={c.id} className="flex items-center space-x-3 cursor-pointer py-2 px-3 rounded border border-border hover:border-primary/40 transition-all">
                                    <Chk checked={c.unlocked} onChange={v => handleColosseumToggle(c, v)} />
                                    <div>
                                        <p className={`text-[11px] font-black uppercase tracking-wide ${c.unlocked ? 'text-foreground' : 'text-muted-foreground'}`}>{c.name}</p>
                                        <p className="text-[11px] font-bold text-muted-foreground uppercase tracking-widest">{c.region}</p>
                                    </div>
                                </label>
                            ))}
                        </div>
                    </AccordionSection>

                    {/* Summoning Pools */}
                    <AccordionSection id="world-pools" title="Summoning Pools" progress={{current: activatedPools, total: pools.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_summoning_pool" onConfirm={handleGlobalActivateAllPools} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Activate All</RiskActionButton>
                            <button onClick={handleGlobalDeactivateAllPools} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Deactivate All</button>
                        </>}>
                        <div className="accordion-grid">
                            {Object.entries(poolRegions).sort().map(([region, rp]) => {
                                const ac = rp.filter(p => p.activated).length;
                                return (
                                    <div key={region} className="accordion-grid-item border border-border/50 rounded-lg overflow-hidden">
                                        <div className="flex items-center justify-between px-2 py-1.5 bg-muted/10 hover:bg-muted/20 transition-all">
                                            <button onClick={() => setExpandedPoolRegions(p => ({...p, [region]: !p[region]}))} className="flex items-center gap-1.5 flex-1 text-left">
                                                <svg className={`w-2.5 h-2.5 transition-transform ${expandedPoolRegions[region] ? 'rotate-90 text-primary' : 'text-muted-foreground'}`}
                                                    fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2.5" d="M9 5l7 7-7 7" /></svg>
                                                <span className="text-[11px] font-bold uppercase tracking-wider">{region}</span>
                                            </button>
                                            <div className="flex items-center gap-1.5">
                                                {ac < rp.length && <button onClick={() => handleActivateAllPools(rp)} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Activate</button>}
                                                <MiniProgress current={ac} total={rp.length} />
                                            </div>
                                        </div>
                                        {expandedPoolRegions[region] && (
                                            <div className="px-2 py-1 space-y-0.5">
                                                {rp.map(p => (
                                                    <label key={p.id} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/30 cursor-pointer">
                                                        <Chk checked={p.activated} onChange={v => handlePoolToggle(p, v)} />
                                                        <span className={`text-[10px] truncate font-semibold ${p.activated ? 'text-foreground' : 'text-muted-foreground'}`}>{p.name}</span>
                                                    </label>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                );
                            })}
                        </div>
                    </AccordionSection>

                    {/* Invasion Regions */}
                    <AccordionSection id="world-regions" title="Invasion Regions" progress={{current: unlockedRegionsCount, total: regionEntries.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_region_unlock" onConfirm={handleUnlockAllRegions} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock All</RiskActionButton>
                            <button onClick={handleLockAllRegions} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                        </>}>
                        <RiskSectionBanner riskKey="bulk_region_unlock" className="mb-3" />
                        <p className="text-[11px] text-muted-foreground/70 italic px-1 pb-2">
                            Map regions stored in the save's Regions struct. Controls invasion eligibility (PvP / NPC) and blue summons.
                        </p>
                        <div className="accordion-grid">
                            {Object.entries(regionAreas).sort().map(([area, rs]) => {
                                const uc = rs.filter(r => r.unlocked).length;
                                return (
                                    <div key={area} className="accordion-grid-item border border-border/50 rounded-lg overflow-hidden">
                                        <div className="flex items-center justify-between px-2 py-1.5 bg-muted/10 hover:bg-muted/20 transition-all gap-1">
                                            <button onClick={() => setExpandedRegionAreas(p => ({...p, [area]: !p[area]}))} className="flex items-center gap-1.5 flex-1 text-left">
                                                <svg className={`w-2.5 h-2.5 transition-transform ${expandedRegionAreas[area] ? 'rotate-90 text-primary' : 'text-muted-foreground'}`}
                                                    fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2.5" d="M9 5l7 7-7 7" /></svg>
                                                <span className="text-[11px] font-bold uppercase tracking-wider">{area}</span>
                                            </button>
                                            <MiniProgress current={uc} total={rs.length} />
                                            <button onClick={() => handleUnlockAreaRegions(area)} className={`${btnSm} ml-1 hover:text-primary hover:border-primary/50`} title="Unlock all in area">+</button>
                                            <button onClick={() => handleLockAreaRegions(area)} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`} title="Lock all in area">−</button>
                                        </div>
                                        {expandedRegionAreas[area] && (
                                            <div className="px-2 py-1 space-y-0.5">
                                                {rs.map(r => (
                                                    <label key={r.id} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/10 cursor-pointer">
                                                        <Chk checked={r.unlocked} onChange={v => handleRegionToggle(r, v)} />
                                                        <span className={`text-[10px] truncate font-semibold ${r.unlocked ? 'text-foreground' : 'text-muted-foreground'}`}>{r.name}</span>
                                                    </label>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                );
                            })}
                        </div>
                    </AccordionSection>
                </div>
            )}

            {/* ═══════════════════════════════════════════
                PROGRESS SUB-TAB
               ═══════════════════════════════════════════ */}
            {activeSubTab === 'progress' && (
                <div className="space-y-3 animate-in fade-in duration-200">
                    {/* Bosses */}
                    <AccordionSection id="world-bosses" title="Bosses"
                        progress={{current: defeatedBosses, total: bosses.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_boss_kill" onConfirm={handleGlobalKillAll} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Kill All</RiskActionButton>
                            <button onClick={handleGlobalRespawnAll} className={`${btnSm} hover:text-green-400 hover:border-green-400/50`}>Respawn All</button>
                            <div className="w-px h-3 bg-border/50" />
                            {(['all', 'main', 'field'] as const).map(f => (
                                <button key={f} onClick={() => setBossFilter(f)}
                                    className={`px-2 py-0.5 rounded text-[11px] font-black uppercase tracking-widest transition-all ${bossFilter === f ? 'bg-muted text-foreground border border-border' : 'text-muted-foreground hover:text-foreground'}`}>{f}</button>
                            ))}
                            {/* Kill All and Respawn All follow the text filter, also while its field is collapsed. */}
                            {bossQuery && <button onClick={() => setBossSearch('')} title="Kill All and Respawn All change only these bosses. Click to clear the filter."
                                className="px-2 py-0.5 rounded text-[11px] font-black text-primary bg-primary/10">Filtered: {filteredBosses.length} ✕</button>}
                            <span className="text-[11px] font-bold text-muted-foreground">{defeatedMain}/{mainBosses.length}m</span>
                        </>}>
                        <input type="text" aria-label="Filter bosses" placeholder="Search name or region..."
                            value={bossSearch} onChange={e => setBossSearch(e.target.value)}
                            className="w-full mb-2 bg-background border border-border rounded px-2 py-1 text-[11px] font-bold text-foreground focus:outline-none focus:border-primary" />
                        <p className="text-[11px] text-muted-foreground px-1 pb-2">
                            A kill sets every flag the game sets, including the reward as taken. The item itself is not added: add it in the Item Database tab. Respawn keeps rewards and quest progress.
                        </p>
                        <div className="accordion-grid">
                            {Object.entries(bossRegions).sort().map(([region, rb]) => {
                                const dc = rb.filter(b => b.defeated).length;
                                return (
                                    <div key={region} className="accordion-grid-item border border-border/50 rounded-lg overflow-hidden">
                                        <div className="flex items-center justify-between px-2 py-1.5 bg-muted/10 hover:bg-muted/20 transition-all">
                                            <button onClick={() => setExpandedBossRegions(p => ({...p, [region]: !p[region]}))} className="flex items-center gap-1.5 flex-1 text-left">
                                                <svg className={`w-2.5 h-2.5 transition-transform ${expandedBossRegions[region] ? 'rotate-90 text-primary' : 'text-muted-foreground'}`}
                                                    fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2.5" d="M9 5l7 7-7 7" /></svg>
                                                <span className="text-[11px] font-bold uppercase tracking-wider">{region}</span>
                                            </button>
                                            <div className="flex items-center gap-1.5">
                                                {rb.some(isKillTarget) && <button onClick={() => handleKillAll(rb)} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Kill</button>}
                                                {rb.some(isRespawnTarget) && <button onClick={() => handleRespawnAll(rb)} className={`${btnSm} hover:text-green-400 hover:border-green-400/50`}>Respawn</button>}
                                                <MiniProgress current={dc} total={rb.length} />
                                            </div>
                                        </div>
                                        {expandedBossRegions[region] && (
                                            <div className="px-2 py-1 space-y-0.5">
                                                {rb.map(b => (
                                                    <label key={b.id} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/30 cursor-pointer">
                                                        <ChkX checked={b.defeated} onChange={v => handleBossToggle(b, v)} />
                                                        <span className={`text-[10px] truncate font-semibold ${b.defeated ? 'text-foreground line-through opacity-60' : 'text-muted-foreground'}`}>{b.name}</span>
                                                        {b.remembrance && <span className="text-[11px] font-black text-amber-500">R</span>}
                                                        {b.type === 'main' && !b.remembrance && <span className="text-[11px] font-black text-primary">M</span>}
                                                        {b.partial && <span title="Some defeat flags are set and some are not. Kill or respawn the boss to fix it."
                                                            className="text-[10px] font-black text-amber-800 dark:text-amber-300 bg-amber-500/10 px-1 rounded">Incomplete</span>}
                                                        {b.worldChange && <span title={b.worldChange} className="text-[10px] font-black text-primary bg-primary/10 px-1 rounded">World</span>}
                                                    </label>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                );
                            })}
                        </div>
                    </AccordionSection>

                    {/* NPC Quests */}
                    <AccordionSection id="world-quests" title="NPC Quests" badge={`${questNPCs.length} NPCs`}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <select value={selectedNPC} onChange={e => handleSelectNPC(e.target.value)} disabled={questLoading}
                                className="bg-background border border-border rounded px-2 py-0.5 text-[10px] font-bold text-foreground focus:outline-none focus:border-primary max-w-[200px] disabled:opacity-50">
                                <option value="">Select NPC...</option>
                                {questNPCs.map(n => <option key={n} value={n}>{n}</option>)}
                            </select>
                            {questLoading && <div className="w-3.5 h-3.5 border-2 border-foreground/20 border-t-foreground rounded-full animate-spin" />}
                            {questProgress && <span className="text-[11px] font-bold text-muted-foreground">{questCompletedSteps}/{questTotalSteps}</span>}
                        </>}>
                        <RiskSectionBanner riskKey="quest_step_skip" className="mb-3" />
                        {!selectedNPC && (
                            <div className="py-6 text-center">
                                <p className="text-[10px] text-muted-foreground font-bold uppercase tracking-wider">Select an NPC to view quest progress</p>
                            </div>
                        )}
                        {selectedNPC && !questProgress && questLoading && (
                            <div className="py-6 flex justify-center">
                                <div className="w-4 h-4 border-2 border-foreground/20 border-t-foreground rounded-full animate-spin" />
                            </div>
                        )}
                        {selectedNPC && questProgress && (
                            <div className="space-y-1">
                                {questProgress.steps.map((step, idx) => {
                                    const isExpanded = !!expandedSteps[idx];
                                    const matchedFlags = step.flags?.filter(f => f.current === (f.target === 1)).length ?? 0;
                                    const totalFlags = step.flags?.length ?? 0;
                                    const partial = !step.complete && matchedFlags > 0;
                                    return (
                                        <div key={idx} className={`border rounded-lg overflow-hidden ${step.complete ? 'border-primary/30' : 'border-border/50'}`}>
                                            <div className={`px-2 py-1.5 flex items-start gap-2 ${isExpanded ? 'bg-muted/20 border-b border-border/50' : 'hover:bg-muted/10'}`}>
                                                <span className={`flex-shrink-0 w-5 h-5 rounded-full flex items-center justify-center text-[11px] font-black mt-0.5
                                                    ${step.complete ? 'bg-primary text-primary-foreground' : partial ? 'bg-amber-500/20 text-amber-500 border border-amber-500/40' : 'bg-muted text-muted-foreground border border-border'}`}>
                                                    {step.complete ? <svg className="w-2.5 h-2.5" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="3.5" d="M5 13l4 4L19 7" /></svg> : idx + 1}
                                                </span>
                                                <button onClick={() => setExpandedSteps(p => ({...p, [idx]: !p[idx]}))} className="flex-1 text-left min-w-0">
                                                    <p className={`text-[10px] font-semibold ${step.complete ? 'text-foreground' : 'text-muted-foreground'}`}>{step.description}</p>
                                                    {step.location && <p className="text-[11px] text-muted-foreground/70 font-bold uppercase tracking-widest mt-0.5">{step.location}</p>}
                                                </button>
                                                <div className="flex items-center gap-2 flex-shrink-0">
                                                    {totalFlags > 0 && (
                                                        <button onClick={() => setExpandedSteps(p => ({...p, [idx]: !p[idx]}))}
                                                            className={`text-[11px] font-black uppercase px-1.5 py-0.5 rounded border ${step.complete ? 'text-primary border-primary/50 bg-primary/10' : partial ? 'text-amber-500 border-amber-500/40 bg-amber-500/10' : 'text-muted-foreground border-border bg-muted/50'}`}>
                                                            {matchedFlags}/{totalFlags}
                                                        </button>
                                                    )}
                                                    {!step.complete && <RiskActionButton riskKey="quest_step_skip" onConfirm={() => handleSetQuestStep(idx)} disabled={questLoading} className={`${btnSm} hover:text-primary hover:border-primary/50 disabled:opacity-50 disabled:cursor-not-allowed`}>Set</RiskActionButton>}
                                                    {matchedFlags > 0 && <RiskActionButton riskKey="quest_step_skip" onConfirm={() => handleUnsetQuestStep(step)} disabled={questLoading} className={`${btnSm} hover:text-red-400 hover:border-red-400/50 disabled:opacity-50 disabled:cursor-not-allowed`}>Unset</RiskActionButton>}
                                                </div>
                                            </div>
                                            {isExpanded && step.flags && step.flags.length > 0 && (
                                                <div className="px-2 py-1 bg-muted/5 grid grid-cols-2 gap-x-4 gap-y-0.5">
                                                    {step.flags.map((f, fi) => {
                                                        const matches = f.current === (f.target === 1);
                                                        return (
                                                            <button key={fi} type="button" onClick={() => handleQuestFlagToggle(f)} disabled={questLoading}
                                                                className="flex items-center gap-1.5 py-0.5 rounded text-left hover:bg-muted/20 focus:outline-none focus:ring-1 focus:ring-primary/50 disabled:opacity-50 disabled:cursor-not-allowed">
                                                                <span className={`w-1.5 h-1.5 rounded-full ${matches ? 'bg-primary' : 'bg-muted-foreground/30'}`} />
                                                                <span className="text-[11px] font-mono text-muted-foreground/70">{f.id}</span>
                                                                <span className={`text-[11px] font-black uppercase ${matches ? 'text-primary' : 'text-muted-foreground/50'}`}>{f.current ? 'ON' : 'OFF'}</span>
                                                                <span className="text-[11px] text-muted-foreground/40">{'\u2192'}</span>
                                                                <span className="text-[11px] font-black uppercase text-muted-foreground/70">{f.target === 1 ? 'ON' : 'OFF'}</span>
                                                            </button>
                                                        );
                                                    })}
                                                </div>
                                            )}
                                        </div>
                                    );
                                })}
                            </div>
                        )}
                    </AccordionSection>
                </div>
            )}

            {/* ═══════════════════════════════════════════
                UNLOCKS SUB-TAB
               ═══════════════════════════════════════════ */}
            {activeSubTab === 'unlocks' && (
                <div className="space-y-3 animate-in fade-in duration-200">
                    {/* Gestures */}
                    <AccordionSection id="world-gestures" title="Gestures" progress={{current: unlockedGestures, total: visibleGestures.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_gestures_unlock" onConfirm={handleUnlockAllGestures} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock All</RiskActionButton>
                            <button onClick={handleLockAllGestures} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                        </>}>
                        <div className="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-x-6 gap-y-0.5">
                            {visibleGestures.map(g => {
                                const banRisk = g.flags?.includes('ban_risk');
                                const hasOtherCopy = otherGestureCopyUnlocked(g);
                                const riskKey: RiskKey | null = g.flags?.includes('cut_content') ? 'cut_content'
                                    : g.flags?.includes('pre_order') ? 'pre_order'
                                    : g.flags?.includes('dlc_duplicate') ? 'dlc_duplicate'
                                    : banRisk ? 'ban_risk' : null;
                                return (
                                    <div key={g.id} title={hasOtherCopy ? 'This character already has this gesture.' : undefined} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/30">
                                        <label className="flex items-center space-x-2 flex-1 min-w-0 cursor-pointer">
                                            <Chk checked={g.unlocked} disabled={hasOtherCopy} onChange={v => handleGestureToggle(g, v)} />
                                            <span className={`text-[10px] truncate font-semibold ${g.unlocked ? 'text-foreground' : 'text-muted-foreground'}`}>
                                                {g.name}
                                            </span>
                                        </label>
                                        {riskKey && <RiskInfoIcon riskKey={riskKey} />}
                                    </div>
                                );
                            })}
                        </div>
                    </AccordionSection>

                    {/* Cookbooks */}
                    <AccordionSection id="world-cookbooks" title="Cookbooks" progress={{current: unlockedCookbooks, total: cookbooks.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_cookbook" onConfirm={handleUnlockAllCookbooks} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock All</RiskActionButton>
                            <button onClick={handleLockAllCookbooks} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                        </>}>
                        <div className="accordion-grid">
                            {Object.entries(cookbookCategories).sort(([a], [b]) => a.localeCompare(b)).map(([cat, cbs]) => {
                                const uc = cbs.filter(c => c.unlocked).length;
                                return (
                                    <div key={cat} className="accordion-grid-item border border-border/50 rounded-lg overflow-hidden">
                                        <div className="flex items-center justify-between px-2 py-1.5 bg-muted/10 hover:bg-muted/20 transition-all">
                                            <button onClick={() => setExpandedCookbookCategories(p => ({...p, [cat]: !p[cat]}))} className="flex items-center gap-1.5 flex-1 text-left">
                                                <svg className={`w-2.5 h-2.5 transition-transform ${expandedCookbookCategories[cat] ? 'rotate-90 text-primary' : 'text-muted-foreground'}`}
                                                    fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2.5" d="M9 5l7 7-7 7" /></svg>
                                                <span className="text-[11px] font-bold uppercase tracking-wider">{cat}</span>
                                            </button>
                                            <MiniProgress current={uc} total={cbs.length} />
                                        </div>
                                        {expandedCookbookCategories[cat] && (
                                            <div className="px-2 py-1 space-y-0.5">
                                                {cbs.map(c => (
                                                    <label key={c.id} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/30 cursor-pointer">
                                                        <Chk checked={c.unlocked} onChange={v => handleCookbookToggle(c, v)} />
                                                        <span className={`text-[10px] truncate font-semibold ${c.unlocked ? 'text-foreground' : 'text-muted-foreground'}`}>{c.name}</span>
                                                    </label>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                );
                            })}
                        </div>
                    </AccordionSection>

                    {/* Bell Bearings */}
                    <AccordionSection id="world-bells" title="Bell Bearings" progress={{current: unlockedBBs, total: bellBearings.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey="bulk_bell_bearing" onConfirm={handleUnlockAllBBs} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock All</RiskActionButton>
                            <button onClick={handleLockAllBBs} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                        </>}>
                        <div className="accordion-grid">
                            {Object.entries(bbCategories).sort(([a], [b]) => a.localeCompare(b)).map(([cat, bbs]) => {
                                const uc = bbs.filter(b => b.unlocked).length;
                                return (
                                    <div key={cat} className="accordion-grid-item border border-border/50 rounded-lg overflow-hidden">
                                        <div className="flex items-center justify-between px-2 py-1.5 bg-muted/10 hover:bg-muted/20 transition-all">
                                            <button onClick={() => setExpandedBBCategories(p => ({...p, [cat]: !p[cat]}))} className="flex items-center gap-1.5 flex-1 text-left">
                                                <svg className={`w-2.5 h-2.5 transition-transform ${expandedBBCategories[cat] ? 'rotate-90 text-primary' : 'text-muted-foreground'}`}
                                                    fill="none" stroke="currentColor" viewBox="0 0 24 24"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2.5" d="M9 5l7 7-7 7" /></svg>
                                                <span className="text-[11px] font-bold uppercase tracking-wider">{cat}</span>
                                            </button>
                                            <MiniProgress current={uc} total={bbs.length} />
                                        </div>
                                        {expandedBBCategories[cat] && (
                                            <div className="px-2 py-1 space-y-0.5">
                                                {bbs.map(b => (
                                                    <label key={b.id} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/30 cursor-pointer">
                                                        <Chk checked={b.unlocked} onChange={v => handleBBToggle(b, v)} />
                                                        <span className={`text-[10px] truncate font-semibold ${b.unlocked ? 'text-foreground' : 'text-muted-foreground'}`}>{b.name}</span>
                                                    </label>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                );
                            })}
                        </div>
                    </AccordionSection>

                    {/* Whetblades */}
                    <AccordionSection id="world-whetblades" title="Whetblades" progress={{current: unlockedWBs, total: whetblades.length}}
                        resetSignal={saveLoadKey}
                        actions={<>
                            <button onClick={handleUnlockAllWBs} className={`${btnSm} hover:text-primary hover:border-primary/50`}>Unlock All</button>
                            <button onClick={handleLockAllWBs} className={`${btnSm} hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                        </>}>
                        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-x-6 gap-y-0.5">
                            {whetblades.map(w => (
                                <label key={w.id} className="flex items-center space-x-2 py-0.5 px-1 rounded hover:bg-muted/30 cursor-pointer">
                                    <Chk checked={w.unlocked} onChange={v => handleWBToggle(w, v)} />
                                    <span className={`text-[10px] truncate font-semibold ${w.unlocked ? 'text-foreground' : 'text-muted-foreground'}`}>{w.name}</span>
                                </label>
                            ))}
                        </div>
                    </AccordionSection>

                    {/* Spectral Steed Attire (Regulation 1.17) */}
                    <AccordionSection id="world-spectral-steed-attire" title="Spectral Steed Attire"
                        progress={{current: attireOwnedCount, total: attireTotalCount}} resetSignal={saveLoadKey}
                        actions={<>
                            <RiskActionButton riskKey={attireAddWarningAcknowledged ? null : 'tarnished_edition_dlc'}
                                onConfirm={() => acknowledgeAttireAddWarning(handleAttireUnlockAll)}
                                disabled={!missingAttires.length}
                                className={`${btnSm} disabled:opacity-40 hover:text-primary hover:border-primary/50`}>Unlock All</RiskActionButton>
                            <button type="button" onClick={handleAttireLockAll}
                                disabled={!ownedDlcAttires.length}
                                className={`${btnSm} disabled:opacity-40 hover:text-red-400 hover:border-red-400/50`}>Lock All</button>
                        </>}>
                        <div className="space-y-2">
                            <RiskSectionBanner riskKey="tarnished_edition_dlc" />
                            <p className="text-[10px] leading-relaxed text-muted-foreground px-1">
                                {RISK_INFO.tarnished_edition_dlc.whyBan}
                            </p>
                            {attire?.status === 'legacy' && (
                                <p className="text-[10px] text-muted-foreground px-1">
                                    No appearance flag is set on this save — pick one below to make the current appearance explicit.
                                </p>
                            )}
                            {attire?.status === 'conflict' && (
                                <p className="text-[10px] text-muted-foreground px-1">
                                    More than one appearance flag is set on this save — pick one below to resolve it.
                                </p>
                            )}
                            <div className="space-y-0.5">
                                {(attire?.entries || []).map(e => {
                                    const isActive = attireActiveId === e.id;
                                    const isDefault = e.itemId === 0;
                                    return (
                                        <div key={e.id} data-testid={`attire-row-${e.id}`} className="flex items-center gap-2 py-1 px-1 rounded hover:bg-muted/30">
                                            {e.iconPath
                                                ? <button type="button" aria-label={`Preview ${e.name}`}
                                                    onClick={() => setZoomedAttire({name: e.name, path: e.iconPath})}
                                                    className="w-6 h-6 flex-shrink-0 cursor-zoom-in rounded hover:bg-muted/50">
                                                    <img src={e.iconPath} alt="" className="w-full h-full object-contain" />
                                                </button>
                                                : <span className="w-6 h-6" />}
                                            <span className={`text-[10px] font-semibold flex-1 min-w-0 truncate ${isActive ? 'text-foreground' : 'text-muted-foreground'}`}>{e.name}</span>
                                            {isActive && <span className="text-[9px] font-black uppercase tracking-widest text-primary">Active</span>}
                                            {!isDefault && (
                                                <RiskActionButton riskKey={attireAddWarningAcknowledged ? null : 'tarnished_edition_dlc'}
                                                    onConfirm={() => acknowledgeAttireAddWarning(() => handleAttireAdd(e))}
                                                    disabled={e.owned}
                                                    className={`${btnSm} disabled:opacity-40 hover:text-primary hover:border-primary/50`}>Add</RiskActionButton>
                                            )}
                                            <button type="button" onClick={() => handleAttireSet(e)}
                                                disabled={isActive || !e.owned}
                                                className={`${btnSm} disabled:opacity-40 hover:text-primary hover:border-primary/50`}>Set</button>
                                        </div>
                                    );
                                })}
                            </div>
                        </div>
                    </AccordionSection>

                </div>
            )}
        </div>
    );
}
