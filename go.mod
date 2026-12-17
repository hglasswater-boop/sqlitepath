module github.com/hglasswater-boop/sqlitepath

// The URI rules here were read from SQLite's own behaviour and confirmed by direct measurement on both
// kinds of host (evidence/ carries those records). Nothing about a Go upgrade changes them, but this
// names the toolchain the package was verified with - the same one github_backup-go builds with - so
// that "green here" and "green there" mean the same build.
go 1.27.4
