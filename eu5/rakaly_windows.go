//go:build windows

package eu5

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

// MeltMeta returns only the save's metadata as text (date, playthrough, country...),
// which is quick even for large binary saves.
func MeltMeta(raw []byte, dllPath string) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("rakaly.dll crashed: %v", r)
		}
	}()
	if len(raw) == 0 {
		return nil, errors.New("empty file")
	}
	dll := syscall.NewLazyDLL(dllPath)
	if e := dll.Load(); e != nil {
		return nil, e
	}
	call := func(name string, args ...uintptr) uintptr {
		p := dll.NewProc(name)
		if p.Find() != nil && strings.HasPrefix(name, "rakaly_free_") {
			return 0 // older rakaly.dll builds lack some free functions; only memory is lost
		}
		r, _, _ := p.Call(args...)
		return r
	}
	res := call("rakaly_eu5_file", uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)))
	if e := call("rakaly_file_error", res); e != 0 {
		call("rakaly_free_error", e)
		return nil, errors.New("not a readable EU5 save")
	}
	file := call("rakaly_file_value", res)
	defer call("rakaly_free_file", file)
	mp := call("rakaly_file_meta", file)
	if mp == 0 {
		return nil, errors.New("no metadata")
	}
	defer call("rakaly_free_meta", mp)
	mr := call("rakaly_file_meta_melt", mp)
	if e := call("rakaly_melt_error", mr); e != 0 {
		call("rakaly_free_error", e)
		return nil, errors.New("metadata could not be melted")
	}
	m := call("rakaly_melt_value", mr)
	n := call("rakaly_melt_data_length", m)
	buf := make([]byte, n)
	if n > 0 {
		call("rakaly_melt_write_data", m, uintptr(unsafe.Pointer(&buf[0])), n)
	}
	call("rakaly_free_melt", m)
	return buf, nil
}

// meltWithRakaly turns a binary save into text with rakaly.dll (from the
// rakaly project, as shipped with the ParadoxGameConverters EU5ToVic3 converter).
// game is the rakaly game key: "eu5", or "ck3" for a CK3 save.
func meltWithRakaly(raw []byte, dllPath, game string) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("rakaly.dll crashed: %v", r)
		}
	}()
	dll := syscall.NewLazyDLL(dllPath)
	if e := dll.Load(); e != nil {
		return nil, fmt.Errorf("cannot load %s: %w (Windows Smart App Control can block it)", dllPath, e)
	}
	call := func(name string, args ...uintptr) uintptr {
		p := dll.NewProc(name)
		if p.Find() != nil && strings.HasPrefix(name, "rakaly_free_") {
			return 0 // older rakaly.dll builds lack some free functions; only memory is lost
		}
		r, _, _ := p.Call(args...)
		return r
	}
	errText := func(e uintptr) string {
		n := int(call("rakaly_error_length", e))
		buf := make([]byte, n+1)
		call("rakaly_error_write_data", e, uintptr(unsafe.Pointer(&buf[0])), uintptr(n))
		call("rakaly_free_error", e)
		return string(bytes.TrimRight(buf, "\x00"))
	}
	readMelt := func(res uintptr) ([]byte, bool, error) {
		if e := call("rakaly_melt_error", res); e != 0 {
			return nil, false, errors.New(errText(e))
		}
		m := call("rakaly_melt_value", res)
		n := call("rakaly_melt_data_length", m)
		buf := make([]byte, n)
		if n > 0 {
			call("rakaly_melt_write_data", m, uintptr(unsafe.Pointer(&buf[0])), n)
		}
		unknown := call("rakaly_melt_binary_unknown_tokens", m)&0xff != 0
		call("rakaly_free_melt", m)
		return buf, unknown, nil
	}
	if len(raw) == 0 {
		return nil, errors.New("empty file")
	}
	res := call("rakaly_"+game+"_file", uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)))
	if e := call("rakaly_file_error", res); e != 0 {
		return nil, errors.New(errText(e))
	}
	file := call("rakaly_file_value", res)
	defer call("rakaly_free_file", file)
	var meta []byte
	if mp := call("rakaly_file_meta", file); mp != 0 {
		meta, _, _ = readMelt(call("rakaly_file_meta_melt", mp))
		call("rakaly_free_meta", mp)
	}
	body, unknown, err := readMelt(call("rakaly_file_melt", file))
	if err != nil {
		return nil, err
	}
	if unknown {
		err = errUnknownTokens
	}
	return joinMeta(meta, body), err
}
