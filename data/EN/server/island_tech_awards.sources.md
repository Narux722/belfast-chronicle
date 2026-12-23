# island_tech_awards.json sources

What each Island Technology gives when its research is collected: `{"<technology>": [[type, id, count], ...]}`,
type 43 an ability (island_ability_template) and type 44 a character's permit. The client only gets it in the
reply's drop_list (IslandGetDelegationAwardCommand), so no table of it lists it. Each row is deduced from the
tables of the client, by what the technology says and by who asks for the ability:

- a recipe or a crop, by its name, which is the same in the EN, CN, JP, KR and TW tables, and by the technology the
  item itself names (island_item_data_template tech_id): 64 products and 20 seeds agree. Two rows of that table are
  old and are not followed: Apple Pie names Strawberry Milkshake and Apple Juice the lemons;
- a permit, by the character the technology names; the seven are the only permits whose item sends to Island Tech;
- a slot, a field, an animal or a site, by the place the technology names and the ids left locked there;
- the rest, by the kind of ability (IslandAblityAgency.TYPE_*) the client reads for it.

Every ability something asks for ends up with one source and only one, and TestEngine_Island_AbilitySources keeps it
so. The tree (names and levels) and the amounts were checked against BWIKI's page of the island (岛屿计划) and
WIKIRU's (離島経営): the 203 technologies are there, at the same level. Seen in recordings of the official game: a
permit in the reply (120008), the second transport job slot with the third still to research (610101), the time cut
by the efficiency (610401, 610402), the second lumber post locked (630101), arts & crafts open with the machinery and
the electronics still covered (660001), four requests at once (110103) and 5, 12, 14 and 15 a day at levels 7, 39, 42
and later (110301 to 110310). BWIKI's log has the café's second post open without its technology by mistake until
2025-10-16 (620101), and the Corn Cup's technology taken out on 2025-10-09, as it comes with the eatery (530001).

Deduced, with no page that says it: which fields and which animals come with each technology of a series (the pages
give how many), taken in the order of their ids; and the order of the abilities of a series that are all alike.

| Technology | Name | Gives | Why |
| --- | --- | --- | --- |
| 100001 | Island Authority Permit | nothing | nothing of its own: the story task that asks for it (10001141) gives Saratoga's permit |
| 100002 | Unlock: Island Map | 6 (system 5) | the button of the map (island_main_btns) |
| 100003 | Unlock: Business Events | nothing | nothing in a drop: the day has a business event once it is researched (restaurantsUpdate). No client table or script reads an ability for it |
| 100004 | Integrated Management Hub | 37001 (system 1) | the button of the integrated management (island_main_btns) |
| 100301 | Warehouse Capacity+ I | 601 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100302 | Warehouse Capacity+ II | 602 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100303 | Warehouse Capacity+ III | 603 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100304 | Warehouse Capacity+ IV | 604 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100305 | Warehouse Capacity+ V | 605 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100306 | Warehouse Capacity+ VI | 606 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100307 | Warehouse Capacity+ VII | 607 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100308 | Warehouse Capacity+ VIII | 608 (warehouse 15) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100309 | Warehouse Capacity+ IX | 609 (warehouse 100) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 100310 | Warehouse Capacity+ X | 610 (warehouse 100) | the ten warehouse abilities, in order: +15 each and +100 the last two (WIKIRU: 100 each for IX and X, 360 in all) |
| 110001 | Unlock: Urgent Requests | 19 (request slot 201) | the urgent request slot |
| 110002 | Unlock: Request Rating | 31001 (system 1) | the request rating |
| 110101 | Simultaneous Request Accepting Limit+ I | 13 (request slot 102) | the next common request slot (BWIKI: 1 at first, 4 at most) |
| 110102 | Simultaneous Request Accepting Limit+ II | 14 (request slot 103) | the next common request slot (BWIKI: 1 at first, 4 at most) |
| 110103 | Simultaneous Request Accepting Limit+ III | 15 (request slot 104) | the next common request slot (BWIKI: 1 at first, 4 at most) |
| 110301 | Island Request Limit+ I | 20001 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110302 | Island Request Limit+ II | 20002 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110303 | Island Request Limit+ III | 20003 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110304 | Island Request Limit+ IV | 20004 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110305 | Island Request Limit+ V | 20005 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110306 | Island Request Limit+ VI | 20006 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110307 | Island Request Limit+ VII | 20007 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110308 | Island Request Limit+ VIII | 20008 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110309 | Island Request Limit+ IX | 20009 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 110310 | Island Request Limit+ X | 20010 (daily requests 1) | the ten daily request abilities, one more each (BWIKI: 5 at first, 15 at most) |
| 120001 | Additional Permit | permit 10517 | the permit of New Jersey, whom the technology names |
| 120003 | Additional Permit | permit 70104 | the permit of Tashkent, whom the technology names |
| 120004 | Additional Permit | permit 50204 | the permit of Ying Swei, whom the technology names |
| 120005 | Additional Permit | permit 50205 | the permit of Chao Ho, whom the technology names |
| 120006 | Additional Permit | permit 20403 | the permit of Hood, whom the technology names |
| 120007 | Additional Permit | permit 40303 | the permit of Prinz Eugen, whom the technology names |
| 120008 | Additional Permit | permit 30311 | the permit of Takao, whom the technology names |
| 130301 | Daily Supplies Amount+ I | 21001 (supplies 1) | one more supply of others a day (BWIKI: 3 at first, 5 at most) |
| 130302 | Daily Supplies Amount+ II | 21002 (supplies 1) | one more supply of others a day (BWIKI: 3 at first, 5 at most) |
| 140101 | Research Slots+ | 99025 (slot 70202) | the site's only slot that isn't there from the start |
| 210101 | Unlock: Logging Slot | 99021 (slot 9021) | the four logging slots, one each (BWIKI) |
| 210102 | Logging Slot+ I | 99022 (slot 9022) | the four logging slots, one each (BWIKI) |
| 210103 | Logging Slot+ II | 99023 (slot 9023) | the four logging slots, one each (BWIKI) |
| 210104 | Logging Slot+ III | 99024 (slot 9024) | the four logging slots, one each (BWIKI) |
| 210201 | Workable Wood Harvesting Techniques | 3402002 (recipe 402002) | Workable Wood: the technology names it |
| 210202 | Premium Wood Harvesting Techniques | 3402003 (recipe 402003) | Premium Wood: the technology names it |
| 210203 | Elegant Wood Harvesting Techniques | 3402004 (recipe 402004) | Elegant Wood: the technology names it |
| 210401 | Manual Logging Resource Recovery+ | 22001 (recovery 64800) | the woods' second recovery, at 18:00 (BWIKI) |
| 210501 | Manual Logging Efficiency+ I | 19003 (tool 10012) | the woods' second tool (island_production_place tool_list; BWIKI: silver) |
| 210502 | Manual Logging Efficiency+ II | 19004 (tool 10013) | the woods' third tool (island_production_place tool_list; BWIKI: gold) |
| 210601 | Logging Slot Efficiency+ | 26001 (efficiency 5) | the logging efficiency, +5% (BWIKI) |
| 220101 | Unlock: Mining Slot | 99011 (slot 9011) | the four mining slots, one each (BWIKI) |
| 220102 | Mining Slot+ I | 99012 (slot 9012) | the four mining slots, one each (BWIKI) |
| 220103 | Mining Slot+ II | 99013 (slot 9013) | the four mining slots, one each (BWIKI) |
| 220104 | Mining Slot+ III | 99014 (slot 9014) | the four mining slots, one each (BWIKI) |
| 220201 | Bauxite Mining Techniques | 3401004 (recipe 401004) | Bauxite Ore: the technology names it |
| 220202 | Iron Ore Exploration Techniques | 3401005 (recipe 401005) | Iron Ore: the technology names it |
| 220203 | Sulfur Deposit Exploration Techniques | 3401006 (recipe 401006) | Sulfur: the technology names it |
| 220204 | Silver Ore Exploration Techniques | 3401007 (recipe 401007) | Silver Ore: the technology names it |
| 220401 | Manual Mining Resource Recovery+ | 23001 (recovery 64800) | the mine's second recovery, at 18:00 (BWIKI) |
| 220501 | Manual Mining Efficiency+ I | 19001 (tool 10010) | the mine's second tool (island_production_place tool_list; BWIKI: silver) |
| 220502 | Manual Mining Efficiency+ II | 19002 (tool 10011) | the mine's third tool (island_production_place tool_list; BWIKI: gold) |
| 220601 | Mining Slot Efficiency+ | 27001 (efficiency 5) | the mining efficiency, +5% (BWIKI) |
| 310001 | Manual Sowing Range+ | 34 (system 17) | the 3 by 3 sowing (IslandAblityAgency.IsUnlockAreaPlant; BWIKI) |
| 310101 | Unlock: Farm Slot | 99001 (slot 9001) | the four management slots, one each (BWIKI) |
| 310102 | Farm Slot+ I | 99002 (slot 9002) | the four management slots, one each (BWIKI) |
| 310103 | Farm Slot+ II | 99003 (slot 9003) | the four management slots, one each (BWIKI) |
| 310104 | Farm Slot+ III | 99004 (slot 9004) | the four management slots, one each (BWIKI) |
| 310201 | Grass Cultivation Techniques | 3101003 (recipe 101003) | Grass: the technology says where its seeds are sold, and the shop asks for this ability to sell "Grass Seeds" |
| 310202 | Upland Rice Cultivation Techniques | 3101005 (recipe 101005) | Rice: the technology says where its seeds are sold, and the shop asks for this ability to sell "Upland Rice Seeds" |
| 310301 | Morningdew Farm Expansion I | 91010 (slot 1010); 91011 (slot 1011); 91012 (slot 1012) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310302 | Morningdew Farm Expansion II | 91013 (slot 1013); 91014 (slot 1014); 91015 (slot 1015) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310303 | Morningdew Farm Expansion III | 91016 (slot 1016); 91017 (slot 1017); 91018 (slot 1018) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310304 | Morningdew Farm Expansion IV | 91019 (slot 1019); 91020 (slot 1020); 91021 (slot 1021) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310305 | Morningdew Farm Expansion V | 91022 (slot 1022); 91023 (slot 1023); 91024 (slot 1024) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310306 | Morningdew Farm Expansion VI | 91025 (slot 1025); 91026 (slot 1026); 91027 (slot 1027) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310307 | Morningdew Farm Expansion VII | 91028 (slot 1028); 91029 (slot 1029); 91030 (slot 1030) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310308 | Morningdew Farm Expansion VIII | 91031 (slot 1031); 91032 (slot 1032); 91033 (slot 1033) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 310309 | Morningdew Farm Expansion IX | 91034 (slot 1034); 91035 (slot 1035); 91036 (slot 1036) | fields 10 to 36, three a technology (BWIKI: 9 at first, 3 more each, 36 in all), in the order of their ids |
| 320101 | Unlock: Nursery Slot | 99111 (slot 9111) | the two management slots, one each (BWIKI) |
| 320102 | Nursery Slot+ | 99112 (slot 9112) | the two management slots, one each (BWIKI) |
| 320201 | Strawberry Cultivation Techniques | 3502002 (recipe 502002) | Strawberries: the technology says where its seeds are sold, and the shop asks for this ability to sell "Strawberry Seeds" |
| 320202 | Cotton Cultivation Techniques | 3502003 (recipe 502003) | Cotton: the technology says where its seeds are sold, and the shop asks for this ability to sell "Cotton Seeds" |
| 320203 | Tea Tree Cultivation Techniques | 3502004 (recipe 502004) | Tea Leaves: the technology says where its seeds are sold, and the shop asks for this ability to sell "Tea Tree Seeds" |
| 320204 | Carrot Cultivation Techniques | 3502006 (recipe 502006) | Carrot: the technology says where its seeds are sold, and the shop asks for this ability to sell "Carrot Seeds" |
| 320205 | Lavender Cultivation Techniques | 3502005 (recipe 502005) | Lavender: the technology says where its seeds are sold, and the shop asks for this ability to sell "Lavender Seeds" |
| 320206 | Onion Cultivation Techniques | 3502007 (recipe 502007) | Onion: the technology says where its seeds are sold, and the shop asks for this ability to sell "Onion Seeds" |
| 320301 | Newsprout Nursery Expansion I | 91203 (slot 1203) | fields 3 to 6, one a technology (BWIKI: one more each, 6 in all), in the order of their ids |
| 320302 | Newsprout Nursery Expansion II | 91204 (slot 1204) | fields 3 to 6, one a technology (BWIKI: one more each, 6 in all), in the order of their ids |
| 320303 | Newsprout Nursery Expansion III | 91205 (slot 1205) | fields 3 to 6, one a technology (BWIKI: one more each, 6 in all), in the order of their ids |
| 320304 | Newsprout Nursery Expansion IV | 91206 (slot 1206) | fields 3 to 6, one a technology (BWIKI: one more each, 6 in all), in the order of their ids |
| 330101 | Unlock: Orchard Slot | 99101 (slot 9101) | the four management slots, one each (BWIKI) |
| 330102 | Orchard Slot+ I | 99102 (slot 9102) | the four management slots, one each (BWIKI) |
| 330103 | Orchard Slot+ II | 99103 (slot 9103) | the four management slots, one each (BWIKI) |
| 330104 | Orchard Slot+ III | 99104 (slot 9104) | the four management slots, one each (BWIKI) |
| 330201 | Rubber Tree Cultivation Techniques | 3501007 (recipe 501007) | Rubber: the technology says where its seeds are sold, and the shop asks for this ability to sell "Rubber Tree Seeds" |
| 330301 | Sweetscent Orchard Expansion I | 91105 (slot 1105); 91106 (slot 1106); 91107 (slot 1107); 91108 (slot 1108) | fields 5 to 16, four a technology (BWIKI: 4 at first, 4 more each, 16 in all), in the order of their ids |
| 330302 | Sweetscent Orchard Expansion II | 91109 (slot 1109); 91110 (slot 1110); 91111 (slot 1111); 91112 (slot 1112) | fields 5 to 16, four a technology (BWIKI: 4 at first, 4 more each, 16 in all), in the order of their ids |
| 330303 | Sweetscent Orchard Expansion III | 91113 (slot 1113); 91114 (slot 1114); 91115 (slot 1115); 91116 (slot 1116) | fields 5 to 16, four a technology (BWIKI: 4 at first, 4 more each, 16 in all), in the order of their ids |
| 400001 | Ranch Product Range+ | 24001 (second product 101013); 24002 (second product 101016) | the second product of the chickens and the cows, the only ones |
| 410301 | More Chickens! I | 15013 (animal 13); 15014 (animal 14) | two of the ten locked animals each: together they add one time the feed and the eggs of a ranch without technologies (BWIKI) |
| 410302 | More Chickens! II | 15015 (animal 15); 15016 (animal 16) | two of the ten locked animals each: together they add one time the feed and the eggs of a ranch without technologies (BWIKI) |
| 410303 | More Chickens! III | 15017 (animal 17); 15018 (animal 18) | two of the ten locked animals each: together they add one time the feed and the eggs of a ranch without technologies (BWIKI) |
| 410304 | More Chickens! IV | 15019 (animal 19); 15020 (animal 20) | two of the ten locked animals each: together they add one time the feed and the eggs of a ranch without technologies (BWIKI) |
| 410305 | More Chickens! V | 15021 (animal 21); 15022 (animal 22) | two of the ten locked animals each: together they add one time the feed and the eggs of a ranch without technologies (BWIKI) |
| 420301 | Oinky Oinky Pig Raising | 99033 (slot 9033) | the animal's own ranch slot |
| 420302 | More Pigs! I | 15023 (animal 33); 15024 (animal 34) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 420303 | More Pigs! II | 15025 (animal 35); 15026 (animal 36) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 420304 | More Pigs! III | 15027 (animal 37); 15028 (animal 38) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 430301 | Moo Moo Cow Raising | 99032 (slot 9032) | the animal's own ranch slot |
| 430302 | More Cows! I | 15003 (animal 3); 15004 (animal 4) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 430303 | More Cows! II | 15005 (animal 5); 15006 (animal 6) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 430304 | More Cows! III | 15007 (animal 7); 15008 (animal 8) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 440301 | Baa Baa Sheep Raising | 99034 (slot 9034) | the animal's own ranch slot |
| 440302 | More Sheep! I | 15033 (animal 43); 15034 (animal 44) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 440303 | More Sheep! II | 15035 (animal 45); 15036 (animal 46) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 440304 | More Sheep! III | 15037 (animal 47); 15038 (animal 48) | two of the six locked animals each: together they add one time the feed of a ranch without technologies (BWIKI) |
| 450301 | Honey Gathering Sites+ I | 32001 (beehive 5) | the nest by the farm (island_wild_gather 5; the technology says Morningdew Farm; BWIKI) |
| 450302 | Honey Gathering Sites+ II | 32002 (beehive 6) | the nest by the loggers (island_wild_gather 6; the technology says Windswept Plains; BWIKI) |
| 460001 | Fishing Rod Upgrade I | 41001 (rod 2) | the rod |
| 460002 | Fishing Rod Upgrade II | 41002 (rod 3) | the rod |
| 460101 | Fish Hatchery Slot+ I | 99212 (slot 9212) | the hatchery's two slots that aren't there from the start, one each |
| 460102 | Fish Hatchery Slot+ II | 99213 (slot 9213) | the hatchery's two slots that aren't there from the start, one each |
| 460201 | Fish & Chips | 3601006 (recipe 601006) | Fish & Chips: the recipe of its name |
| 460202 | Steamed Fish with Onions | 3601007 (recipe 601007) | Steamed Fish with Onions: the recipe of its name |
| 460203 | Lemon Shrimp | 3604007 (recipe 604007) | Lemon Shrimp: the recipe of its name |
| 460204 | Crayfish Stir-Fry | 3604008 (recipe 604008) | Crayfish Stir-Fry: the recipe of its name |
| 460205 | Paella | 3603007 (recipe 603007) | Paella: the recipe of its name |
| 460206 | Buddha's Temptation | 3601008 (recipe 601008) | Buddha's Temptation: the recipe of its name |
| 460301 | Fish Cultivation Efficiency+ I | 42001 (efficiency 5) | the hatchery efficiency, +5% each |
| 460302 | Fish Cultivation Efficiency+ II | 42002 (efficiency 5) | the hatchery efficiency, +5% each |
| 500001 | Unlock: Dish Arrangement | 29001 (system 1) | the button of the combo guide (island_main_btns) |
| 500211 | Coffee Tree Cultivation Techniques | 3101004 (recipe 101004) | Coffee Beans: the technology says where its seeds are sold, and the shop asks for this ability to sell "Coffee Tree Seeds" |
| 500212 | Corn Cultivation Techniques | 3101002 (recipe 101002) | Corn: the technology says where its seeds are sold, and the shop asks for this ability to sell "Corn Seeds" |
| 500213 | Soy Bean Cultivation Techniques | 3101007 (recipe 101008) | Soy Beans: the technology says where its seeds are sold, and the shop asks for this ability to sell "Soy Bean Seeds" |
| 500214 | Potato Cultivation Techniques | 3101008 (recipe 101007) | Potato: the technology says where its seeds are sold, and the shop asks for this ability to sell "Potato Seeds" |
| 500215 | Napa Cabbage Cultivation Techniques | 3101006 (recipe 101006) | Napa Cabbage: the technology says where its seeds are sold, and the shop asks for this ability to sell "Napa Cabbage Seeds" |
| 500231 | Apple Tree Cultivation Techniques | 3501001 (recipe 501001) | Apple: the technology says where its seeds are sold, and the shop asks for this ability to sell "Apple Tree Seeds" |
| 500232 | Citrus Tree Cultivation Techniques | 3501002 (recipe 501002) | Citrus Fruit: the technology says where its seeds are sold, and the shop asks for this ability to sell "Citrus Fruit Tree Seeds" |
| 500233 | Banana Tree Cultivation Techniques | 3501003 (recipe 501003) | Banana: the technology says where its seeds are sold, and the shop asks for this ability to sell "Banana Tree Seed" |
| 500234 | Mango Tree Cultivation Techniques | 3501004 (recipe 501004) | Mango: the technology says where its seeds are sold, and the shop asks for this ability to sell "Mango Tree Seeds" |
| 500235 | Lemon Tree Cultivation Techniques | 3501005 (recipe 501005) | Lemon: the technology says where its seeds are sold, and the shop asks for this ability to sell "Lemon Tree Seed" |
| 500236 | Avocado Tree Cultivation Techniques | 3501006 (recipe 501006) | Avocado: the technology says where its seeds are sold, and the shop asks for this ability to sell "Avocado Tree Seeds" |
| 510101 | Golden Koi Restaurant Slot+ | 99062 (slot 9062) | the site's only slot that isn't there from the start |
| 510201 | Tofu with Minced Meat | 3601002 (recipe 601002) | Tofu with Minced Meat: the recipe of its name |
| 510202 | Omurice | 3601003 (recipe 601003) | Omurice: the recipe of its name |
| 510203 | Cabbage and Tofu Soup | 3601004 (recipe 601004) | Cabbage and Tofu Soup: the recipe of its name |
| 510204 | Vegetable Salad | 3601005 (recipe 601005) | Vegetable Salad: the recipe of its name |
| 520001 | Unlock: Polar Bear Teahouse | 2009 (site 602); 17004 (restaurant 602) | the site and its management: the island plan asks for this site to list its tasks, and neither is unlocked by the story with a notice |
| 520101 | Polar Bear Teahouse Slot+ | 99072 (slot 9072) | the site's only slot that isn't there from the start |
| 520201 | Banana and Mango Juice | 3602002 (recipe 602002) | Banana and Mango Juice: the recipe of its name |
| 520202 | Honey and Lemon Water | 3602003 (recipe 602003) | Honey and Lemon Water: the recipe of its name |
| 520203 | Strawberry Honey Frappé | 3602006 (recipe 602006) | Strawberry Honey Frappé: the recipe of its name |
| 520204 | Lavender Tea | 3602005 (recipe 602005) | Lavender Tea: the recipe of its name |
| 520205 | Strawberry Lemon Drink | 3602004 (recipe 602004) | Strawberry Lemon Drink: the recipe of its name |
| 530001 | Unlock: Manjuu Eatery | 2010 (site 603); 17005 (restaurant 603) | the site and its management: the island plan asks for this site to list its tasks, and neither is unlocked by the story with a notice |
| 530101 | Manjuu Eatery Slot+ | 99082 (slot 9082) | the site's only slot that isn't there from the start |
| 530202 | Sticky Rice with Mango | 3603004 (recipe 603004) | Sticky Rice with Mango: the recipe of its name |
| 530203 | Banana Crêpe | 3603005 (recipe 603005) | Banana Crêpe: the recipe of its name |
| 530204 | Strawberry Charlotte | 3603006 (recipe 603006) | Strawberry Charlotte: the recipe of its name |
| 530205 | Apple Pie | 3603002 (recipe 603002) | Apple Pie: the recipe of its name |
| 530206 | Orange Pie | 3603003 (recipe 603003) | Orange Pie: the recipe of its name |
| 540001 | Unlock: Fin-'n'-Feather Grill | 2011 (site 604); 17006 (restaurant 604) | the site and its management: the island plan asks for this site to list its tasks, and neither is unlocked by the story with a notice |
| 540101 | Fin-'n'-Feather Grill Slot+ | 99092 (slot 9092) | the site's only slot that isn't there from the start |
| 540201 | Chicken and Potato Hors d'Oeuvre | 3604002 (recipe 604002) | Chicken and Potato Hors d'Oeuvre: the recipe of its name |
| 540202 | Stir-Fried Chicken | 3604004 (recipe 604004) | Stir-Fried Chicken: the recipe of its name |
| 540204 | Rolled Carrot Omelette | 3604005 (recipe 604005) | Rolled Carrot Omelette: the recipe of its name |
| 540205 | Steak Bowl | 3604006 (recipe 604006) | Steak Bowl: the recipe of its name |
| 550201 | Cheese | 3901003 (recipe 901003) | Cheese: the recipe of its name |
| 550202 | Latte | 3901004 (recipe 901004) | Latte: the recipe of its name |
| 550203 | Citrus Coffee | 3901005 (recipe 901005) | Citrus Coffee: the recipe of its name |
| 550204 | Strawberry Milkshake | 3901006 (recipe 901006) | Strawberry Milkshake: the recipe of its name |
| 610101 | Transport Job Limit+ I | 23 (request slot 302) | the next transport job slot |
| 610102 | Transport Job Limit+ II | 24 (request slot 303) | the next transport job slot |
| 610401 | Transport Efficiency+ I | 25001 (transport time 5) | the three abilities of type 25, 5 each: the only ones of the transport jobs left. The time is the one a picture of the official game shows (shipLoadTime) |
| 610402 | Transport Efficiency+ II | 25002 (transport time 5) | the three abilities of type 25, 5 each: the only ones of the transport jobs left. The time is the one a picture of the official game shows (shipLoadTime) |
| 610403 | Transport Efficiency+ III | 25003 (transport time 5) | the three abilities of type 25, 5 each: the only ones of the transport jobs left. The time is the one a picture of the official game shows (shipLoadTime) |
| 620101 | Café Manjuu Slot+ | 99042 (slot 9042) | the site's only slot that isn't there from the start |
| 630101 | Lumber Processing Slot+ | 99202 (slot 9202) | the site's only slot that isn't there from the start |
| 630201 | Notebook | 3701015 (recipe 701015) | Notebook: the recipe of its name |
| 630202 | Chair and Desk | 3701016 (recipe 701016) | Chair and Desk: the recipe of its name |
| 630203 | Choice Wooden Barrel | 3701017 (recipe 701017) | Choice Wooden Barrel: the recipe of its name |
| 630204 | Filing Cabinet | 3701018 (recipe 701018) | Filing Cabinet: the recipe of its name |
| 630205 | Ornamental Painting | 3701023 (recipe 701023) | Ornamental Painting: the recipe of its name |
| 640001 | Unlock: Manufactured Items | 2013 (site 704) | the site |
| 640101 | Industrial Production Slot+ | 99204 (slot 9204) | the site's only slot that isn't there from the start |
| 640201 | Nails | 3701010 (recipe 701010) | Nails: the recipe of its name |
| 640202 | Cable | 3701009 (recipe 701009) | Cable: the recipe of its name |
| 640203 | Chemicals | 3701011 (recipe 701011) | Chemicals: the recipe of its name |
| 640204 | Gunpowder | 3701012 (recipe 701012) | Gunpowder: the recipe of its name |
| 640205 | Utensils | 3701013 (recipe 701013) | Utensils: the recipe of its name |
| 650001 | Unlock: Electronic Items | 2014 (site 705) | the site |
| 650101 | Electronics Production Slot+ | 99206 (slot 9206) | the site's only slot that isn't there from the start |
| 650201 | Clock | 3701020 (recipe 701020) | Clock: the recipe of its name |
| 650202 | Battery | 3701021 (recipe 701021) | Battery: the recipe of its name |
| 650203 | Water Filter | 3701022 (recipe 701022) | Water Filter: the recipe of its name |
| 660001 | Unlock: Arts & Crafts Items | 2015 (site 706) | the site |
| 660101 | Arts & Crafts Slot+ | 99208 (slot 9208) | the site's only slot that isn't there from the start |
| 660201 | Leather | 3701002 (recipe 701002) | Leather: the recipe of its name |
| 660202 | Rope | 3701003 (recipe 701003) | Rope: the recipe of its name |
| 660203 | Gloves | 3701004 (recipe 701004) | Gloves: the recipe of its name |
| 660204 | Aroma Sachet | 3701005 (recipe 701005) | Aroma Sachet: the recipe of its name |
| 660205 | Shoes | 3701006 (recipe 701006) | Shoes: the recipe of its name |
| 660206 | Wound Dressings | 3701007 (recipe 701007) | Wound Dressings: the recipe of its name |
