package core

import "context"

type Detector interface {
	ID() string
	Category() string
	OSSupport() []string
	Detect(ctx context.Context, scanCtx *Context) DetectorResult
}
