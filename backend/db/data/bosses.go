package data

// BossQuestStep moves a character's quest state the way the game does when the
// boss dies. The states of one character exclude each other, so the step only
// applies when the character is still in one of the From states.
type BossQuestStep struct {
	From []uint32
	To   uint32
	// With is a second state that must be set too, or 0. The game makes such a
	// step only for a character who has not been met yet.
	With uint32
}

// BossData holds the static definition of a boss encounter.
type BossData struct {
	Name        string
	Region      string
	Type        string // "main" or "field"
	Remembrance bool   // Drops a Remembrance item

	// KillFlag decides whether the boss stands in its arena.
	KillFlag uint32
	// State holds the flags that say "this boss is dead" in the current journey,
	// KillFlag included. A respawn clears these.
	State []uint32
	// Extra holds the other flags the game sets on the kill: rewards taken,
	// unlocks, story progress and the 61xxx record, which the game keeps even
	// in a new journey. A respawn leaves them alone.
	Extra []uint32
	// Clear holds flags the game turns off on the kill.
	Clear []uint32
	// Quest holds conditional character quest steps.
	Quest []BossQuestStep
	// Revive holds the quest flags that keep a boss dead as a character. The game
	// sets the kill flag again on load, or skips the encounter, while they are
	// on, so a respawn clears them too.
	Revive []uint32
	// WorldChange describes a permanent change of the world, if there is one.
	WorldChange string
}

// Bosses maps a boss ID to its definition. Bosses with a global 9xxx defeat
// flag use it as ID, the others use their kill flag. Saved templates store
// these IDs, so they must not change.
//
// The flags were measured in the game (1.17.2, offline): every boss was killed
// and the event flags were compared before the kill, after it and after a
// reload. The 1xxx flags of 22 bosses come from save files only. Left out on
// purpose: tutorial popups, time of day, and map flags in the 2000, 3000 and
// 5000 ranges, which the game rebuilds or clears by itself.
var Bosses = map[uint32]BossData{
	// ============================================================
	// BASE GAME — Legacy Dungeons & Main Story (9100-9135)
	// ============================================================

	// Stormveil Castle
	9100: {
		Name: "Margit, the Fell Omen", Region: "Stormveil Castle", Type: "main",
		KillFlag: 10000850,
		State:    []uint32{10000850, 1100, 9100},
		Extra:    []uint32{9325, 60510, 61100},
	},
	9101: {
		Name: "Godrick the Grafted", Region: "Stormveil Castle", Type: "main", Remembrance: true,
		KillFlag: 10000800,
		State:    []uint32{10000800, 1101, 9101},
		Extra:    []uint32{171, 181, 731, 3919, 9304, 9376, 9391, 61101, 510010, 10000760, 10000761},
		Clear:    []uint32{10009614},
		Quest:    []BossQuestStep{{From: []uint32{3905}, To: 3907}},
	},

	// Chapel of Anticipation
	9103: {
		Name: "Grafted Scion", Region: "Chapel of Anticipation", Type: "field",
		KillFlag: 10010800,
		State:    []uint32{10010800, 1103, 9103},
		Extra:    []uint32{61103, 510030},
	},

	// Leyndell, Royal Capital
	9104: {
		Name: "Morgott, the Omen King", Region: "Leyndell, Royal Capital", Type: "main", Remembrance: true,
		KillFlag: 11000800,
		State:    []uint32{11000800, 1104, 9104},
		Extra:    []uint32{173, 181, 731, 1100, 9100, 9306, 9325, 9378, 60510, 61100, 61104, 510040, 10000850},
	},
	9105: {
		Name: "Godfrey, First Elden Lord (Golden Shade)", Region: "Leyndell, Royal Capital", Type: "main",
		KillFlag: 11000850,
		State:    []uint32{11000850, 1105, 9105},
		Extra:    []uint32{9329, 60520, 61105},
	},

	// Leyndell, Ashen Capital
	9106: {
		Name: "Sir Gideon Ofnir, the All-Knowing", Region: "Leyndell, Ashen Capital", Type: "main",
		KillFlag: 11050850,
		State:    []uint32{11050850, 1106, 9106},
		Extra:    []uint32{61106, 510060},
	},
	9107: {
		Name: "Hoarah Loux, Warrior", Region: "Leyndell, Ashen Capital", Type: "main", Remembrance: true,
		KillFlag: 11050800,
		State:    []uint32{11050800, 1107, 9107},
		Extra:    []uint32{9311, 61107, 510070},
	},

	// Grand Cloister
	9108: {
		Name: "Astel, Naturalborn of the Void", Region: "Grand Cloister", Type: "main", Remembrance: true,
		KillFlag: 12040800,
		State:    []uint32{12040800, 1108, 9108},
		Extra:    []uint32{9333, 61108, 510080},
	},

	// Ainsel River
	9109: {
		Name: "Dragonkin Soldier of Nokstella", Region: "Ainsel River", Type: "field",
		KillFlag: 12010800,
		State:    []uint32{12010800, 1109, 9109},
		Extra:    []uint32{9322, 61109, 510090},
	},

	// Siofra Aqueduct
	9110: {
		Name: "Valiant Gargoyles", Region: "Siofra Aqueduct", Type: "field",
		KillFlag: 12020800,
		State:    []uint32{12020800, 1110, 9110},
		Extra:    []uint32{9324, 61110, 65800, 65840, 510100},
	},

	// Deeproot Depths
	9111: {
		Name: "Lichdragon Fortissax", Region: "Deeproot Depths", Type: "main", Remembrance: true,
		KillFlag: 12030850,
		State:    []uint32{12030850, 1111, 9111},
		Extra:    []uint32{9319, 61111, 510110, 12030705, 12030706},
	},

	// Mohgwyn Palace
	9112: {
		Name: "Mohg, Lord of Blood", Region: "Mohgwyn Palace", Type: "main", Remembrance: true,
		KillFlag: 12050800,
		State:    []uint32{12050800, 1112, 9112},
		Extra:    []uint32{175, 181, 731, 9309, 9376, 9391, 61112, 510120, 12059205},
	},

	// Crumbling Farum Azula
	9114: {
		Name: "Godskin Duo", Region: "Crumbling Farum Azula", Type: "main",
		KillFlag: 13000850,
		State:    []uint32{13000850, 1114, 9114},
		Extra:    []uint32{9320, 61114, 65800, 65847, 510140},
	},
	9115: {
		Name: "Dragonlord Placidusax", Region: "Crumbling Farum Azula", Type: "main", Remembrance: true,
		KillFlag: 13000830,
		State:    []uint32{13000830, 1115, 9115},
		Extra:    []uint32{9312, 61115, 71301, 510150},
	},
	9116: {
		Name: "Maliketh, the Black Blade", Region: "Crumbling Farum Azula", Type: "main", Remembrance: true,
		KillFlag: 13000800,
		State:    []uint32{13000800, 1116, 9116},
		// Without 118 the game starts the scene after this fight about a minute
		// into the next load, wherever the player is.
		Extra:       []uint32{118, 300, 301, 9310, 9380, 61116, 510160},
		WorldChange: "Leyndell becomes the Ashen Capital",
	},

	// Academy of Raya Lucaria
	9117: {
		Name: "Red Wolf of Radagon", Region: "Academy of Raya Lucaria", Type: "main",
		KillFlag: 14000850,
		State:    []uint32{14000850, 1117, 9117},
		Extra:    []uint32{9326, 60440, 61117},
	},
	9118: {
		Name: "Rennala, Queen of the Full Moon", Region: "Academy of Raya Lucaria", Type: "main", Remembrance: true,
		KillFlag: 14000800,
		State:    []uint32{14000800, 1118, 9118},
		Extra:    []uint32{161, 177, 181, 197, 721, 731, 9318, 61118, 14000702, 14000804},
		Quest:    []BossQuestStep{{From: []uint32{3185}, To: 3191}},
	},

	// Miquella's Haligtree
	9119: {
		Name: "Loretta, Knight of the Haligtree", Region: "Miquella's Haligtree", Type: "main",
		KillFlag: 15000850,
		State:    []uint32{15000850, 1119, 9119},
		Extra:    []uint32{9332, 61119, 510190},
	},
	9120: {
		Name: "Malenia, Blade of Miquella", Region: "Miquella's Haligtree", Type: "main", Remembrance: true,
		KillFlag: 15000800,
		State:    []uint32{15000800, 1120, 9120},
		Extra:    []uint32{176, 181, 731, 9308, 61120, 510200},
	},

	// Volcano Manor
	9121: {
		Name: "Godskin Noble", Region: "Volcano Manor", Type: "main",
		KillFlag: 16000850,
		State:    []uint32{16000850, 1121, 9121},
		Extra:    []uint32{9327, 61121, 510210},
	},
	9122: {
		Name: "Rykard, Lord of Blasphemy", Region: "Volcano Manor", Type: "main", Remembrance: true,
		KillFlag: 16000800,
		State:    []uint32{16000800, 1122, 9122},
		Extra:    []uint32{174, 181, 731, 9307, 9376, 9391, 61122, 510220, 16009270},
		Quest:    []BossQuestStep{{From: []uint32{3680}, To: 3683, With: 3685}},
	},

	// Elden Throne
	9123: {
		Name: "Elden Beast", Region: "Elden Throne", Type: "main", Remembrance: true,
		KillFlag: 19000800,
		State:    []uint32{19000800, 1123, 9123},
		Extra:    []uint32{9381, 61123, 510230, 19000801, 19000804, 19001100},
	},

	// Subterranean Shunning-Grounds
	9125: {
		Name: "Mohg, the Omen", Region: "Subterranean Shunning-Grounds", Type: "field",
		KillFlag: 35000800,
		State:    []uint32{35000800, 1125, 9125},
		Extra:    []uint32{9330, 61125, 510250, 35008203},
	},

	// Ruin-Strewn Precipice
	9126: {
		Name: "Magma Wyrm Makar", Region: "Ruin-Strewn Precipice", Type: "field",
		KillFlag: 39200800,
		State:    []uint32{39200800, 1126, 9126},
		Extra:    []uint32{9328, 61126, 510260},
	},

	// Fringefolk Hero's Grave
	9128: {
		Name: "Ulcerated Tree Spirit", Region: "Fringefolk Hero's Grave", Type: "field",
		KillFlag: 18000800,
		State:    []uint32{18000800, 1128, 9128},
		Extra:    []uint32{61128, 510280},
	},

	// Volcano Manor (Abductor)
	9129: {
		Name: "Abductor Virgins", Region: "Volcano Manor", Type: "field",
		KillFlag: 16000860,
		State:    []uint32{16000860, 1129, 9129},
		Extra:    []uint32{61129, 510290},
	},

	// Redmane Castle
	9130: {
		Name: "Starscourge Radahn", Region: "Redmane Castle", Type: "main", Remembrance: true,
		KillFlag: 1252380800,
		State:    []uint32{1252380800, 1130, 9130},
		// 310, 910, 9410, 9413, 9415 to 9417, 1052389200 and 12523807x0 are set
		// by the falling star cutscene. Without them the game plays it on the
		// next load.
		Extra: []uint32{172, 181, 310, 731, 910, 3091, 9305, 9376, 9391, 9410, 9412, 9413, 9414, 9415, 9416, 9417, 61130, 510300, 1052389200, 1252380710, 1252380720},
	},

	// Mountaintops of the Giants
	9131: {
		Name: "Fire Giant", Region: "Mountaintops of the Giants", Type: "main", Remembrance: true,
		KillFlag: 1252520800,
		State:    []uint32{1252520800, 1052520800, 1131, 9131},
		Extra:    []uint32{9321, 9379, 61131, 510310},
	},

	// Siofra River
	9132: {
		Name: "Ancestor Spirit", Region: "Siofra River", Type: "field",
		KillFlag: 12080800,
		State:    []uint32{12080800, 1132, 9132},
		Extra:    []uint32{9337, 61132, 510320},
	},

	// Ancestral Woods / Nokron
	9133: {
		Name: "Regal Ancestor Spirit", Region: "Ancestral Woods", Type: "main", Remembrance: true,
		KillFlag: 12090800,
		State:    []uint32{12090800, 1133, 9133},
		Extra:    []uint32{9323, 91133, 510330},
	},

	// Nokron, Eternal City
	9134: {
		Name: "Mimic Tear", Region: "Nokron, Eternal City", Type: "field",
		KillFlag: 12020850,
		State:    []uint32{12020850, 1134, 9134},
		Extra:    []uint32{9331, 91134, 510340},
	},

	// Deeproot Depths
	9135: {
		Name: "Fia's Champions", Region: "Deeproot Depths", Type: "field",
		KillFlag: 12030800,
		State:    []uint32{12030800, 1135, 9135},
		Extra:    []uint32{61135, 510350},
	},

	// ============================================================
	// BASE GAME — Divine Towers (9170-9175)
	// ============================================================
	9173: {
		Name: "Godskin Apostle", Region: "Divine Tower of Caelid", Type: "field",
		KillFlag: 34130800,
		State:    []uint32{34130800, 1173, 9173},
		Extra:    []uint32{61173, 510730},
	},
	9174: {
		Name: "Fell Twins", Region: "Divine Tower of East Altus", Type: "field",
		KillFlag: 34140850,
		State:    []uint32{34140850, 1174, 9174},
		Extra:    []uint32{510740, 11000510, 11000511, 11000519, 11000520, 11000521, 11000525, 11000526, 11000602, 11009468, 34140510, 34140511, 34140519, 34140851, 34140860, 34140865},
	},

	// ============================================================
	// BASE GAME — Fortress Bosses (9180-9184)
	// ============================================================
	9180: {
		Name: "Leonine Misbegotten", Region: "Castle Morne", Type: "field",
		KillFlag: 1043300800,
		State:    []uint32{1043300800, 1180, 9180},
		Extra:    []uint32{9334, 61180, 510800},
	},
	9181: {
		Name: "Royal Knight Loretta", Region: "Carian Manor", Type: "field",
		KillFlag: 1035500800,
		State:    []uint32{1035500800, 1181, 9181},
		Extra:    []uint32{9335, 61181, 65800, 65852, 510810},
	},
	9182: {
		Name: "Elemer of the Briar", Region: "The Shaded Castle", Type: "field",
		KillFlag: 1039540800,
		State:    []uint32{1039540800, 1182, 9182},
		Extra:    []uint32{9336, 61182, 510820},
	},
	9183: {
		Name: "Crucible Knight & Misbegotten Warrior", Region: "Redmane Castle", Type: "field",
		KillFlag: 1051360800,
		State:    []uint32{1051360800, 1183, 9183},
		Extra:    []uint32{61183, 510830},
	},
	9184: {
		Name: "Commander Niall", Region: "Castle Sol", Type: "field",
		KillFlag: 1051570800,
		State:    []uint32{1051570800, 1184, 9184},
		Extra:    []uint32{9338, 61184, 510840},
	},

	// ============================================================
	// BASE GAME — Catacomb Bosses (9200-9222)
	// ============================================================
	9200: {
		Name: "Cemetery Shade", Region: "Tombsward Catacombs", Type: "field",
		KillFlag: 30000800,
		State:    []uint32{30000800, 1200, 9200},
		Extra:    []uint32{61200, 520000},
	},
	9201: {
		Name: "Erdtree Burial Watchdog", Region: "Impaler's Catacombs", Type: "field",
		KillFlag: 30010800,
		State:    []uint32{30010800, 1201, 9201},
		Extra:    []uint32{61201, 520010, 30010790},
	},
	9202: {
		Name: "Erdtree Burial Watchdog", Region: "Stormfoot Catacombs", Type: "field",
		KillFlag: 30020800,
		State:    []uint32{30020800, 1202, 9202},
		Extra:    []uint32{61202, 520020},
	},
	9203: {
		Name: "Black Knife Assassin", Region: "Deathtouched Catacombs", Type: "field",
		KillFlag: 30110800,
		State:    []uint32{30110800, 1203, 9203},
		Extra:    []uint32{61203, 520030, 30110790},
	},
	9204: {
		Name: "Grave Warden Duelist", Region: "Murkwater Catacombs", Type: "field",
		KillFlag: 30040800,
		State:    []uint32{30040800, 1204, 9204},
		Extra:    []uint32{61204, 520040},
	},
	9205: {
		Name: "Cemetery Shade", Region: "Black Knife Catacombs", Type: "field",
		KillFlag: 30050800,
		State:    []uint32{30050800, 1205, 9205},
		Extra:    []uint32{61205, 520050, 30050880},
	},
	9206: {
		Name: "Spirit-Caller Snail", Region: "Road's End Catacombs", Type: "field",
		KillFlag: 30030800,
		State:    []uint32{30030800, 1206, 9206},
		Extra:    []uint32{61206, 520060},
	},
	9207: {
		Name: "Erdtree Burial Watchdog", Region: "Cliffbottom Catacombs", Type: "field",
		KillFlag: 30060800,
		State:    []uint32{30060800, 1207, 9207},
		Extra:    []uint32{61207, 520070},
	},
	9208: {
		Name: "Ancient Hero of Zamor", Region: "Sainted Hero's Grave", Type: "field",
		KillFlag: 30080800,
		State:    []uint32{30080800, 1208, 9208},
		Extra:    []uint32{61208, 520080, 30080790},
	},
	9209: {
		Name: "Red Wolf of the Champion", Region: "Gelmir Hero's Grave", Type: "field",
		KillFlag: 30090800,
		State:    []uint32{30090800, 1209, 9209},
		Extra:    []uint32{61209, 520090, 30090790},
	},
	9210: {
		Name: "Crucible Knight & Crucible Knight Ordovis", Region: "Auriza Hero's Grave", Type: "field",
		KillFlag: 30100800,
		State:    []uint32{30100800, 1210, 9210},
		Extra:    []uint32{61210, 520100},
	},
	9211: {
		Name: "Perfumer Tricia & Misbegotten Warrior", Region: "Unsightly Catacombs", Type: "field",
		KillFlag: 30120800,
		State:    []uint32{30120800, 1211, 9211},
		Extra:    []uint32{61211, 520110},
	},
	9212: {
		Name: "Erdtree Burial Watchdog", Region: "Wyndham Catacombs", Type: "field",
		KillFlag: 30070800,
		State:    []uint32{30070800, 1212, 9212},
		Extra:    []uint32{61212, 520120},
	},
	9213: {
		Name: "Grave Warden Duelist", Region: "Auriza Side Tomb", Type: "field",
		KillFlag: 30130800,
		State:    []uint32{30130800, 1213, 9213},
		Extra:    []uint32{61213, 520130, 30130790},
	},
	9214: {
		Name: "Erdtree Burial Watchdogs", Region: "Minor Erdtree Catacombs", Type: "field",
		KillFlag: 30140800,
		State:    []uint32{30140800, 1214, 9214},
		Extra:    []uint32{61214, 520140},
	},
	9215: {
		Name: "Cemetery Shade", Region: "Caelid Catacombs", Type: "field",
		KillFlag: 30150800,
		State:    []uint32{30150800, 1215, 9215},
		Extra:    []uint32{61215, 520150},
	},
	9216: {
		Name: "Putrid Tree Spirit", Region: "War-Dead Catacombs", Type: "field",
		KillFlag: 30160800,
		State:    []uint32{30160800, 1216, 9216},
		Extra:    []uint32{61216, 520160},
	},
	9217: {
		Name: "Ancient Hero of Zamor", Region: "Giant-Conquering Hero's Grave", Type: "field",
		KillFlag: 30170800,
		State:    []uint32{30170800, 1217, 9217},
		Extra:    []uint32{61217, 520170, 30170521},
	},
	9218: {
		Name: "Ulcerated Tree Spirit", Region: "Giants' Mountaintop Catacombs", Type: "field",
		KillFlag: 30180800,
		State:    []uint32{30180800, 1218, 9218},
		Extra:    []uint32{61218, 520180},
	},
	9219: {
		Name: "Putrid Grave Warden Duelist", Region: "Consecrated Snowfield Catacombs", Type: "field",
		KillFlag: 30190800,
		State:    []uint32{30190800, 1219, 9219},
		Extra:    []uint32{61219, 520190},
	},
	9220: {
		Name: "Stray Mimic Tear", Region: "Hidden Path to the Haligtree", Type: "field",
		KillFlag: 30200800,
		State:    []uint32{30200800, 1220, 9220},
		Extra:    []uint32{61220, 520200},
	},
	9221: {
		Name: "Black Knife Assassin", Region: "Black Knife Catacombs", Type: "field",
		KillFlag: 30050850,
		State:    []uint32{30050850, 1221, 9221},
		Extra:    []uint32{61221, 520210},
	},
	9222: {
		Name: "Esgar, Priest of Blood", Region: "Leyndell Catacombs", Type: "field",
		KillFlag: 35000850,
		State:    []uint32{35000850, 1222, 9222},
		Extra:    []uint32{61222, 520220},
	},

	// ============================================================
	// BASE GAME — Cave Bosses (9230-9249)
	// ============================================================
	9230: {
		Name: "Miranda the Blighted Bloom", Region: "Tombsward Cave", Type: "field",
		KillFlag: 31020800,
		State:    []uint32{31020800, 1230, 9230},
		Extra:    []uint32{61230, 520300},
	},
	9231: {
		Name: "Runebear", Region: "Earthbore Cave", Type: "field",
		KillFlag: 31010800,
		State:    []uint32{31010800, 1231, 9231},
		Extra:    []uint32{61231, 520310},
	},
	9232: {
		Name: "Patches", Region: "Murkwater Cave", Type: "field",
		KillFlag: 31000800,
		State:    []uint32{31000800, 1232, 9232},
		Extra:    []uint32{61232, 400183, 520320, 31000845, 31009811},
		Quest:    []BossQuestStep{{From: []uint32{3682}, To: 3683}},
		Revive:   []uint32{3683},
	},
	9233: {
		Name: "Beastman of Farum Azula", Region: "Groveside Cave", Type: "field",
		KillFlag: 31030800,
		State:    []uint32{31030800, 1233, 9233},
		Extra:    []uint32{61233, 520330},
	},
	9234: {
		Name: "Demi-Human Chiefs", Region: "Coastal Cave", Type: "field",
		KillFlag: 31150800,
		State:    []uint32{31150800, 1234, 9234},
		Extra:    []uint32{60140, 61234, 520340},
	},
	9235: {
		Name: "Guardian Golem", Region: "Highroad Cave", Type: "field",
		KillFlag: 31170800,
		State:    []uint32{31170800, 1235, 9235},
		Extra:    []uint32{61235, 520350},
	},
	9236: {
		Name: "Cleanrot Knight", Region: "Stillwater Cave", Type: "field",
		KillFlag: 31040800,
		State:    []uint32{31040800, 1236, 9236},
		Extra:    []uint32{61236, 520360},
	},
	9237: {
		Name: "Bloodhound Knight", Region: "Lakeside Crystal Cave", Type: "field",
		KillFlag: 31050800,
		State:    []uint32{31050800, 1237, 9237},
		Extra:    []uint32{61237, 520370},
	},
	9238: {
		Name: "Crystalian Duo", Region: "Academy Crystal Cave", Type: "field",
		KillFlag: 31060800,
		State:    []uint32{31060800, 1238, 9238},
		Extra:    []uint32{61238, 520380, 14000519},
	},
	9239: {
		Name: "Kindred of Rot Duo", Region: "Seethewater Cave", Type: "field",
		KillFlag: 31070800,
		State:    []uint32{31070800, 1239, 9239},
		Extra:    []uint32{61239, 520390},
	},
	9240: {
		Name: "Demi-Human Queen Margot", Region: "Volcano Cave", Type: "field",
		KillFlag: 31090800,
		State:    []uint32{31090800, 1240, 9240},
		Extra:    []uint32{61240, 520400},
	},
	9241: {
		Name: "Omenkiller & Miranda, the Blighted Bloom", Region: "Perfumer's Grotto", Type: "field",
		KillFlag: 31180800,
		State:    []uint32{31180800, 1241, 9241},
		Extra:    []uint32{61241, 520410},
	},
	9242: {
		Name: "Black Knife Assassin", Region: "Sage's Cave", Type: "field",
		KillFlag: 31190800,
		State:    []uint32{31190800, 1242, 9242},
		Extra:    []uint32{61242, 520420, 31190890},
	},
	9243: {
		Name: "Frenzied Duelist", Region: "Gaol Cave", Type: "field",
		KillFlag: 31210800,
		State:    []uint32{31210800, 1243, 9243},
		Extra:    []uint32{61243, 520430},
	},
	9244: {
		Name: "Beastmen of Farum Azula", Region: "Dragonbarrow Cave", Type: "field",
		KillFlag: 31100800,
		State:    []uint32{31100800, 1244, 9244},
		Extra:    []uint32{61244, 520440},
	},
	9245: {
		Name: "Cleanrot Knight Duo", Region: "Abandoned Cave", Type: "field",
		KillFlag: 31200800,
		State:    []uint32{31200800, 1245, 9245},
		Extra:    []uint32{61245, 520450},
	},
	9246: {
		Name: "Putrid Crystalian Trio", Region: "Sellia Hideaway", Type: "field",
		KillFlag: 31110800,
		State:    []uint32{31110800, 1246, 9246},
		Extra:    []uint32{61246, 520460},
	},
	9247: {
		Name: "Misbegotten Crusader", Region: "Cave of the Forlorn", Type: "field",
		KillFlag: 31120800,
		State:    []uint32{31120800, 1247, 9247},
		Extra:    []uint32{61247, 520470},
	},
	9248: {
		Name: "Godskin Apostle & Noble", Region: "Spiritcaller's Cave", Type: "field",
		KillFlag: 31220800,
		State:    []uint32{31220800, 1248, 9248},
		Extra:    []uint32{61248, 520480},
	},
	9249: {
		Name: "Necromancer Garris", Region: "Sage's Cave", Type: "field",
		KillFlag: 31190850,
		State:    []uint32{31190850, 1249, 9249},
		Extra:    []uint32{61249, 520490},
	},

	// ============================================================
	// BASE GAME — Tunnel Bosses (9260-9268)
	// ============================================================
	9260: {
		Name: "Scaly Misbegotten", Region: "Morne Tunnel", Type: "field",
		KillFlag: 32000800,
		State:    []uint32{32000800, 1260, 9260},
		Extra:    []uint32{61260, 520600},
	},
	9261: {
		Name: "Stonedigger Troll", Region: "Limgrave Tunnels", Type: "field",
		KillFlag: 32010800,
		State:    []uint32{32010800, 1261, 9261},
		Extra:    []uint32{61261, 520610},
	},
	9262: {
		Name: "Crystalian", Region: "Raya Lucaria Crystal Tunnel", Type: "field",
		KillFlag: 32020800,
		State:    []uint32{32020800, 1262, 9262},
		Extra:    []uint32{61262, 520620},
	},
	9263: {
		Name: "Stonedigger Troll", Region: "Old Altus Tunnel", Type: "field",
		KillFlag: 32040800,
		State:    []uint32{32040800, 1263, 9263},
		Extra:    []uint32{61263, 520630},
	},
	9264: {
		Name: "Onyx Lord", Region: "Sealed Tunnel", Type: "field",
		KillFlag: 34120800,
		State:    []uint32{34120800, 1264, 9264},
		Extra:    []uint32{61264, 520640},
	},
	9265: {
		Name: "Crystalian Duo", Region: "Altus Tunnel", Type: "field",
		KillFlag: 32050800,
		State:    []uint32{32050800, 1265, 9265},
		Extra:    []uint32{61265, 520650},
	},
	9266: {
		Name: "Magma Wyrm", Region: "Gael Tunnel", Type: "field",
		KillFlag: 32070800,
		State:    []uint32{32070800, 1266, 9266},
		Extra:    []uint32{61266, 520660},
	},
	9267: {
		Name: "Fallingstar Beast", Region: "Sellia Crystal Tunnel", Type: "field",
		KillFlag: 32080800,
		State:    []uint32{32080800, 1267, 9267},
		Extra:    []uint32{61267, 520670},
	},
	9268: {
		Name: "Astel, Stars of Darkness", Region: "Yelough Anix Tunnel", Type: "field",
		KillFlag: 32110800,
		State:    []uint32{32110800, 1268, 9268},
		Extra:    []uint32{61268, 520680},
	},

	// ============================================================
	// SHADOW OF THE ERDTREE — Main / Remembrance Bosses
	// ============================================================
	9140: {
		Name: "Divine Beast Dancing Lion", Region: "Belurat, Tower Settlement", Type: "main", Remembrance: true,
		KillFlag: 20000800,
		State:    []uint32{20000800, 1140, 9140},
		Extra:    []uint32{61140, 510400, 20000707},
	},
	9143: {
		Name: "Promised Consort Radahn", Region: "Enir-Ilim", Type: "main", Remembrance: true,
		KillFlag: 20010800,
		State:    []uint32{20010800, 1143, 9143},
		Extra:    []uint32{61143, 510430, 20010743, 20010763},
	},
	9144: {
		Name: "Golden Hippopotamus", Region: "Shadow Keep", Type: "main",
		KillFlag: 21000850,
		State:    []uint32{21000850, 1144, 9144},
		Extra:    []uint32{61144, 510440, 21000725},
	},
	9146: {
		Name: "Messmer the Impaler", Region: "Shadow Keep", Type: "main", Remembrance: true,
		KillFlag: 21010800,
		State:    []uint32{21010800, 1146, 9146},
		Extra:    []uint32{916, 61146, 510460, 21010701, 21010702, 21010707, 21019205},
	},
	9148: {
		Name: "Putrescent Knight", Region: "Stone Coffin Fissure", Type: "main", Remembrance: true,
		KillFlag: 22000800,
		State:    []uint32{22000800, 1148, 9148},
		Extra:    []uint32{61148, 510480},
	},
	9155: {
		Name: "Metyr, Mother of Fingers", Region: "Cathedral of Manus Metyr", Type: "main", Remembrance: true,
		KillFlag: 25000800,
		State:    []uint32{25000800, 1155, 9155},
		Extra:    []uint32{61155, 510550, 25000701, 2051459207},
	},
	9156: {
		Name: "Midra, Lord of Frenzied Flame", Region: "Midra's Manse", Type: "main", Remembrance: true,
		KillFlag: 28000800,
		State:    []uint32{28000800, 1156, 9156},
		Extra:    []uint32{61156, 510560, 28000702, 28000703, 28000704},
	},
	9160: {
		Name: "Romina, Saint of the Bud", Region: "Church of the Bud", Type: "main", Remembrance: true,
		KillFlag: 2044450800,
		State:    []uint32{2044450800, 1160, 9160},
		Extra:    []uint32{61160, 510600, 2044460706},
		Clear:    []uint32{2049449213},
	},
	9161: {
		Name: "Jori, Elder Inquisitor", Region: "Abyssal Woods", Type: "main",
		KillFlag: 2052430800,
		State:    []uint32{2052430800, 1161, 9161},
		Extra:    []uint32{61161, 510610},
	},
	9162: {
		Name: "Scadutree Avatar", Region: "Scadutree Base", Type: "main", Remembrance: true,
		KillFlag: 2050480800,
		State:    []uint32{2050480800, 1162, 9162},
		Extra:    []uint32{61162, 510620},
	},
	9163: {
		Name: "Bayle the Dread", Region: "Jagged Peak", Type: "main", Remembrance: true,
		KillFlag: 2054390800,
		State:    []uint32{2054390800, 1163, 9163},
		Extra:    []uint32{4279, 61163, 510630, 2048429203, 2048429205, 2048429222, 2052409205, 2052409212, 2054390702, 2054390704, 2054390706},
		Quest:    []BossQuestStep{{From: []uint32{4265, 4267}, To: 4268}},
	},
	9164: {
		Name: "Commander Gaius", Region: "Scaduview", Type: "main", Remembrance: true,
		KillFlag: 2049480800,
		State:    []uint32{2049480800, 1164, 9164},
		Extra:    []uint32{61164, 510640},
	},
	9190: {
		Name: "Rellana, Twin Moon Knight", Region: "Castle Ensis", Type: "main", Remembrance: true,
		KillFlag: 2048440800,
		State:    []uint32{2048440800, 1190, 9190},
		Extra:    []uint32{4379, 4925, 61190, 400612, 510900, 2046429214, 2048440715, 2048450700, 2048450704, 2048459217, 2048459230},
		Clear:    []uint32{2048459286},
		Quest:    []BossQuestStep{{From: []uint32{4365}, To: 4366}},
	},

	// ============================================================
	// SHADOW OF THE ERDTREE — Dungeon Bosses (9270-9281)
	// ============================================================
	9270: {
		Name: "Death Knight", Region: "Fogrift Catacombs", Type: "field",
		KillFlag: 40000800,
		State:    []uint32{40000800, 1270, 9270},
		Extra:    []uint32{61270, 520700},
	},
	9271: {
		Name: "Death Knight", Region: "Scorpion River Catacombs", Type: "field",
		KillFlag: 40010800,
		State:    []uint32{40010800, 1271, 9271},
		Extra:    []uint32{61271, 520710, 520711},
	},
	9275: {
		Name: "Demi-Human Swordmaster Onze", Region: "Belurat Gaol", Type: "field",
		KillFlag: 41000800,
		State:    []uint32{41000800, 1275, 9275},
		Extra:    []uint32{61275, 520750},
	},
	9276: {
		Name: "Curseblade Labirith", Region: "Bonny Gaol", Type: "field",
		KillFlag: 41010800,
		State:    []uint32{41010800, 1276, 9276},
		Extra:    []uint32{61276, 520760},
	},
	9277: {
		Name: "Lamenter", Region: "Lamenter's Gaol", Type: "field",
		KillFlag: 41020800,
		State:    []uint32{41020800, 1277, 9277},
		Extra:    []uint32{61277, 520770},
	},
	9280: {
		Name: "Chief Bloodfiend", Region: "Rivermouth Cave", Type: "field",
		KillFlag: 43000800,
		State:    []uint32{43000800, 1280, 9280},
		Extra:    []uint32{61280, 520800},
	},
	9281: {
		Name: "Ancient Dragon-Man", Region: "Dragon's Pit", Type: "field",
		KillFlag: 43010800,
		State:    []uint32{43010800, 1281, 9281},
		Extra:    []uint32{61281, 520810, 43010500},
	},

	// ============================================================
	// OPEN WORLD, EVERGAOL AND OTHER BOSSES WITHOUT A 9xxx FLAG
	// The ID is the kill flag of the encounter.
	// ============================================================

	// Altus Plateau
	1037510800: {
		Name: "Ancient Dragon Lansseax", Region: "Altus Plateau", Type: "field",
		KillFlag: 1037510800,
		State:    []uint32{1037510800},
		Extra:    []uint32{530300},
	},
	1041520800: {
		Name: "Ancient Dragon Lansseax (First Encounter)", Region: "Altus Plateau", Type: "field",
		KillFlag: 1041520800,
		State:    []uint32{1041520800},
		Extra:    []uint32{530300},
	},
	1040520800: {
		Name: "Black Knife Assassin", Region: "Altus Plateau", Type: "field",
		KillFlag: 1040520800,
		State:    []uint32{1040520800},
		Extra:    []uint32{530350},
	},
	1038510800: {
		Name: "Demi-Human Queen Gilika", Region: "Altus Plateau", Type: "field",
		KillFlag: 1038510800,
		State:    []uint32{1038510800},
	},
	1041500800: {
		Name: "Fallingstar Beast", Region: "Altus Plateau", Type: "field",
		KillFlag: 1041500800,
		State:    []uint32{1041500800},
		Extra:    []uint32{530310},
	},
	1039500800: {
		Name: "Godefroy the Grafted", Region: "Altus Plateau", Type: "field",
		KillFlag: 1039500800,
		State:    []uint32{1039500800},
		Extra:    []uint32{1039507100},
	},
	1042550800: {
		Name: "Godskin Apostle", Region: "Altus Plateau", Type: "field",
		KillFlag: 1042550800,
		State:    []uint32{1042550800},
		Extra:    []uint32{530325},
	},
	1039510800: {
		Name: "Night's Cavalry", Region: "Altus Plateau", Type: "field",
		KillFlag: 1039510800,
		State:    []uint32{1039510800},
		Extra:    []uint32{65800, 65868, 1039517200},
	},
	1040530800: {
		Name: "Sanguine Noble", Region: "Altus Plateau", Type: "field",
		KillFlag: 1040530800,
		State:    []uint32{1040530800},
	},
	1038520800: {
		Name: "Tibia Mariner", Region: "Altus Plateau", Type: "field",
		KillFlag: 1038520800,
		State:    []uint32{1038520800},
		Extra:    []uint32{530385},
	},
	1041510800: {
		Name: "Tree Sentinel Duo", Region: "Altus Plateau", Type: "field",
		KillFlag: 1041510800,
		State:    []uint32{1041510800},
		Extra:    []uint32{530335},
	},
	1041530800: {
		Name: "Wormface", Region: "Altus Plateau", Type: "field",
		KillFlag: 1041530800,
		State:    []uint32{1041530800},
		Extra:    []uint32{65000, 65060},
	},

	// Ancient Ruins of Rauh
	2046460800: {
		Name: "Divine Beast Dancing Lion", Region: "Ancient Ruins of Rauh", Type: "field",
		KillFlag: 2046460800,
		State:    []uint32{2046460800},
		Extra:    []uint32{530940},
	},

	// Bellum Highway
	1036480800: {
		Name: "Night's Cavalry", Region: "Bellum Highway", Type: "field",
		KillFlag: 1036480800,
		State:    []uint32{1036480800},
		Extra:    []uint32{65800, 65835, 1036487400},
	},

	// Caelid
	1049380800: {
		Name: "Commander O'Neil", Region: "Caelid", Type: "field",
		KillFlag: 1049380800,
		State:    []uint32{1049380800},
		Extra:    []uint32{530405},
	},
	1049370850: {
		Name: "Death Rite Bird", Region: "Caelid", Type: "field",
		KillFlag: 1049370850,
		State:    []uint32{1049370850},
		Extra:    []uint32{1049377110},
	},
	1048370800: {
		Name: "Decaying Ekzykes", Region: "Caelid", Type: "field",
		KillFlag: 1048370800,
		State:    []uint32{1048370800},
		Extra:    []uint32{78410, 530400},
	},
	1048400800: {
		Name: "Mad Pumpkin Head Duo", Region: "Caelid", Type: "field",
		KillFlag: 1048400800,
		State:    []uint32{1048400800},
	},
	1049370800: {
		Name: "Night's Cavalry", Region: "Caelid", Type: "field",
		KillFlag: 1049370800,
		State:    []uint32{1049370800},
		Extra:    []uint32{65800, 65874, 1049377100},
	},
	1049390800: {
		Name: "Nox Swordstress & Nox Priest", Region: "Caelid", Type: "field",
		KillFlag: 1049390800,
		State:    []uint32{1049390800},
		Extra:    []uint32{1049397800},
	},
	1047400800: {
		Name: "Putrid Avatar", Region: "Caelid", Type: "field",
		KillFlag: 1047400800,
		State:    []uint32{1047400800},
		Extra:    []uint32{65100, 65280},
	},

	// Capital Outskirts
	1043530800: {
		Name: "Bell Bearing Hunter", Region: "Capital Outskirts", Type: "field",
		KillFlag: 1043530800,
		State:    []uint32{1043530800},
		Extra:    []uint32{1043537400},
	},
	1044530800: {
		Name: "Deathbird", Region: "Capital Outskirts", Type: "field",
		KillFlag: 1044530800,
		State:    []uint32{1044530800},
		Extra:    []uint32{1044537300},
	},
	1045520800: {
		Name: "Draconic Tree Sentinel", Region: "Capital Outskirts", Type: "field",
		KillFlag: 1045520800,
		State:    []uint32{1045520800},
		Extra:    []uint32{530315},
	},

	// Cerulean Coast
	2046380800: {
		Name: "Dancer of Ranah", Region: "Cerulean Coast", Type: "field",
		KillFlag: 2046380800,
		State:    []uint32{2046380800},
		Extra:    []uint32{530810},
	},
	2046400800: {
		Name: "Demi-Human Queen Marigga", Region: "Cerulean Coast", Type: "field",
		KillFlag: 2046400800,
		State:    []uint32{2046400800},
		Extra:    []uint32{530845},
	},
	2048380850: {
		Name: "Ghostflame Dragon", Region: "Cerulean Coast", Type: "field",
		KillFlag: 2048380850,
		State:    []uint32{2048380850},
		Extra:    []uint32{530840},
	},

	// Charo's Hidden Grave
	2047390800: {
		Name: "Death Rite Bird", Region: "Charo's Hidden Grave", Type: "field",
		KillFlag: 2047390800,
		State:    []uint32{2047390800},
		Extra:    []uint32{65800, 65931, 530855},
	},

	// Consecrated Snowfield
	1048570800: {
		Name: "Death Rite Bird", Region: "Consecrated Snowfield", Type: "field",
		KillFlag: 1048570800,
		State:    []uint32{1048570800},
		Extra:    []uint32{1048577700},
	},
	1050560800: {
		Name: "Great Wyrm Theodorix", Region: "Consecrated Snowfield", Type: "field",
		KillFlag: 1050560800,
		State:    []uint32{1050560800},
		Extra:    []uint32{530550},
	},
	1248550800: {
		Name: "Night's Cavalry", Region: "Consecrated Snowfield", Type: "field",
		KillFlag: 1248550800,
		State:    []uint32{1248550800},
		Extra:    []uint32{1048557700, 1048557710},
	},
	1050570850: {
		Name: "Putrid Avatar", Region: "Consecrated Snowfield", Type: "field",
		KillFlag: 1050570850,
		State:    []uint32{1050570850},
		Extra:    []uint32{65130, 65170},
	},

	// Deeproot Depths
	12030390: {
		Name: "Crucible Knight Siluria", Region: "Deeproot Depths", Type: "field",
		KillFlag: 12030390,
		State:    []uint32{12030390},
		Extra:    []uint32{12030391, 12037950, 12037960},
	},

	// Enir-Ilim
	20010761: {
		Name: "Needle Knight Leda and Allies", Region: "Enir-Ilim", Type: "main",
		KillFlag: 20010761,
		State:    []uint32{20010761},
		Extra:    []uint32{4379, 4399, 4419, 4439, 4459, 4479, 4579, 4896, 4902, 12059260, 20019255, 20019257, 2048459297},
		// 4379 stays: Rellana's death sets it too, and the fight still starts.
		Revive: []uint32{4399, 4419, 4439, 4459, 4479, 4579, 4902, 20019255, 20019257},
	},

	// Forbidden Lands
	1049520800: {
		Name: "Black Blade Kindred", Region: "Forbidden Lands", Type: "field",
		KillFlag: 1049520800,
		State:    []uint32{1049520800},
		Extra:    []uint32{530505},
	},
	1048510800: {
		Name: "Night's Cavalry", Region: "Forbidden Lands", Type: "field",
		KillFlag: 1048510800,
		State:    []uint32{1048510800},
		Extra:    []uint32{65800, 65870, 1048517700},
	},

	// Gravesite Plain
	2045440800: {
		Name: "Ghostflame Dragon", Region: "Gravesite Plain", Type: "field",
		KillFlag: 2045440800,
		State:    []uint32{2045440800},
		Extra:    []uint32{530860, 530861},
	},
	2046410800: {
		Name: "Knight of the Solitary Gaol", Region: "Gravesite Plain", Type: "field",
		KillFlag: 2046410800,
		State:    []uint32{2046410800},
		Extra:    []uint32{530820},
	},
	2046450800: {
		Name: "Red Bear", Region: "Gravesite Plain", Type: "field",
		KillFlag: 2046450800,
		State:    []uint32{2046450800},
		Extra:    []uint32{530900},
	},

	// Greyoll's Dragonbarrow
	1049390850: {
		Name: "Battlemage Hugues", Region: "Greyoll's Dragonbarrow", Type: "field",
		KillFlag: 1049390850,
		State:    []uint32{1049390850},
		Extra:    []uint32{1049397850},
	},
	1048410800: {
		Name: "Bell Bearing Hunter", Region: "Greyoll's Dragonbarrow", Type: "field",
		KillFlag: 1048410800,
		State:    []uint32{1048410800},
		Extra:    []uint32{1048417800},
	},
	1051430800: {
		Name: "Black Blade Kindred", Region: "Greyoll's Dragonbarrow", Type: "field",
		KillFlag: 1051430800,
		State:    []uint32{1051430800},
		Extra:    []uint32{530425},
	},
	1050400800: {
		Name: "Elder Dragon Greyoll", Region: "Greyoll's Dragonbarrow", Type: "field",
		KillFlag: 1050400800,
		State:    []uint32{1050400800},
		Extra:    []uint32{1050400599, 1050407800},
	},
	1052410800: {
		Name: "Flying Dragon Greyll", Region: "Greyoll's Dragonbarrow", Type: "field",
		KillFlag: 1052410800,
		State:    []uint32{1052410800},
		Extra:    []uint32{530420},
	},
	1052410850: {
		Name: "Night's Cavalry", Region: "Greyoll's Dragonbarrow", Type: "field",
		KillFlag: 1052410850,
		State:    []uint32{1052410850},
		Extra:    []uint32{65800, 65819, 1052417100},
	},
	1051400800: {
		Name: "Putrid Avatar", Region: "Greyoll's Dragonbarrow", Type: "field",
		KillFlag: 1051400800,
		State:    []uint32{1051400800},
		Extra:    []uint32{65110, 65260},
	},

	// Jagged Peak
	2054390850: {
		Name: "Ancient Dragon Senessax", Region: "Jagged Peak", Type: "field",
		KillFlag: 2054390850,
		State:    []uint32{2054390850},
		Extra:    []uint32{530805},
	},
	2049410800: {
		Name: "Jagged Peak Drake", Region: "Jagged Peak", Type: "field",
		KillFlag: 2049410800,
		State:    []uint32{2049410800},
		Extra:    []uint32{530850},
	},
	2052400800: {
		Name: "Jagged Peak Drake Duo", Region: "Jagged Peak", Type: "field",
		KillFlag: 2052400800,
		State:    []uint32{2052400800},
		Extra:    []uint32{4279, 530800, 2048429205, 2052400700, 2052400704},
		Quest:    []BossQuestStep{{From: []uint32{4265}, To: 4267}},
	},

	// Lake of Rot
	12010850: {
		Name: "Dragonkin Soldier", Region: "Lake of Rot", Type: "field",
		KillFlag: 12010850,
		State:    []uint32{12010850},
		Extra:    []uint32{530600},
	},

	// Limgrave
	1044350800: {
		Name: "Bloodhound Knight Darriwil", Region: "Limgrave", Type: "field",
		KillFlag: 1044350800,
		State:    []uint32{1044350800},
		Extra:    []uint32{530130, 1044350713},
	},
	1043360800: {
		Name: "Flying Dragon Agheel", Region: "Limgrave", Type: "field",
		KillFlag: 1043360800,
		State:    []uint32{1043360800},
		Extra:    []uint32{530110},
	},
	1044360800: {
		Name: "Mad Pumpkin Head", Region: "Limgrave", Type: "field",
		KillFlag: 1044360800,
		State:    []uint32{1044360800},
	},
	1043370800: {
		Name: "Night's Cavalry", Region: "Limgrave", Type: "field",
		KillFlag: 1043370800,
		State:    []uint32{1043370800},
		Extra:    []uint32{65800, 65813, 1043377400},
	},
	18000850: {
		Name: "Soldier of Godrick", Region: "Limgrave", Type: "field",
		KillFlag: 18000850,
		State:    []uint32{18000850},
	},
	1045390800: {
		Name: "Tibia Mariner", Region: "Limgrave", Type: "field",
		KillFlag: 1045390800,
		State:    []uint32{1045390800},
		Extra:    []uint32{4059, 530170, 1044390715, 1045390700, 1045390701},
		Quest:    []BossQuestStep{{From: []uint32{4045}, To: 4046}},
	},
	1042360800: {
		Name: "Tree Sentinel", Region: "Limgrave", Type: "field",
		KillFlag: 1042360800,
		State:    []uint32{1042360800},
		Extra:    []uint32{530100},
	},

	// Liurnia of the Lakes
	1038410800: {
		Name: "Adan, Thief of Fire", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1038410800,
		State:    []uint32{1038410800},
		Extra:    []uint32{530245},
	},
	1037460800: {
		Name: "Bell Bearing Hunter", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1037460800,
		State:    []uint32{1037460800},
		Extra:    []uint32{1037467400},
	},
	1033450800: {
		Name: "Bols, Carian Knight", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1033450800,
		State:    []uint32{1033450800},
		Extra:    []uint32{530250},
	},
	1036450800: {
		Name: "Death Rite Bird", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1036450800,
		State:    []uint32{1036450800},
		Extra:    []uint32{1036457400},
	},
	1037420800: {
		Name: "Deathbird", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1037420800,
		State:    []uint32{1037420800},
		Extra:    []uint32{1037427400},
	},
	1033430800: {
		Name: "Erdtree Avatar (South-West)", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1033430800,
		State:    []uint32{1033430800},
		Extra:    []uint32{65040, 65160},
	},
	1038480800: {
		Name: "Erdtree Avatar (North-East)", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1038480800,
		State:    []uint32{1038480800},
		Extra:    []uint32{65290, 65300, 65310},
	},
	1034500800: {
		Name: "Glintstone Dragon (Ranni's Rise)", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1034500800,
		State:    []uint32{1034500800},
	},
	1034450800: {
		Name: "Glintstone Dragon Smarag", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1034450800,
		State:    []uint32{1034450800},
		Extra:    []uint32{530210},
	},
	1039430800: {
		Name: "Night's Cavalry", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1039430800,
		State:    []uint32{1039430800},
		Extra:    []uint32{65800, 65882, 1039437400},
	},
	1035420800: {
		Name: "Omenkiller", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1035420800,
		State:    []uint32{1035420800},
		Extra:    []uint32{530225},
	},
	1036500800: {
		Name: "Onyx Lord", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1036500800,
		State:    []uint32{1036500800},
		Extra:    []uint32{530255},
	},
	1034480800: {
		Name: "Royal Revenant", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1034480800,
		State:    []uint32{1034480800},
	},
	1039440800: {
		Name: "Tibia Mariner", Region: "Liurnia of the Lakes", Type: "field",
		KillFlag: 1039440800,
		State:    []uint32{1039440800},
		Extra:    []uint32{530240},
	},

	// Moonlight Altar
	1033420800: {
		Name: "Alecto, Black Knife Ringleader", Region: "Moonlight Altar", Type: "field",
		KillFlag: 1033420800,
		State:    []uint32{1033420800},
		Extra:    []uint32{530265},
	},
	1034420800: {
		Name: "Glintstone Dragon Adula", Region: "Moonlight Altar", Type: "field",
		KillFlag: 1034420800,
		State:    []uint32{1034420800},
		Extra:    []uint32{530260},
	},

	// Mountaintops of the Giants
	1254560800: {
		Name: "Borealis the Freezing Fog", Region: "Mountaintops of the Giants", Type: "field",
		KillFlag: 1254560800,
		State:    []uint32{1254560800},
		Extra:    []uint32{530510},
	},
	1050570800: {
		Name: "Death Rite Bird", Region: "Mountaintops of the Giants", Type: "field",
		KillFlag: 1050570800,
		State:    []uint32{1050570800},
		Extra:    []uint32{530530},
	},
	1052560800: {
		Name: "Erdtree Avatar", Region: "Mountaintops of the Giants", Type: "field",
		KillFlag: 1052560800,
		State:    []uint32{1052560800},
		Extra:    []uint32{65050, 65070},
	},
	1053560800: {
		Name: "Roundtable Knight Vyke", Region: "Mountaintops of the Giants", Type: "field",
		KillFlag: 1053560800,
		State:    []uint32{1053560800},
		Extra:    []uint32{530515},
	},

	// Mt. Gelmir
	1037530800: {
		Name: "Demi-Human Queen Maggie", Region: "Mt. Gelmir", Type: "field",
		KillFlag: 1037530800,
		State:    []uint32{1037530800},
	},
	1036540800: {
		Name: "Full-Grown Fallingstar Beast", Region: "Mt. Gelmir", Type: "field",
		KillFlag: 1036540800,
		State:    []uint32{1036540800},
		Extra:    []uint32{530375},
	},
	1035530800: {
		Name: "Magma Wyrm", Region: "Mt. Gelmir", Type: "field",
		KillFlag: 1035530800,
		State:    []uint32{1035530800},
		Extra:    []uint32{9410, 530390},
	},
	1037540810: {
		Name: "Ulcerated Tree Spirit", Region: "Mt. Gelmir", Type: "field",
		KillFlag: 1037540810,
		State:    []uint32{1037540810},
		Extra:    []uint32{65180, 65250},
	},

	// Murkwater Cave

	// Rauh Base
	2044470800: {
		Name: "Rugalea the Great Red Bear", Region: "Rauh Base", Type: "field",
		KillFlag: 2044470800,
		State:    []uint32{2044470800},
		Extra:    []uint32{530905},
	},

	// Scadu Altus
	2049430850: {
		Name: "Black Knight Edreed", Region: "Scadu Altus", Type: "field",
		KillFlag: 2049430850,
		State:    []uint32{2049430850},
		Extra:    []uint32{65800, 65911, 530965},
	},
	2047450800: {
		Name: "Black Knight Garrew", Region: "Scadu Altus", Type: "field",
		KillFlag: 2047450800,
		State:    []uint32{2047450800},
		Extra:    []uint32{530955},
	},
	2051450800: {
		Name: "Count Ymir, Mother of Fingers", Region: "Scadu Altus", Type: "field",
		KillFlag: 2051450800,
		State:    []uint32{2051450800},
		Extra:    []uint32{4857, 400664, 2051450718, 2051450726},
		Quest:    []BossQuestStep{{From: []uint32{4500}, To: 4503}},
	},
	2049440800: {
		Name: "Dryleaf Dane", Region: "Scadu Altus", Type: "field",
		KillFlag: 2049440800,
		State:    []uint32{2049440800},
		Extra:    []uint32{2049449211},
	},
	2049430800: {
		Name: "Ghostflame Dragon", Region: "Scadu Altus", Type: "field",
		KillFlag: 2049430800,
		State:    []uint32{2049430800},
		Extra:    []uint32{530945},
	},
	2051440800: {
		Name: "Rakshasa", Region: "Scadu Altus", Type: "field",
		KillFlag: 2051440800,
		State:    []uint32{2051440800},
		Extra:    []uint32{530830},
	},
	2049450800: {
		Name: "Ralva the Great Red Bear", Region: "Scadu Altus", Type: "field",
		KillFlag: 2049450800,
		State:    []uint32{2049450800},
		Extra:    []uint32{530930},
	},

	// Scaduview
	2052480800: {
		Name: "Fallingstar Beast", Region: "Scaduview", Type: "field",
		KillFlag: 2052480800,
		State:    []uint32{2052480800},
		Extra:    []uint32{530960},
	},
	2050470800: {
		Name: "Tree Sentinel (Ambush)", Region: "Scaduview", Type: "field",
		KillFlag: 2050470800,
		State:    []uint32{2050470800},
		Extra:    []uint32{530935},
	},
	2050480860: {
		Name: "Tree Sentinel (Torch)", Region: "Scaduview", Type: "field",
		KillFlag: 2050480860,
		State:    []uint32{2050480860},
		Extra:    []uint32{530950},
	},

	// Siofra River
	12020830: {
		Name: "Dragonkin Soldier", Region: "Siofra River", Type: "field",
		KillFlag: 12020830,
		State:    []uint32{12020830},
		Extra:    []uint32{530620},
	},

	// Stormhill
	1042380850: {
		Name: "Bell Bearing Hunter", Region: "Stormhill", Type: "field",
		KillFlag: 1042380850,
		State:    []uint32{1042380850},
		Extra:    []uint32{1042387410},
	},
	1042370800: {
		Name: "Crucible Knight", Region: "Stormhill", Type: "field",
		KillFlag: 1042370800,
		State:    []uint32{1042370800},
		Extra:    []uint32{530120},
	},
	1042380800: {
		Name: "Deathbird", Region: "Stormhill", Type: "field",
		KillFlag: 1042380800,
		State:    []uint32{1042380800},
		Extra:    []uint32{1042387400},
	},

	// Weeping Peninsula
	1042330800: {
		Name: "Ancient Hero of Zamor", Region: "Weeping Peninsula", Type: "field",
		KillFlag: 1042330800,
		State:    []uint32{1042330800},
		Extra:    []uint32{1042337100},
	},
	1044320800: {
		Name: "Deathbird", Region: "Weeping Peninsula", Type: "field",
		KillFlag: 1044320800,
		State:    []uint32{1044320800},
		Extra:    []uint32{1044327400},
	},
	1043330800: {
		Name: "Erdtree Avatar", Region: "Weeping Peninsula", Type: "field",
		KillFlag: 1043330800,
		State:    []uint32{1043330800},
		Extra:    []uint32{65080, 65090},
	},
	1044320850: {
		Name: "Night's Cavalry", Region: "Weeping Peninsula", Type: "field",
		KillFlag: 1044320850,
		State:    []uint32{1044320850},
		Extra:    []uint32{65800, 65888, 1044327410},
	},
}

// bossIDByFlag resolves every State flag that belongs to exactly one boss.
var bossIDByFlag = func() map[uint32]uint32 {
	m := make(map[uint32]uint32, len(Bosses)*3)
	for id, b := range Bosses {
		for _, f := range b.State {
			m[f] = id
		}
	}
	return m
}()

// LookupBoss finds a boss by its ID or by any of its State flags.
func LookupBoss(flag uint32) (uint32, BossData, bool) {
	id, ok := bossIDByFlag[flag]
	if !ok {
		return 0, BossData{}, false
	}
	return id, Bosses[id], true
}

// Shardbearer flags 171-177 are set by the kill of each Great Rune holder. The
// game keeps their number in 181-187: flag 180+n is on when at least n are dead.
const (
	ShardbearerFirstFlag     uint32 = 171
	ShardbearerLastFlag      uint32 = 177
	ShardbearerCountBaseFlag uint32 = 180
)
