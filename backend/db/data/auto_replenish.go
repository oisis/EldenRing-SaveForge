package data

// AutoReplenishDefaultByItemID lists the items the game can refill from the chest
// and whether the switch starts on. The values are autoReplenishType in
// EquipParamGoods and EquipParamWeapon of regulation 1.17 (1 = starts off, 2 =
// starts on, 0 = no switch, not listed); they match the lists in native PC and PS4
// saves.
var AutoReplenishDefaultByItemID = map[uint32]bool{
	0x02FAF080: true,  // Arrow
	0x02FB1790: true,  // Fire Arrow
	0x02FB3EA0: true,  // Serpent Arrow
	0x02FB65B0: true,  // Bone Arrow (Fletched)
	0x02FB8CC0: true,  // St. Trina's Arrow
	0x02FBDAE0: true,  // Shattershard Arrow (Fletched)
	0x02FC2900: true,  // Rainbow Stone Arrow (Fletched)
	0x02FC5010: true,  // Golden Arrow
	0x02FC7720: true,  // Dwelling Arrow
	0x02FC9E30: true,  // Bone Arrow
	0x02FCEC50: true,  // Firebone Arrow (Fletched)
	0x02FD1360: true,  // Firebone Arrow
	0x02FD3A70: true,  // Poisonbone Arrow (Fletched)
	0x02FD6180: true,  // Poisonbone Arrow
	0x02FD8890: true,  // Sleepbone Arrow (Fletched)
	0x02FDAFA0: true,  // Sleepbone Arrow
	0x02FDD6B0: true,  // Stormwing Bone Arrow
	0x02FDFDC0: true,  // Lightningbone Arrow (Fletched)
	0x02FE24D0: true,  // Lightningbone Arrow
	0x02FE4BE0: true,  // Rainbow Stone Arrow
	0x02FE72F0: true,  // Shattershard Arrow
	0x02FE9A00: true,  // Spiritflame Arrow
	0x02FEE820: true,  // Magicbone Arrow (Fletched)
	0x02FF0F30: true,  // Magicbone Arrow
	0x02FF3640: true,  // Haligbone Arrow (Fletched)
	0x02FF5D50: true,  // Haligbone Arrow
	0x02FF8460: true,  // Bloodbone Arrow (Fletched)
	0x02FFAB70: true,  // Bloodbone Arrow
	0x02FFD280: true,  // Coldbone Arrow (Fletched)
	0x02FFF990: true,  // Coldbone Arrow
	0x030020A0: true,  // Rotbone Arrow (Fletched)
	0x030047B0: true,  // Rotbone Arrow
	0x03032DE0: true,  // Piquebone Arrow (Fletched)
	0x030354F0: true,  // Piquebone Arrow
	0x030A32C0: true,  // Great Arrow
	0x030A59D0: true,  // Golem's Great Arrow
	0x030A80E0: true,  // Golden Great Arrow
	0x030AA7F0: true,  // Golem's Magic Arrow
	0x030ACF00: true,  // Radahn's Spear
	0x030AF610: true,  // Bone Great Arrow (Fletched)
	0x030B1D20: true,  // Bone Great Arrow
	0x0311D3E0: true,  // Igon's Harpoon
	0x03197500: true,  // Bolt
	0x03199C10: true,  // Lightning Bolt
	0x0319C320: true,  // Perfumer's Bolt
	0x0319EA30: true,  // Black-Key Bolt
	0x031A1140: true,  // Burred Bolt
	0x031A3850: true,  // Meteor Bolt
	0x031A5F60: true,  // Explosive Bolt
	0x031A8670: true,  // Golden Bolt
	0x031AAD80: true,  // Lordsworn's Bolt
	0x031AD490: true,  // Bone Bolt
	0x031AFBA0: true,  // Firebone Bolt
	0x031B22B0: true,  // Lightningbone Bolt
	0x031B49C0: true,  // Magicbone Bolt
	0x031B70D0: true,  // Haligbone Bolt
	0x031B97E0: true,  // Poisonbone Bolt
	0x031BBEF0: true,  // Bloodbone Bolt
	0x031BE600: true,  // Coldbone Bolt
	0x031C0D10: true,  // Rotbone Bolt
	0x031C3420: true,  // Sleepbone Bolt
	0x031C5B30: true,  // Flaming Bolt
	0x03216440: true,  // Piquebone Bolt
	0x0328B740: true,  // Ballista Bolt
	0x0328DE50: true,  // Lightning Greatbolt
	0x03290560: true,  // Explosive Greatbolt
	0x03292C70: true,  // Bone Ballista Bolt
	0x03305860: true,  // Rabbath's Greatbolt
	0x400000BE: true,  // Rune Arc
	0x4000012C: true,  // Fire Pot
	0x4000012D: true,  // Redmane Fire Pot
	0x4000012E: true,  // Giantsflame Fire Pot
	0x40000140: true,  // Lightning Pot
	0x40000141: true,  // Ancient Dragonbolt Pot
	0x4000014A: true,  // Fetid Pot
	0x40000154: true,  // Swarm Pot
	0x4000015E: true,  // Holy Water Pot
	0x4000015F: true,  // Sacred Order Pot
	0x40000168: true,  // Freezing Pot
	0x40000172: true,  // Poison Pot
	0x4000017C: true,  // Oil Pot
	0x40000186: true,  // Alluring Pot
	0x40000187: true,  // Beastlure Pot
	0x40000190: true,  // Roped Fire Pot
	0x400001A4: true,  // Roped Lightning Pot
	0x400001AE: true,  // Roped Fetid Pot
	0x400001B8: true,  // Roped Poison Pot
	0x400001C2: true,  // Roped Oil Pot
	0x400001CC: true,  // Roped Magic Pot
	0x400001D6: true,  // Roped Fly Pot
	0x400001E0: true,  // Roped Freezing Pot
	0x400001EA: true,  // Roped Volcano Pot
	0x400001FE: true,  // Roped Holy Water Pot
	0x40000258: true,  // Volcano Pot
	0x40000262: true,  // Albinauric Pot
	0x40000276: true,  // Cursed-Blood Pot
	0x40000280: true,  // Sleep Pot
	0x4000028A: true,  // Rancor Pot
	0x40000294: true,  // Magic Pot
	0x40000295: true,  // Academy Magic Pot
	0x4000029E: true,  // Rot Pot
	0x4000032A: true,  // Rowa Raisin
	0x4000032B: true,  // Sweet Raisin
	0x4000032C: true,  // Frozen Raisin
	0x40000334: true,  // Boiled Crab
	0x4000033E: true,  // Boiled Prawn
	0x40000384: true,  // Neutralizing Boluses
	0x4000038E: true,  // Stanching Boluses
	0x40000398: true,  // Thawfrost Boluses
	0x400003A2: true,  // Stimulating Boluses
	0x400003AC: true,  // Preserving Boluses
	0x400003B6: true,  // Rejuvenating Boluses
	0x400003C0: true,  // Clarifying Boluses
	0x4000044C: true,  // Pickled Turtle Neck
	0x40000456: true,  // Immunizing Cured Meat
	0x40000460: true,  // Invigorating Cured Meat
	0x4000046A: true,  // Clarifying Cured Meat
	0x40000474: true,  // Dappled Cured Meat
	0x4000047E: true,  // Spellproof Dried Liver
	0x40000488: true,  // Fireproof Dried Liver
	0x40000492: true,  // Lightningproof Dried Liver
	0x4000049C: true,  // Holyproof Dried Liver
	0x400004A6: true,  // Silver-Pickled Fowl Foot
	0x400004B0: true,  // Gold-Pickled Fowl Foot
	0x400004BA: true,  // Exalted Flesh
	0x400004C4: true,  // Deathsbane Jerky
	0x400004D3: true,  // Raw Meat Dumpling
	0x4000050A: true,  // Starlight Shards
	0x4000051E: true,  // Immunizing White Cured Meat
	0x40000528: true,  // Invigorating White Cured Meat
	0x40000532: true,  // Clarifying White Cured Meat
	0x4000053C: true,  // Dappled White Cured Meat
	0x40000546: true,  // Deathsbane White Jerky
	0x40000578: true,  // Fire Grease
	0x40000582: true,  // Lightning Grease
	0x4000058C: true,  // Magic Grease
	0x40000596: true,  // Holy Grease
	0x400005A0: true,  // Blood Grease
	0x400005AA: true,  // Soporific Grease
	0x400005B4: true,  // Poison Grease
	0x400005BE: true,  // Freezing Grease
	0x400005C8: true,  // Dragonwound Grease
	0x400005D2: true,  // Rot Grease
	0x400005DC: true,  // Drawstring Fire Grease
	0x400005E6: true,  // Drawstring Lightning Grease
	0x400005F0: true,  // Drawstring Magic Grease
	0x400005FA: true,  // Drawstring Holy Grease
	0x40000604: true,  // Drawstring Blood Grease
	0x4000060E: true,  // Drawstring Soporific Grease
	0x40000618: true,  // Drawstring Poison Grease
	0x40000622: true,  // Drawstring Freezing Grease
	0x40000636: true,  // Drawstring Rot Grease
	0x4000069A: true,  // Shield Grease
	0x400006A4: true,  // Throwing Dagger
	0x400006AE: true,  // Bone Dart
	0x400006B8: true,  // Poisonbone Dart
	0x400006C2: true,  // Kukri
	0x400006CC: true,  // Crystal Dart
	0x400006D6: true,  // Fan Daggers
	0x400006E0: true,  // Ruin Fragment
	0x40000726: true,  // Explosive Stone
	0x40000727: true,  // Explosive Stone Clump
	0x40000730: true,  // Poisoned Stone
	0x40000731: true,  // Poisoned Stone Clump
	0x400007E4: true,  // Rainbow Stone
	0x400007EE: true,  // Glowstone
	0x40000802: true,  // Grace Mimic
	0x40000834: true,  // Soft Cotton
	0x40000848: true,  // Soap
	0x40000B54: false, // Golden Rune [1]
	0x40000B55: false, // Golden Rune [2]
	0x40000B56: false, // Golden Rune [3]
	0x40000B57: false, // Golden Rune [4]
	0x40000B58: false, // Golden Rune [5]
	0x40000B59: false, // Golden Rune [6]
	0x40000B5A: false, // Golden Rune [7]
	0x40000B5B: false, // Golden Rune [8]
	0x40000B5C: false, // Golden Rune [9]
	0x40000B5D: false, // Golden Rune [10]
	0x40000B5E: false, // Golden Rune [11]
	0x40000B5F: false, // Golden Rune [12]
	0x40000B60: false, // Golden Rune [13]
	0x40000B61: false, // Numen's Rune
	0x40000B62: false, // Hero's Rune [1]
	0x40000B63: false, // Hero's Rune [2]
	0x40000B64: false, // Hero's Rune [3]
	0x40000B65: false, // Hero's Rune [4]
	0x40000B66: false, // Hero's Rune [5]
	0x40000B67: false, // Lord's Rune
	0x40000BAE: false, // Lands Between Rune
	0x40000BD6: true,  // Cuckoo Glintstone
	0x40000BEA: true,  // Glintstone Scrap
	0x40000BEB: true,  // Large Glintstone Scrap
	0x40000BF4: true,  // Gravity Stone Fan
	0x40000BFE: true,  // Gravity Stone Chunk
	0x40000CE4: true,  // Holy Water Grease
	0x40000CEE: true,  // Warming Stone
	0x40000CEF: true,  // Frenzyflame Stone
	0x40000CF8: true,  // Scriptstone
	0x40000D16: true,  // Bewitching Branch
	0x40000DAC: true,  // Uplifting Aromatic
	0x40000DB6: true,  // Spark Aromatic
	0x40000DC0: true,  // Ironjar Aromatic
	0x40000DDE: true,  // Bloodboil Aromatic
	0x40000DFC: true,  // Poison Spraymist
	0x40000E1A: true,  // Acid Spraymist
	0x40002774: false, // Smithing Stone [1]
	0x40002775: false, // Smithing Stone [2]
	0x40002776: false, // Smithing Stone [3]
	0x40002777: false, // Smithing Stone [4]
	0x40002778: false, // Smithing Stone [5]
	0x40002779: false, // Smithing Stone [6]
	0x4000277A: false, // Smithing Stone [7]
	0x4000277B: false, // Smithing Stone [8]
	0x4000279C: false, // Ancient Dragon Smithing Stone
	0x400027B0: false, // Somber Smithing Stone [1]
	0x400027B1: false, // Somber Smithing Stone [2]
	0x400027B2: false, // Somber Smithing Stone [3]
	0x400027B3: false, // Somber Smithing Stone [4]
	0x400027B4: false, // Somber Smithing Stone [5]
	0x400027B5: false, // Somber Smithing Stone [6]
	0x400027B6: false, // Somber Smithing Stone [7]
	0x400027B7: false, // Somber Smithing Stone [8]
	0x400027B8: false, // Somber Ancient Dragon Smithing Stone
	0x400027D8: false, // Somber Smithing Stone [9]
	0x40002A94: false, // Grave Glovewort [1]
	0x40002A95: false, // Grave Glovewort [2]
	0x40002A96: false, // Grave Glovewort [3]
	0x40002A97: false, // Grave Glovewort [4]
	0x40002A98: false, // Grave Glovewort [5]
	0x40002A99: false, // Grave Glovewort [6]
	0x40002A9A: false, // Grave Glovewort [7]
	0x40002A9B: false, // Grave Glovewort [8]
	0x40002A9C: false, // Grave Glovewort [9]
	0x40002A9D: false, // Great Grave Glovewort
	0x40002A9E: false, // Ghost Glovewort [1]
	0x40002A9F: false, // Ghost Glovewort [2]
	0x40002AA0: false, // Ghost Glovewort [3]
	0x40002AA1: false, // Ghost Glovewort [4]
	0x40002AA2: false, // Ghost Glovewort [5]
	0x40002AA3: false, // Ghost Glovewort [6]
	0x40002AA4: false, // Ghost Glovewort [7]
	0x40002AA5: false, // Ghost Glovewort [8]
	0x40002AA6: false, // Ghost Glovewort [9]
	0x40002AA7: false, // Great Ghost Glovewort
	0x40003A98: true,  // Sliver of Meat
	0x40003AA2: true,  // Beast Liver
	0x40003AAC: true,  // Lump of Flesh
	0x40003AB6: true,  // Beast Blood
	0x40003AC0: true,  // Old Fang
	0x40003ACA: true,  // Budding Horn
	0x40003AD4: true,  // Flight Pinion
	0x40003AE8: true,  // Four-Toed Fowl Foot
	0x40003AF2: true,  // Turtle Neck Meat
	0x40003AFC: true,  // Human Bone Shard
	0x40003B06: true,  // Great Dragonfly Head
	0x40003B10: true,  // Slumbering Egg
	0x40003B1A: true,  // Crab Eggs
	0x40003B24: true,  // Land Octopus Ovary
	0x40003B2E: true,  // Miranda Powder
	0x40003B38: true,  // Strip of White Flesh
	0x40003BEC: true,  // Thin Beast Bones
	0x40003BED: true,  // Hefty Beast Bone
	0x40003C28: true,  // String
	0x40003C32: true,  // Living Jar Shard
	0x40003C3C: true,  // Albinauric Bloodclot
	0x40003C46: true,  // Stormhawk Feather
	0x400050AA: true,  // Poisonbloom
	0x400050AB: true,  // Trina's Lily
	0x400050AC: true,  // Fulgurbloom
	0x400050AD: true,  // Miquella's Lily
	0x400050AE: true,  // Grave Violet
	0x400050B4: true,  // Faded Erdleaf Flower
	0x400050C8: true,  // Erdleaf Flower
	0x400050C9: true,  // Altus Bloom
	0x400050CA: true,  // Fire Blossom
	0x400050CB: true,  // Golden Sunflower
	0x400050CD: true,  // Tarnished Golden Sunflower
	0x400050D2: true,  // Herba
	0x400050D3: true,  // Arteria Leaf
	0x400050E6: true,  // Dewkissed Herba
	0x400050F0: true,  // Rowa Fruit
	0x400050F1: true,  // Golden Rowa
	0x400050F2: true,  // Rimed Rowa
	0x400050F3: true,  // Bloodrose
	0x40005104: true,  // Eye of Yelough
	0x4000510E: true,  // Crystal Bud
	0x4000510F: true,  // Rimed Crystal Bud
	0x40005111: true,  // Sacramental Bud
	0x40005118: true,  // Mushroom
	0x40005119: true,  // Melted Mushroom
	0x40005122: true,  // Toxic Mushroom
	0x40005127: true,  // Root Resin
	0x4000512C: true,  // Cracked Crystal
	0x4000513B: true,  // Sanctuary Stone
	0x40005140: true,  // Nascent Butterfly
	0x40005141: true,  // Aeonian Butterfly
	0x40005142: true,  // Smoldering Butterfly
	0x4000514A: true,  // Silver Firefly
	0x4000514B: true,  // Gold Firefly
	0x4000514C: true,  // Glintstone Firefly
	0x40005154: true,  // Golden Centipede
	0x40005159: true,  // Silver Tear Husk
	0x4000515E: true,  // Gold-Tinged Excrement
	0x4000515F: true,  // Blood-Tainted Excrement
	0x40005168: true,  // Cave Moss
	0x40005169: true,  // Budding Cave Moss
	0x4000516A: true,  // Crystal Cave Moss
	0x4000516D: true,  // Yellow Ember
	0x40005172: true,  // Volcanic Stone
	0x40005174: true,  // Formic Rock
	0x40005177: true,  // Gravel Stone
	0x4000D17E: true,  // ?GoodsName? Holy Water Pot
	0x401E85AC: true,  // Hefty Fire Pot
	0x401E85B6: true,  // Hefty Rock Pot
	0x401E85C0: true,  // Hefty Lightning Pot
	0x401E85CA: true,  // Hefty Fetid Pot
	0x401E85D4: true,  // Hefty Fly Pot
	0x401E85E8: true,  // Hefty Freezing Pot
	0x401E85F2: true,  // Hefty Poison Pot
	0x401E85FC: true,  // Hefty Oil Pot
	0x401E86D8: true,  // Hefty Volcano Pot
	0x401E86EC: true,  // Hefty Frenzied Flame Pot
	0x401E870A: true,  // Hefty Rancor Pot
	0x401E8714: true,  // Hefty Magic Pot
	0x401E871E: true,  // Hefty Rot Pot
	0x401E8728: true,  // Hefty Furnace Pot
	0x401E8732: true,  // Hefty Red Lightning Pot
	0x401E873C: true,  // Red Lightning Pot
	0x401E8746: true,  // Frenzied Flame Pot
	0x401E8764: true,  // Eternal Sleep Pot
	0x401E8778: true,  // Roped Frenzied Flame Pot
	0x401E87A0: true,  // Spirit Raisin
	0x401E8804: true,  // Blessing of Marika
	0x401E880E: true,  // Lulling Branch
	0x401E88CC: true,  // Dragon Communion Flesh
	0x401E88D1: true,  // Dragonscale Flesh
	0x401E88D6: true,  // Fingerprint Nostrum
	0x401E88E0: true,  // Spellproof Pickled Liver
	0x401E88EA: true,  // Fireproof Pickled Liver
	0x401E88F4: true,  // Lightningproof Pickled Liver
	0x401E88FE: true,  // Holyproof Pickled Liver
	0x401E8908: true,  // Opaline Pickled Liver
	0x401E8912: true,  // Well-Pickled Turtle Neck
	0x401E8930: true,  // Scorpion Stew
	0x401E8933: true,  // Gourmet Scorpion Stew
	0x401E893A: true,  // Sacred Bloody Flesh
	0x401E8944: true,  // Silver Horn Tender
	0x401E894E: true,  // Golden Horn Tender
	0x401E89F8: true,  // Messmerfire Grease
	0x401E8A02: true,  // Dragonbolt Grease
	0x401E8A0C: true,  // Royal Magic Grease
	0x401E8A16: true,  // Golden Grease
	0x401E8A2A: true,  // Eternal Sleep Grease
	0x401E8A48: true,  // Dragon Communion Grease
	0x401E8A5C: true,  // Drawstring Messmerfire Grease
	0x401E8A66: true,  // Drawstring Dragonbolt Grease
	0x401E8A70: true,  // Drawstring Royal Magic Grease
	0x401E8A7A: true,  // Drawstring Golden Grease
	0x401E8A8E: true,  // Drawstring Eternal Sleep Grease
	0x401E8AC0: true,  // Festive Grease
	0x401E8B24: true,  // Innard Meat
	0x401E8B2E: true,  // Dragon Communion Harpoon
	0x401E8C50: true,  // Polter Stone
	0x401E9006: false, // Leda's Rune
	0x401E9007: false, // Broken Rune
	0x401E9008: false, // Shadow Realm Rune [1]
	0x401E9009: false, // Shadow Realm Rune [2]
	0x401E900A: false, // Shadow Realm Rune [3]
	0x401E900B: false, // Shadow Realm Rune [4]
	0x401E900C: false, // Shadow Realm Rune [5]
	0x401E900D: false, // Shadow Realm Rune [6]
	0x401E900E: false, // Shadow Realm Rune [7]
	0x401E900F: false, // Rune of an Unsung Hero
	0x401E9010: false, // Marika's Rune
	0x401E9039: true,  // Spritestone
	0x401E90CE: true,  // Call of Tibia
	0x401E90D8: true,  // Surging Frenzied Flame
	0x401E90E2: true,  // Golden Vow
	0x401E90EC: true,  // Fire Coil
	0x401E90F6: true,  // Fire Spritestone
	0x401E9100: true,  // Glinting Nail
	0x401E916E: true,  // Sunwarmth Stone
	0x401E9196: true,  // Charming Branch
	0x401EBF18: true,  // Beast Horn
	0x401EBF22: true,  // Spirit Calculus
	0x401EBF2C: true,  // Pearlescent Scale
	0x401EBF36: true,  // Scorpion Liver
	0x401EBF40: true,  // Fly Mold
	0x401ED2A1: true,  // Rada Fruit
	0x401ED2A2: true,  // Redflesh Mushroom
	0x401ED2A3: true,  // Whiteflesh Mushroom
	0x401ED2A4: true,  // Knot Resin
	0x401ED2A5: true,  // Dewgem
	0x401ED2A6: true,  // Black Pyrefly
	0x401ED2A7: true,  // Glintslab Firefly
	0x401ED2A8: true,  // Yellow Fulgurbloom
	0x401ED2A9: true,  // Shadow Sunflower
	0x401ED2AA: true,  // Toxic Mossling
	0x401ED2AB: true,  // Scarlet Bud
	0x401ED2AC: true,  // Sanguine Amaryllis
	0x401ED2AD: true,  // Frozen Maggot
	0x401ED2AE: true,  // Deep-Purple Lily
	0x401ED2AF: true,  // Nectarblood Burgeon
	0x401ED2B0: true,  // Winter-Lantern Fly
	0x401ED2B1: true,  // Swollen Grape
	0x401ED2B2: true,  // Grave Keeper's Brainpan
	0x401ED2B3: true,  // Horn-Strewn Excrement
	0x401ED2B4: true,  // Gas Stone
	0x401ED2B5: true,  // Ghostflame Bloom
	0x401ED2B6: true,  // Grave Cricket
	0x401ED2B7: true,  // Dragon's Calorbloom
	0x401ED2B8: true,  // Finger Mimic
	0x401ED2B9: true,  // Empyrean-Blood Burgeon
	0x401ED2BA: true,  // Congealed Putrescence
	0x401ED2BB: true,  // Roundrock
	0x401ED2BC: true,  // Spiritgrave Stone
	0x401ED2BD: true,  // Rauh Burrow
	0x401ED2BE: true,  // Ember of Messmer
	0x401ED2BF: true,  // Blessed Bone Shard
	0x401ED2C0: true,  // Red Fulgurbloom
	0x401ED2C1: true,  // Nailstone
	0x401ED2C2: true,  // Sharp Gravel Stone
	0x401ED2C3: true,  // Furnace Visage
}
