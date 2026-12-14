// SPDX-License-Identifier: BUSL-1.1

// Package promtext writes the Prometheus text exposition format (0.0.4).
//
// Label values are escaped, because the names Seed exports (devices,
// interfaces, probes) come from the network or from operators: a value can
// never close its label or start another sample line. Metric and label names
// are Seed's own constants, so an invalid one is a programming error and
// Write refuses the whole response rather than writing part of it.
package promtext

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ContentType is the media type of what Write produces.
const ContentType = "text/plain; version=0.0.4; charset=utf-8"

// Type is a metric family's type.
type Type string

// Gauge is the one family type Seed exports: every value is its latest
// reading, not a running total.
const Gauge Type = "gauge"

// Label is one name="value" pair.
type Label struct {
	Name  string
	Value string
}

// Sample is one line of a family.
type Sample struct {
	Labels []Label
	Value  float64
}

// Family is a metric with its HELP and TYPE lines.
type Family struct {
	Name    string
	Help    string
	Type    Type
	Samples []Sample
}

var (
	metricName = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*$`)
	labelName  = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

func escapeHelp(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`).Replace(s)
}

func escapeLabelValue(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`).Replace(s)
}

// Write renders families to w in order. Nothing is written if any name is
// invalid.
func Write(w io.Writer, families []Family) error {
	var b bytes.Buffer
	for _, f := range families {
		if err := writeFamily(&b, f); err != nil {
			return err
		}
	}
	_, err := b.WriteTo(w)
	return err
}

func writeFamily(b *bytes.Buffer, f Family) error {
	if !metricName.MatchString(f.Name) {
		return fmt.Errorf("promtext: invalid metric name %q", f.Name)
	}
	if f.Type != Gauge {
		return fmt.Errorf("promtext: %s: unsupported type %q", f.Name, f.Type)
	}
	b.WriteString("# HELP " + f.Name + " " + escapeHelp(f.Help) + "\n")
	b.WriteString("# TYPE " + f.Name + " " + string(f.Type) + "\n")
	for _, s := range f.Samples {
		b.WriteString(f.Name)
		if err := writeLabels(b, f.Name, s.Labels); err != nil {
			return err
		}
		b.WriteString(" " + formatValue(s.Value) + "\n")
	}
	return nil
}

func writeLabels(b *bytes.Buffer, metric string, labels []Label) error {
	if len(labels) == 0 {
		return nil
	}
	b.WriteByte('{')
	for i, l := range labels {
		if !labelName.MatchString(l.Name) || strings.HasPrefix(l.Name, "__") {
			return fmt.Errorf("promtext: %s: invalid label name %q", metric, l.Name)
		}
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(l.Name + `="` + escapeLabelValue(l.Value) + `"`)
	}
	b.WriteByte('}')
	return nil
}

func formatValue(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}
