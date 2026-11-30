//go:build !js

package store

// The SQLite driver does not build for js/wasm; a browser build has no database.
import _ "modernc.org/sqlite"
