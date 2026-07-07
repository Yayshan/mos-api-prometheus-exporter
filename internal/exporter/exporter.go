package exporter

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/Yayshan/mos-api-prometheus-exporter/internal/config"
	"github.com/Yayshan/mos-api-prometheus-exporter/internal/mosapi"
)

type Exporter struct {
	cfg    config.Config
	client *mosapi.Client
	log    *slog.Logger

	mu                  sync.RWMutex
	metricDefs          []*metricDef
	samples             map[string][]sample
	lastScrape          time.Time
	lastScrapeDuration  time.Duration
	lastScrapeSuccess   float64
	lastScrapeErrors    int
	apiErrorsTotal      float64
	ready               bool
}

type metricDef struct {
	name       string
	help       string
	valueType  prometheus.ValueType
	desc       *prometheus.Desc
	labelNames []string
}

type sample struct {
	value       float64
	labelValues []string
}

func New(cfg config.Config, client *mosapi.Client, logger *slog.Logger) *Exporter {
	defs := buildMetricDefs(cfg)
	return &Exporter{
		cfg:        cfg,
		client:     client,
		log:        logger,
		metricDefs: defs,
		samples:    make(map[string][]sample),
	}
}

func buildMetricDefs(cfg config.Config) []*metricDef {
	defs := make([]*metricDef, 0)
	seen := map[string]struct{}{}
	for _, target := range cfg.Targets {
		if !targetEnabled(cfg, target.Name) {
			continue
		}
		for _, metric := range target.Metrics {
			if _, ok := seen[metric.Name]; ok {
				continue
			}
			labelNames := metricLabelNames(cfg.StaticLabels, metric.StaticLabels, metric.Labels)
			defs = append(defs, &metricDef{
				name:       metric.Name,
				help:       metric.Help,
				valueType:  toPromType(metric.ValueType),
				labelNames: labelNames,
				desc: prometheus.NewDesc(metric.Name, metric.Help, labelNames, nil),
			})
			seen[metric.Name] = struct{}{}
		}
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].name < defs[j].name })
	return defs
}

func metricLabelNames(global map[string]string, local map[string]string, labels []config.Label) []string {
	keys := make([]string, 0, len(global)+len(local)+len(labels))
	for k := range global {
		keys = append(keys, k)
	}
	for k := range local {
		if !contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, label := range labels {
		if !contains(keys, label.Name) {
			keys = append(keys, label.Name)
		}
	}
	sort.Strings(keys)
	return keys
}

func targetEnabled(cfg config.Config, name string) bool {
	if len(cfg.EnabledTargets) == 0 {
		return true
	}
	for _, enabled := range cfg.EnabledTargets {
		if enabled == name {
			return true
		}
	}
	return false
}

func toPromType(raw string) prometheus.ValueType {
	switch strings.ToLower(raw) {
	case "counter":
		return prometheus.CounterValue
	default:
		return prometheus.GaugeValue
	}
}

func (e *Exporter) Describe(ch chan<- *prometheus.Desc) {
	for _, def := range e.metricDefs {
		ch <- def.desc
	}
	ch <- prometheus.NewDesc("mos_exporter_last_scrape_success", "1 if the last poll succeeded without errors, 0 otherwise.", nil, nil)
	ch <- prometheus.NewDesc("mos_exporter_last_scrape_duration_seconds", "Duration of the last poll cycle in seconds.", nil, nil)
	ch <- prometheus.NewDesc("mos_exporter_last_scrape_timestamp_seconds", "Unix timestamp of the last finished poll cycle.", nil, nil)
	ch <- prometheus.NewDesc("mos_exporter_last_scrape_errors", "Number of target errors in the last poll cycle.", nil, nil)
	ch <- prometheus.NewDesc("mos_exporter_api_errors_total", "Total number of MOS API errors seen by the exporter.", nil, nil)
	ch <- prometheus.NewDesc("mos_exporter_ready", "1 once the exporter has completed at least one successful poll.", nil, nil)
}

func (e *Exporter) Collect(ch chan<- prometheus.Metric) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, def := range e.metricDefs {
		for _, sample := range e.samples[def.name] {
			ch <- prometheus.MustNewConstMetric(def.desc, def.valueType, sample.value, sample.labelValues...)
		}
	}

	ch <- prometheus.MustNewConstMetric(prometheus.NewDesc("mos_exporter_last_scrape_success", "1 if the last poll succeeded without errors, 0 otherwise.", nil, nil), prometheus.GaugeValue, e.lastScrapeSuccess)
	ch <- prometheus.MustNewConstMetric(prometheus.NewDesc("mos_exporter_last_scrape_duration_seconds", "Duration of the last poll cycle in seconds.", nil, nil), prometheus.GaugeValue, e.lastScrapeDuration.Seconds())
	ch <- prometheus.MustNewConstMetric(prometheus.NewDesc("mos_exporter_last_scrape_timestamp_seconds", "Unix timestamp of the last finished poll cycle.", nil, nil), prometheus.GaugeValue, float64(e.lastScrape.Unix()))
	ch <- prometheus.MustNewConstMetric(prometheus.NewDesc("mos_exporter_last_scrape_errors", "Number of target errors in the last poll cycle.", nil, nil), prometheus.GaugeValue, float64(e.lastScrapeErrors))
	ch <- prometheus.MustNewConstMetric(prometheus.NewDesc("mos_exporter_api_errors_total", "Total number of MOS API errors seen by the exporter.", nil, nil), prometheus.CounterValue, e.apiErrorsTotal)
	if e.ready {
		ch <- prometheus.MustNewConstMetric(prometheus.NewDesc("mos_exporter_ready", "1 once the exporter has completed at least one successful poll.", nil, nil), prometheus.GaugeValue, 1)
	} else {
		ch <- prometheus.MustNewConstMetric(prometheus.NewDesc("mos_exporter_ready", "1 once the exporter has completed at least one successful poll.", nil, nil), prometheus.GaugeValue, 0)
	}
}

func (e *Exporter) Poll(ctx context.Context) {
	started := time.Now()
	newSamples := make(map[string][]sample)
	var errs int

	for _, target := range e.cfg.Targets {
		if !targetEnabled(e.cfg, target.Name) {
			continue
		}
		targetErrs := e.pollTarget(ctx, target, newSamples)
		errs += targetErrs
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.lastScrape = time.Now()
	e.lastScrapeDuration = time.Since(started)
	e.lastScrapeErrors = errs
	if errs == 0 {
		e.lastScrapeSuccess = 1
		e.ready = true
	} else {
		e.lastScrapeSuccess = 0
		e.apiErrorsTotal += float64(errs)
	}
	if len(newSamples) > 0 {
		e.samples = newSamples
	}
}

func (e *Exporter) pollTarget(ctx context.Context, target config.Target, dest map[string][]sample) int {
	if len(target.PathParams) == 0 {
		pollCtx, cancel := mosapi.WithTimeout(ctx, target.Timeout)
		payload, err := e.client.Fetch(pollCtx, target)
		cancel()
		if err != nil {
			e.log.Warn("target poll failed", "target", target.Name, "err", err)
			return 1
		}
		if err := e.collectTargetSamples(target, payload, dest); err != nil {
			e.log.Warn("target parse failed", "target", target.Name, "err", err)
			return 1
		}
		return 0
	}

	pollCtx, cancel := mosapi.WithTimeout(ctx, target.Timeout)
	discoveryTarget := config.Target{Name: target.Name + "_discovery", Path: target.DiscoveryPath, Method: target.Method, Timeout: target.Timeout}
	discoveryPayload, err := e.client.Fetch(pollCtx, discoveryTarget)
	cancel()
	if err != nil {
		e.log.Warn("target discovery failed", "target", target.Name, "err", err)
		return 1
	}

	discoveryItems, err := resolveItems(discoveryPayload, target.DiscoveryItemsPath)
	if err != nil {
		e.log.Warn("target discovery parse failed", "target", target.Name, "err", err)
		return 1
	}

	var errs int
	for _, item := range discoveryItems {
		resolvedPath, err := resolveTargetPath(target.Path, target.PathParams, item)
		if err != nil {
			errs++
			e.log.Warn("target discovery path resolve failed", "target", target.Name, "err", err)
			continue
		}
		pollCtx, cancel := mosapi.WithTimeout(ctx, target.Timeout)
		concreteTarget := target
		concreteTarget.Path = resolvedPath
		payload, err := e.client.Fetch(pollCtx, concreteTarget)
		cancel()
		if err != nil {
			errs++
			e.log.Warn("target poll failed", "target", target.Name, "path", resolvedPath, "err", err)
			continue
		}
		if err := e.collectTargetSamples(target, payload, dest); err != nil {
			errs++
			e.log.Warn("target parse failed", "target", target.Name, "path", resolvedPath, "err", err)
			continue
		}
	}
	return errs
}

func (e *Exporter) collectTargetSamples(target config.Target, payload any, dest map[string][]sample) error {
	items, err := resolveItems(payload, target.ItemsPath)
	if err != nil {
		return err
	}

	for _, item := range items {
		for _, metric := range target.Metrics {
			value, err := resolveMetricValue(item, metric)
			if err != nil {
				e.log.Debug("skip metric: resolve value failed", "target", target.Name, "metric", metric.Name, "err", err)
				continue
			}
			labelValues, err := buildLabelValues(e.cfg.StaticLabels, metric.StaticLabels, metric.Labels, item, payload)
			if err != nil {
				e.log.Debug("skip metric: build labels failed", "target", target.Name, "metric", metric.Name, "err", err)
				continue
			}
			dest[metric.Name] = append(dest[metric.Name], sample{value: value, labelValues: labelValues})
		}
	}

	return nil
}

func resolveItems(payload any, itemsPath string) ([]any, error) {
	items := []any{payload}
	if itemsPath == "" {
		return items, nil
	}
	resolved, err := mosapi.ResolvePath(payload, itemsPath)
	if err != nil {
		return nil, fmt.Errorf("resolve items_path: %w", err)
	}
	if resolved == nil {
		return []any{}, nil
	}
	arr, ok := resolved.([]any)
	if !ok {
		return nil, fmt.Errorf("items_path did not resolve to array, got %T", resolved)
	}
	return arr, nil
}

func resolveTargetPath(pathTemplate string, params []config.Label, item any) (string, error) {
	resolvedPath := pathTemplate
	for _, param := range params {
		resolved, err := mosapi.ResolvePath(item, param.Path)
		if err != nil {
			return "", fmt.Errorf("path param %s: %w", param.Name, err)
		}
		token := "{" + param.Name + "}"
		resolvedPath = strings.ReplaceAll(resolvedPath, token, url.PathEscape(mosapi.ToString(resolved)))
	}
	return resolvedPath, nil
}

func buildLabelValues(global map[string]string, local map[string]string, labels []config.Label, item any, root any) ([]string, error) {
	combined := map[string]string{}
	for k, v := range global {
		combined[k] = v
	}
	for k, v := range local {
		combined[k] = v
	}
	for _, label := range labels {
		if label.Value != "" {
			combined[label.Name] = label.Value
			continue
		}
		resolved, err := mosapi.ResolvePath(item, label.Path)
		if err != nil && root != nil {
			resolved, err = mosapi.ResolvePath(root, label.Path)
		}
		if err != nil {
			return nil, fmt.Errorf("label %s: %w", label.Name, err)
		}
		combined[label.Name] = mosapi.ToString(resolved)
	}

	keys := make([]string, 0, len(combined))
	for k := range combined {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	values := make([]string, 0, len(keys))
	for _, key := range keys {
		values = append(values, combined[key])
	}
	return values, nil
}

func resolveMetricValue(item any, metric config.Metric) (float64, error) {
	valueRaw, err := mosapi.ResolvePath(item, metric.ValuePath)
	if err != nil {
		return 0, err
	}
	if valueRaw == nil {
		return 0, fmt.Errorf("value is nil")
	}

	switch strings.ToLower(strings.TrimSpace(metric.Aggregate)) {
	case "":
		return mosapi.ToFloat64(valueRaw)
	case "sum":
		values, ok := valueRaw.([]any)
		if !ok {
			return mosapi.ToFloat64(valueRaw)
		}
		var sum float64
		for _, entry := range values {
			number, err := mosapi.ToFloat64(entry)
			if err != nil {
				return 0, err
			}
			sum += number
		}
		return sum, nil
	case "count":
		values, ok := valueRaw.([]any)
		if !ok {
			if metric.FilterPath != "" {
				return 0, fmt.Errorf("count aggregate with filter requires array value")
			}
			return 1, nil
		}
		var count float64
		for _, entry := range values {
			if metric.FilterPath != "" {
				resolved, err := mosapi.ResolvePath(entry, metric.FilterPath)
				if err != nil {
					continue
				}
				if mosapi.ToString(resolved) != metric.FilterEquals {
					continue
				}
			}
			count++
		}
		return count, nil
	default:
		return 0, fmt.Errorf("unsupported aggregate %q", metric.Aggregate)
	}
}

func contains(items []string, candidate string) bool {
	for _, item := range items {
		if item == candidate {
			return true
		}
	}
	return false
}

func (e *Exporter) Ready() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.ready
}
