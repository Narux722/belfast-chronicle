package game

// Activity builds (local): the build screen sends a limited construction's
// builds as an activity operation when the pool belongs to an activity
// (BuildShipMediator.ACT_ON_BUILD → ActivityOperationCommand, CS_11202 cmd 1:
// arg1 the count, arg2 1 to pay with the pool's build tickets), not as
// BuildShipCommand (CS_12002). On result 0 the client takes the gold and
// cubes (or the tickets, data1 of the ticket activity) itself, adds
// SC_11203.build to its queue and adds arg1 to the activity's data1; on
// result 1 it says the event has ended (activity_build_end_tip), which is
// what every such build showed before this.


// isActivityBuild is whether an activity type builds through CS_11202
// (ACTIVITY_TYPE_BUILDSHIP_1 and ACTIVITY_TYPE_NEWSERVER_BUILD, which the
// client handles the same way).
func isActivityBuild(activityType uint32) bool {
	return activityType == activityTypeBuildShip || activityType == activityTypeNewUserBuild
}

