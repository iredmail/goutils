// Package ctxutils provides Fiber v3 helpers for applications configured with
// UnescapePath enabled. Fiber decodes path parameters once before routing; this
// package validates and normalizes the decoded values without unescaping again.
//
// Fiber preserves malformed percent escapes. Helpers process that resulting
// value with their normal validation rules and cannot distinguish it from a
// correctly encoded literal percent sequence. Register
// RejectInvalidPathEncoding to reject such requests before routing.
//
// Without UnescapePath, Fiber decodes only the escapes of unreserved characters
// and keeps every other escape encoded: ParamString and ParamLowerString return
// such parameters still encoded, and the validating helpers validate them as
// sent, so a value that stays valid while encoded is accepted as a literal.
//
// Fiber decodes before routing, so "%2F" splits the path into segments and "."
// and ".." segments are removed: a named route parameter never contains "/",
// while the greedy "*" and "+" parameters still do.
package ctxutils
