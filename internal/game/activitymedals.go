package game

// The event sticker album: the Media Collection's album marks
// a sticker as owned when the player's activityMedalGroupList has it
// (Player:getActivityMedalExist), which the client fills from
// SC_11003.activity_medals ({key: the activity_medal_template id, value: when
// obtained}; Player:updateMedalList) and from a DROP_TYPE_ACTIVITY_MEDAL (33)
// drop (Drop's AddItem case: the medal, at the server time). A sticker comes
// as the virtual item of its medal (activity_medal_template.item, whose
// album_config is {2, medal}: Task.MEDAL_TYPE_ACT) from its task
// (activity_medal_template.task_id); the engine keeps it as that virtual item
// (questmore.go counts them for the 131 tasks).
//
// Here: the login lists the stickers held, and a sticker given shows to the
// client as its medal (type 33), as the album needs it.
//
// Not known: when each sticker was obtained (the engine keeps no date): the
// login sends its own time for every one.


// DROP_TYPE_ACTIVITY_MEDAL (const.lua)
const dropTypeActivityMedal = 33

