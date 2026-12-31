// Package assets has the files that are part of the program.
package assets

import "embed"

// Embedded contains the fonts.
//
//go:embed fonts/*
var Embedded embed.FS
