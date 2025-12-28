package internal

import (
	"strings"

	"github.com/prometheus/client_golang/prometheus"
)

type (
	Station struct {
		Name      string  `mapstructure:"name"`
		Latitude  float64 `mapstructure:"latitude"`
		Longitude float64 `mapstructure:"longitude"`
	}
)

func (s *Station) Gauge(desc *prometheus.Desc, value float64, labels ...string) prometheus.Metric {
	l := []string{s.Name}
	for _, label := range labels {
		l = append(l, strings.ToLower(label))
	}
	return prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, value, l...)
}
