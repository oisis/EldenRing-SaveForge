export type AddSettings = {
    upgrade25: number;
    upgrade10: number;
    infuseOffset: number;
    upgradeAsh: number;
    talismansHighestOnly: boolean;
    includeAshenCapital: boolean;
};

export const DEFAULT_ADD_SETTINGS: AddSettings = { upgrade25: 0, upgrade10: 0, infuseOffset: 0, upgradeAsh: 0, talismansHighestOnly: false, includeAshenCapital: false };

const STORAGE_KEY = 'setting:savedAddSettings';
// Held values per slot number only, so one save's levels showed up in every other save.
const LEGACY_KEY = 'setting:charAddSettings';

// A slot number alone does not identify a character: another save has its own slot 0.
export const addSettingsKey = (slot: number, name: string) => `${slot}:${name}`;

export function loadSavedAddSettings(): Record<string, AddSettings> {
    try {
        localStorage.removeItem(LEGACY_KEY);
        const parsed = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}');
        return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {};
    } catch { return {}; }
}

export function storeSavedAddSettings(saved: Record<string, AddSettings>) {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(saved));
}

export const sameAddSettings = (a: AddSettings, b: AddSettings) =>
    (Object.keys(DEFAULT_ADD_SETTINGS) as (keyof AddSettings)[]).every(k => a[k] === b[k]);

type OwnedItem = { maxUpgrade?: number; currentUpgrade?: number; category?: string; subCategory?: string };

/** Highest levels the character already owns, used until the user picks or saves their own. */
export function detectAddSettings(items: OwnedItem[]): AddSettings {
    const maxOf = (pred: (i: OwnedItem) => boolean) =>
        items.filter(pred).reduce((m, i) => Math.max(m, i.currentUpgrade ?? 0), 0);
    return {
        ...DEFAULT_ADD_SETTINGS,
        upgrade25: maxOf(i => i.maxUpgrade === 25),
        upgrade10: maxOf(i => i.maxUpgrade === 10 && i.category === 'Weapon'),
        upgradeAsh: maxOf(i => i.subCategory === 'ashes'),
    };
}
