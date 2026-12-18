package picfit_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/thoas/picfit/tests"
)

func TestEngineOperationFromQuery(t *testing.T) {
	op := "op:resize w:123 h:321 upscale:true pos:top q:99"
	processor := tests.NewDummyProcessor(context.Background())
	operation, err := processor.NewEngineOperationFromQuery(context.Background(), op)
	assert.Nil(t, err)

	assert.Equal(t, operation.Operation.String(), "resize")
	assert.Equal(t, operation.Options.Height, 321)
	assert.Equal(t, operation.Options.Width, 123)
	assert.Equal(t, operation.Options.Position, "top")
	assert.Equal(t, operation.Options.Quality, 99)
	assert.True(t, operation.Options.Upscale)
}

func TestEngineOperationFocal(t *testing.T) {
	processor := tests.NewDummyProcessor(context.Background())

	operation, err := processor.NewEngineOperationFromQuery(context.Background(), "op:thumbnail w:100 h:100 focal:0.3,0.6")
	assert.Nil(t, err)
	assert.Equal(t, 0.3, operation.Options.Focal.X)
	assert.Equal(t, 0.6, operation.Options.Focal.Y)

	operation, err = processor.NewEngineOperationFromQuery(context.Background(), "op:thumbnail w:100 h:100")
	assert.Nil(t, err)
	assert.Nil(t, operation.Options.Focal)

	_, err = processor.NewEngineOperationFromQuery(context.Background(), "op:thumbnail w:100 h:100 focal:2,0.5")
	assert.NotNil(t, err)
}
