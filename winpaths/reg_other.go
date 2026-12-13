//go:build !windows

package winpaths

var hkcu, hklm = 0, 0

func regString(root int, path, name string) string { return "" }
