package main

import (
	"path/filepath"
	"testing"

	"golang.org/x/mod/zip"
)

func TestFixturesFitModuleZip(t *testing.T) {
	if _, err := zip.CheckDir(filepath.Join("..", "..", "testdata")); err != nil {
		t.Fatalf("go install cannot package testdata: %v", err)
	}
}
