//go:build windows

package main

import (
	"encoding/base64"
	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

const canRemember = true

// DPAPI CurrentUser, without a prompt or machine-wide access. The format is
// compatible with ProtectedData used by the previous Windows release.
func protectLocal(s string, encrypt bool) (string, error) {
	b := []byte(s)
	var err error
	if !encrypt {
		b, err = base64.StdEncoding.DecodeString(s)
		if err != nil {
			return "", err
		}
	}
	if len(b) == 0 || len(b) > 1<<20 {
		return "", errors.New("invalid input")
	}
	defer clear(b)
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	raw := unsafe.Slice(out.Data, int(out.Size))
	defer clear(raw)
	if encrypt {
		return base64.StdEncoding.EncodeToString(raw), nil
	}
	return string(raw), nil
}
