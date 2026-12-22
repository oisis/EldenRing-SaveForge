// ItemsApplyMode lets the user pick what happens to items the template does not
// list. "Replace" is offered only when the template carries an order: the order
// is what says it describes a whole inventory or storage.
interface Props {
    // sections are the template's selected section keys.
    sections: string[];
    replace: boolean;
    onChange: (replace: boolean) => void;
    disabled?: boolean;
}

export function templateContainers(sections: string[]): string {
    const names: string[] = [];
    if (sections.includes('inventoryLayout')) names.push('inventory');
    if (sections.includes('storageLayout')) names.push('storage');
    return names.join(' and ');
}

export function ItemsApplyMode({ sections, replace, onChange, disabled }: Props) {
    const containers = templateContainers(sections);
    const offerReplace = sections.includes('items') && containers !== '';
    if (!offerReplace) return null;
    return (
        <fieldset data-testid="items-apply-mode" disabled={disabled} className="space-y-1">
            <label className="flex items-start gap-2 cursor-pointer">
                <input
                    type="radio"
                    data-testid="items-apply-mode-add"
                    checked={!replace}
                    onChange={() => onChange(false)}
                    className="mt-0.5"
                />
                <span>
                    <span className="font-bold">Add missing items</span>
                    <span className="text-muted-foreground"> and keep everything the character has.</span>
                </span>
            </label>
            <label className="flex items-start gap-2 cursor-pointer">
                <input
                    type="radio"
                    data-testid="items-apply-mode-replace"
                    checked={replace}
                    onChange={() => onChange(true)}
                    className="mt-0.5"
                />
                <span>
                    <span className="font-bold">Replace the {containers}</span>
                    <span className="text-muted-foreground">
                        {' '}
                        with the template. Weapons, armor, talismans, spells, Ashes of War, Spirit Ashes, ammo,
                        materials and consumables it does not list are removed. Key items, flasks and reusable
                        tools stay. A template from an older version removes only the kinds of items it
                        contains.
                    </span>
                </span>
            </label>
        </fieldset>
    );
}
