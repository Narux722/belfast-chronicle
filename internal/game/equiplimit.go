package game

// The gear one may own only so many of: equip_data_limit
// caps an equipment group (J-class Crown 3660 and Angel's Feather 91260: 2
// each), counting the depot and what ships wear (CheckEquipLimit, m02.lua:
// EquipmentProxy and BayProxy:GetEquipCountInShips). What a reward brings
// over the cap turns into its restore_id's drop_data_restore resource
// (800 Core Data each), as the mail's warning shows
// (MailReDropWindow.GetRestoreNumByTargetId).


type equipLimit struct {
	max          uint32
	restoreItem  uint32 // drop_data_restore resource_type: an item
	restoreCount uint32 // its resource_num, a copy
}

