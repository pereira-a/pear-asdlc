package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "pear-app-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.Setenv("HOME", home)
	_ = os.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
