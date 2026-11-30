//go:build !windows

package dllkbl

// SystemRegistry is nil outside Windows: the import never reads a registry there (kbl D286).
func SystemRegistry() Registry { return nil }
