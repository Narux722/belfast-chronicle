package db

import "strings"

// databaseURI names a database file for SQLite with its options. The name is a URI,
// so what one reads apart from the path is escaped: with a # in it, the file opened
// was another, the path up to there.
func databaseURI(path, options string) string {
	return "file:" + strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path) + "?" + options
}
