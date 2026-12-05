//go:build !cgo

package detect

import "errors"

// NewExtractor needs cgo; this stub lets the other packages build and test without it.
func NewExtractor(library, backbone string) (Extractor, error) {
	return nil, errors.New("built without cgo: the backbone cannot be loaded")
}
