//go:build !unix

package main

import "os"

func stopSignals() []os.Signal { return nil }
