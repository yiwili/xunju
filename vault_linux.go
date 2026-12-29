//go:build linux

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const canRemember = true
const localApp = "xunju"
const sealedPrefix = "linux-v1."

var errLocalKey = errors.New("local key must be a private file owned by the current user")

func privateOwner(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid()) && fi.Mode().Perm()&0077 == 0
}

// Keep the key outside the SQLite database. No key is created until an
// explicit save. A missing decryption key is never silently regenerated.
func linuxKey(create bool) ([]byte, error) {
	home, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil, errLocalKey
	}
	dir := filepath.Join(home, localApp)
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, errLocalKey
		}
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || !privateOwner(fi) {
		return nil, errLocalKey
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errLocalKey
	}
	defer root.Close()
	const filename = "vault.key"
	if create {
		key := make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		writer, e := root.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
		if e == nil {
			// Reject filesystems that cannot enforce private file modes before writing.
			info, statErr := writer.Stat()
			if statErr != nil || !info.Mode().IsRegular() || !privateOwner(info) {
				writer.Close()
				return nil, errLocalKey
			}
			n, writeErr := writer.Write(key)
			syncErr := writer.Sync()
			closeErr := writer.Close()
			if writeErr != nil || n != len(key) || syncErr != nil || closeErr != nil {
				return nil, errLocalKey
			}
			return key, nil
		}
		if !os.IsExist(e) {
			return nil, errLocalKey
		}
	}
	f, err := root.OpenFile(filename, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errLocalKey
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !privateOwner(info) || info.Size() != 32 {
		return nil, errLocalKey
	}
	key := make([]byte, 32)
	if _, err = io.ReadFull(f, key); err != nil {
		return nil, errLocalKey
	}
	return key, nil
}

func protectLocal(value string, encrypt bool) (string, error) {
	if !encrypt && !strings.HasPrefix(value, sealedPrefix) {
		return "", errLocalKey
	}
	key, err := linuxKey(encrypt)
	if err != nil {
		return "", err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return "", err
	}
	context := []byte(localApp + ":" + sealedPrefix)
	if encrypt {
		sealed := box.Seal(nil, nil, []byte(value), context)
		return sealedPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value, sealedPrefix))
	if err != nil {
		return "", errLocalKey
	}
	plain, err := box.Open(nil, nil, data, context)
	if err != nil {
		return "", errLocalKey
	}
	return string(plain), nil
}
