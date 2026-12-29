// Package ctxutils provides Fiber v3 helpers for applications configured with
// UnescapePath enabled. Fiber decodes path parameters once before routing; this
// package validates and normalizes the decoded values without unescaping again.
//
// Fiber preserves malformed percent escapes. Helpers process that resulting
// value with their normal validation rules and cannot distinguish it from a
// correctly encoded literal percent sequence.
package ctxutils
