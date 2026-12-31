package layout

import (
	"fmt"

	"grid-layout-engine/internal/grid"
)

func maxFanout(input grid.Input) int {
	children := make(map[string]int)
	largest := 0
	for _, edge := range input.Edges {
		children[edge.U]++
		largest = max(largest, children[edge.U])
	}
	return largest
}

func treeScaleWarnings(input grid.Input, view TreeView) []Warning {
	type item struct {
		id    string
		depth int
	}
	queue := []item{{id: view.RootID}}
	depth := 0
	for i := 0; i < len(queue); i++ {
		current := queue[i]
		depth = max(depth, current.depth+1)
		for _, child := range view.Tree[current.id].ChildIDs {
			queue = append(queue, item{id: child, depth: current.depth + 1})
		}
	}
	var warnings []Warning
	warnings = warnLimit(warnings, "tree", "nodes", len(input.Nodes), 3000)
	warnings = warnLimit(warnings, "tree", "depth", depth, 12)
	return warnLimit(warnings, "tree", "fanout", maxFanout(input), 128)
}

func warnLimit(warnings []Warning, kind, metric string, actual, recommended int) []Warning {
	if actual <= recommended {
		return warnings
	}
	return append(warnings, Warning{Code: "recommended_limit_exceeded", Metric: metric, Actual: actual, Recommended: recommended,
		Message: fmt.Sprintf("%s layout: %s is %d (recommended maximum %d)", kind, metric, actual, recommended)})
}

func withHeightWarning(req Job, warnings []Warning, actual, target int) []Warning {
	if target == actual {
		return warnings
	}
	name := req.Kind
	if name == "dag" {
		name = "DAG"
	}
	message := fmt.Sprintf("no complete %s layout found at the target of %d rows, using %d rows", name, target, actual)
	pref := req.Preference
	if req.Kind == "tree" && req.Input.Rows == 0 && (actual < pref.Min || actual > pref.Max) {
		message = fmt.Sprintf("no complete tree layout found in the preferred range of %d–%d rows, using %d rows", pref.Min, pref.Max, actual)
	}
	return append(warnings, Warning{Code: "row_count_fallback", Metric: "rowCount", Actual: actual, Recommended: target, Message: message})
}
