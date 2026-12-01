package unsafeconv

import "unsafe"

// UnsafeString returns a string view of b without allocation.
// The caller must not modify b while the returned string is in use.
func UnsafeString(b []byte) string {
	// #nosec G103
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// UnsafeBytes returns a read-only byte slice view of s without allocation.
// The returned slice must not be modified.
func UnsafeBytes(s string) []byte {
	// #nosec G103
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

// Bytes returns a []byte view of s without allocation for any string- or
// byte-slice-backed type. It relies on string and slice headers both
// starting with the data pointer in the gc runtime layout.
// When S's underlying type is
// string, the result aliases immutable memory and must only be read.
func Bytes[S ~string | ~[]byte](s S) []byte {
	// #nosec G103
	return unsafe.Slice(*(**byte)(unsafe.Pointer(&s)), len(s))
}

// Seq is Bytes' inverse: it returns b viewed as S without allocation, for
// either instantiation. It relies on the string header being a prefix of
// the slice header (data pointer, then length), so reinterpreting a slice
// header yields a valid string view; the []byte instantiation reads the
// full header back unchanged. The caller must guarantee b is never written
// again when S's underlying type is string, since the result would alias
// memory the runtime assumes immutable.
func Seq[S ~string | ~[]byte](b []byte) S {
	// #nosec G103
	return *(*S)(unsafe.Pointer(&b))
}
