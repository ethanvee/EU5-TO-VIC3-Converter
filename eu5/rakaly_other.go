//go:build !windows

package eu5

import "errors"

func meltWithRakaly(raw []byte, dllPath, game string) ([]byte, error) {
	return nil, errors.New("binary saves can only be melted on Windows (rakaly.dll)")
}

// MeltMeta is only available on Windows.
func MeltMeta(raw []byte, dllPath string) ([]byte, error) {
	return nil, errors.New("rakaly.dll is only available on Windows")
}
