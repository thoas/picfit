package picfit

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var defaultMetrics = newMetrics()

type metrics struct {
	histogram      *prometheus.HistogramVec
	sourcePixels   *prometheus.HistogramVec
	stageSeconds   *prometheus.HistogramVec
	coalesced      prometheus.Counter
	faceDetections *prometheus.CounterVec
	outputBytes    *prometheus.HistogramVec
	// concurrency limiter
	limit   prometheus.Gauge
	waiting prometheus.Gauge
	running prometheus.Gauge
}

// processing stages measured by picfit_stage_seconds
const (
	stageFetch     = "fetch"
	stageCheck     = "check"
	stageWait      = "wait"
	stageDetect    = "detect"
	stageTransform = "transform"
	stageStore     = "store"
)

func newMetrics() *metrics {
	return &metrics{
		histogram: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{Name: "picfit_action_seconds"},
			[]string{"picfit_method", "picfit_image_type"},
		),
		// decoded size is roughly 4 bytes per pixel: 0.1 MP (400 KB) up to 1.6 GP (6.4 GB)
		sourcePixels: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "picfit_source_image_pixels",
				Help:    "Number of pixels (width x height) of source images to process",
				Buckets: prometheus.ExponentialBuckets(1e5, 4, 8),
			},
			[]string{"format"},
		),
		stageSeconds: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name: "picfit_stage_seconds",
				Help: "Duration of the stages of an image processing: fetch (source download), " +
					"check (header and limits), wait (concurrency limiter), detect (faces), transform, store",
				Buckets: prometheus.ExponentialBuckets(0.001, 2.5, 12),
			},
			[]string{"stage"},
		),
		coalesced: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "picfit_coalesced_requests_total",
			Help: "Requests served by the processing of an identical request received at the same time",
		}),
		faceDetections: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "picfit_face_detections_total",
			Help: "Detections of faces for gravity=face, by result: found, none, error",
		}, []string{"result"}),
		// 1 KB up to 16 MB
		outputBytes: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "picfit_output_bytes",
				Help:    "Size of the processed images by output format",
				Buckets: prometheus.ExponentialBuckets(1024, 4, 8),
			},
			[]string{"format"},
		),
		limit: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "picfit_limiter_slots",
			Help: "Transformations the concurrency limiter lets run at the same time, 0 without limiter",
		}),
		waiting: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "picfit_limiter_waiting",
			Help: "Transformations waiting for a slot of the concurrency limiter",
		}),
		running: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "picfit_limiter_running",
			Help: "Transformations holding a slot of the concurrency limiter",
		}),
	}
}

func observeStage(stage string, start time.Time) {
	defaultMetrics.stageSeconds.WithLabelValues(stage).Observe(time.Since(start).Seconds())
}

func init() {
	prometheus.MustRegister(defaultMetrics.histogram, defaultMetrics.sourcePixels,
		defaultMetrics.stageSeconds, defaultMetrics.coalesced, defaultMetrics.faceDetections, defaultMetrics.outputBytes,
		defaultMetrics.limit, defaultMetrics.waiting, defaultMetrics.running)
}
