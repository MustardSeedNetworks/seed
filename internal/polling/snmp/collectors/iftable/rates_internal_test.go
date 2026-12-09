package iftable

import "testing"

// TestEveryEtherLikeCounterHasAMetric guards the rename: a descriptor that
// maps to nothing, or two that map to one metric, would silently drop or
// merge a counter.
func TestEveryEtherLikeCounterHasAMetric(t *testing.T) {
	t.Parallel()
	names := []string{
		Dot3AlignmentErrors, Dot3FCSErrors,
		Dot3SingleCollisionFrames, Dot3MultipleCollisionFrames,
		Dot3SQETestErrors, Dot3DeferredTransmissions,
		Dot3LateCollisions, Dot3ExcessiveCollisions,
		Dot3InternalMacTransmitErrors, Dot3CarrierSenseErrors,
		Dot3FrameTooLongs, Dot3InternalMacReceiveErrors,
		Dot3SymbolErrors,
	}
	seen := make(map[string]string, len(names))
	for _, name := range names {
		metric := etherLikeMetric(name)
		if metric == "" {
			t.Errorf("%s has no metric", name)
			continue
		}
		if other, dup := seen[metric]; dup {
			t.Errorf("%s and %s both map to %s", other, name, metric)
		}
		seen[metric] = name
	}
}
