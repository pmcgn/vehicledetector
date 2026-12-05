//go:build cgo

package detect

import (
	"errors"
	"fmt"
	"image"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

var (
	envOnce sync.Once
	envErr  error
)

type onnxExtractor struct {
	mu      sync.Mutex
	id      string
	input   *ort.Tensor[float32]
	output  *ort.Tensor[float32]
	session *ort.AdvancedSession
}

// NewExtractor loads the backbone. Inference uses one thread to keep the load low.
// Each caller gets its own session, so training does not block detection.
func NewExtractor(library, backbone string) (Extractor, error) {
	id, err := BackboneID(backbone)
	if err != nil {
		return nil, err
	}
	envOnce.Do(func() {
		ort.SetSharedLibraryPath(library)
		envErr = ort.InitializeEnvironment()
	})
	if envErr != nil {
		return nil, fmt.Errorf("start ONNX Runtime: %w", envErr)
	}
	opts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer opts.Destroy()
	if err := errors.Join(opts.SetIntraOpNumThreads(1), opts.SetInterOpNumThreads(1)); err != nil {
		return nil, err
	}
	e := &onnxExtractor{id: id}
	if e.input, err = ort.NewEmptyTensor[float32](ort.NewShape(1, 3, inputSize, inputSize)); err != nil {
		return nil, err
	}
	if e.output, err = ort.NewEmptyTensor[float32](ort.NewShape(1, FeatureLen)); err != nil {
		_ = e.input.Destroy()
		return nil, err
	}
	e.session, err = ort.NewAdvancedSession(backbone, []string{"input"}, []string{"features"},
		[]ort.Value{e.input}, []ort.Value{e.output}, opts)
	if err != nil {
		_ = e.input.Destroy()
		_ = e.output.Destroy()
		return nil, fmt.Errorf("load backbone: %w", err)
	}
	return e, nil
}

func (e *onnxExtractor) ID() string { return e.id }

func (e *onnxExtractor) Features(img image.Image) ([]float32, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session == nil {
		return nil, errors.New("extractor is closed")
	}
	prepare(img, e.input.GetData())
	if err := e.session.Run(); err != nil {
		return nil, fmt.Errorf("inference: %w", err)
	}
	return append([]float32(nil), e.output.GetData()...), nil
}

func (e *onnxExtractor) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.session == nil {
		return nil
	}
	err := errors.Join(e.session.Destroy(), e.input.Destroy(), e.output.Destroy())
	e.session = nil
	return err
}
