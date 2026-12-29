package sandbox

// The images are fixed by their content, so that every grading uses the same
// compiler and the same fuzzer.
const (
	// GoImage compiles the harnesses.
	GoImage = "golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa"
	// RunImage runs them. It has no Go and no source code.
	RunImage = "alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f"
	// CacheVolume keeps compiled packages of the standard library.
	CacheVolume = "fhb-gocache"
)
