package db

// Close folds the write-ahead log into the database file and closes it, so
// the database is left in one file. busy tells that a reader or a writer was
// still at work and part of the log stayed: the database is whole anyway,
// SQLite reads the log back when it is opened.
func (store *Store) Close() (busy bool, err error) {
	var blocked, logFrames, checkpointed int
	if err := store.conn.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&blocked, &logFrames, &checkpointed); err != nil {
		store.conn.Close()
		return false, err
	}
	return blocked != 0, store.conn.Close()
}
