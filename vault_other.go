//go:build !windows

package main

import "errors"

const canRemember = false

func protectLocal(string, bool) (string, error) { return "", errors.New("Windows DPAPI unavailable") }
