package style

import (
	"context"
	"testing"
)

func TestCtx(t *testing.T) {
	_ = Holder{ctx: context.Background()} // usetesting
}
