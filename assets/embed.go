// Package assets embeds the artwork shipped inside the binary so a deployment
// needs no external files.
package assets

import "embed"

// SampleImage is the artwork shown in the gallery.
const SampleImage = "images/sample.png"

// FS contains the embedded image tree. Paths are relative to this package.
//
//go:embed images/*
var FS embed.FS
