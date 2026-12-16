package home

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// What the secretary chooses for a task, against what the assignee's CLI
// lists (planning/contracts/step-3/profiles.md section 9). What a person
// chooses is not compared.

// offersMost is how many models the offers of a member row hold at most
// (planning/contracts/rows.md section 2). A host cuts a longer list there.
const offersMost = 24

// offersFault returns why an AI does not take a model and an effort for a
// task, naming what it takes, or "". An effort is compared with those of the
// model the task would run with, when the list has that model.
func offersFault(ai proto.AIMemberRow, model, effort string) string {
	runs := cmp.Or(model, ai.Model, "default")
	if i := slices.IndexFunc(ai.Offers, func(o proto.ModelOffer) bool { return o.Model == runs }); i >= 0 {
		return offersEffortFault(ai, ai.Offers[i], effort)
	}
	return offersModelFault(ai, model)
}

func offersEffortFault(ai proto.AIMemberRow, runs proto.ModelOffer, effort string) string {
	if effort == "" || slices.Contains(runs.Efforts, effort) {
		return ""
	}
	return fmt.Sprintf("%q does not offer the effort %q for the model %q. It offers %q: take one of these, or leave effort out for the AI's default", ai.Name, effort, runs.Model, runs.Efforts)
}

// offersModelFault is for a model that is not on the list. One that holds a
// listed id passes: a CLI that lists "opus" may take "claude-opus-5-5" too.
// An empty list is not known, and a full one may be cut.
func offersModelFault(ai proto.AIMemberRow, model string) string {
	if model == "" || len(ai.Offers) == 0 || len(ai.Offers) == offersMost {
		return ""
	}
	ids := make([]string, len(ai.Offers))
	for i, o := range ai.Offers {
		if strings.Contains(model, o.Model) {
			return ""
		}
		ids[i] = o.Model
	}
	return fmt.Sprintf("%q does not offer the model %q. It offers %q: take one of these, or leave model out for the AI's default", ai.Name, model, ids)
}
