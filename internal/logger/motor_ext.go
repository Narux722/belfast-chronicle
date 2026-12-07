package logger

// Extension points of the logger: what a build adds to it without changing its
// code, each one with the official behavior as its default.

// lineExt also takes every line that is logged, after the console (default:
// nothing more), for instance to keep it in files.
var lineExt = func(scope, message string, level int, fields []Field) {}
