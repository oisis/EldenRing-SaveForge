// The sections of the World tab a template can carry, grouped by its sub-tabs.
// The keys mirror WorldField* in backend/templates/schema_world.go.
export const WORLD_TEMPLATE_GROUPS = [
    {
        key: 'exploration',
        heading: 'World: Exploration',
        fields: [
            { key: 'map', label: 'Map' },
            { key: 'graces', label: 'Sites of Grace' },
            { key: 'colosseums', label: 'Colosseums' },
            { key: 'summoningPools', label: 'Summoning Pools' },
            { key: 'invasionRegions', label: 'Invasion Regions' },
        ],
    },
    {
        key: 'progress',
        heading: 'World: Progress',
        fields: [
            { key: 'bosses', label: 'Bosses' },
            { key: 'quests', label: 'NPC Quests' },
        ],
    },
    {
        key: 'unlocks',
        heading: 'World: Unlocks',
        fields: [
            { key: 'gestures', label: 'Gestures' },
            { key: 'cookbooks', label: 'Cookbooks' },
            { key: 'bellBearings', label: 'Bell Bearings' },
            { key: 'whetblades', label: 'Whetblades' },
            { key: 'steedAttires', label: 'Spectral Steed Attire' },
        ],
    },
] as const;

export type WorldFieldKey = (typeof WORLD_TEMPLATE_GROUPS)[number]['fields'][number]['key'];

export const WORLD_TEMPLATE_FIELDS: ReadonlyArray<{ key: WorldFieldKey; label: string }> =
    WORLD_TEMPLATE_GROUPS.flatMap(group => [...group.fields]);
