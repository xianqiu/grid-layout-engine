package layout

import (
	"context"

	"grid-layout-engine/internal/grid"

	"grid-layout-engine/internal/gridroute"
)

// Validate checks the grid-layout constraints for a supplied result.
// It checks complete line paths and their contacts without allowing shared segments.
func Validate(input grid.Input, result grid.Layout) error {
	widths, err := grid.ValidateInput(input)
	if err != nil {
		return err
	}
	_, err = gridroute.ValidateLayout(context.Background(), input, result, widths, false)
	return err
}
