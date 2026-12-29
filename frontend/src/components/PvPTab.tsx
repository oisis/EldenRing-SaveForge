import {useState} from 'react';
import {NetworkTab} from './NetworkTab';
import {PresetsTab} from './PresetsTab';
import {SuperMerchantTab} from './SuperMerchantTab';
import {PlayerColoursTab} from './PlayerColoursTab';
import {QualityOfLifeTab} from './QualityOfLifeTab';
import {OnlineWorldTab} from './OnlineWorldTab';
import type {PvPOptions} from '../App';

// Feature flag — set to true when Presets feature is ready for release.
const ENABLE_ADVANCED_PRESETS = false;
// Feature flag — Super Merchant is complete but hidden until it is needed.
const ENABLE_SUPER_MERCHANT = false;

type PvPSubTab = 'presets' | 'network' | 'super merchant' | 'player colours' | 'quality of life' | 'online world';

interface PvPTabProps {
    charIdx: number;
    platform: string | null;
    pvpOpts: PvPOptions;
    onPvpOptsChange: (opts: PvPOptions) => void;
    onMutate?: () => void;
}

export function PvPTab({charIdx, platform, pvpOpts: _pvpOpts, onPvpOptsChange: _onPvpOptsChange, onMutate}: PvPTabProps) {
    const [subTab, setSubTab] = useState<PvPSubTab>('network');
    const visibleTabs = (['network', ...(ENABLE_SUPER_MERCHANT ? ['super merchant'] : []), 'player colours', 'quality of life', 'online world', ...(ENABLE_ADVANCED_PRESETS ? ['presets'] : [])] as PvPSubTab[]);
    const activeTab: PvPSubTab = visibleTabs.includes(subTab) ? subTab : 'network';

    return (
        <div className="flex-1 flex flex-col min-h-0 gap-4">
            <div className="flex gap-1.5 p-1 bg-muted/30 rounded-lg border border-border/50 shrink-0 self-start">
                {visibleTabs.map(t => (
                    <button key={t} onClick={() => setSubTab(t)}
                        className={`px-4 py-1.5 rounded-md text-[10px] font-black uppercase tracking-wider transition-all ${
                            activeTab === t
                                ? 'bg-green-700/80 shadow-sm text-white'
                                : 'text-muted-foreground hover:text-foreground hover:bg-muted/40'
                        }`}>
                        {t}
                    </button>
                ))}
            </div>

            {activeTab === 'presets' && ENABLE_ADVANCED_PRESETS && (
                <PresetsTab charIdx={charIdx} onMutate={onMutate} />
            )}
            {activeTab === 'network' && (
                <div className="flex-1 overflow-y-auto custom-scrollbar pr-2">
                    <NetworkTab platform={platform} />
                </div>
            )}
            {activeTab === 'super merchant' && ENABLE_SUPER_MERCHANT && (
                <SuperMerchantTab platform={platform} />
            )}
            {activeTab === 'player colours' && (
                <div className="flex-1 overflow-y-auto custom-scrollbar pr-2">
                    <PlayerColoursTab platform={platform} />
                </div>
            )}
            {activeTab === 'quality of life' && (
                <div className="flex-1 overflow-y-auto custom-scrollbar pr-2">
                    <QualityOfLifeTab platform={platform} />
                </div>
            )}
            {activeTab === 'online world' && (
                <div className="flex-1 overflow-y-auto custom-scrollbar pr-2">
                    <OnlineWorldTab platform={platform} />
                </div>
            )}
        </div>
    );
}
