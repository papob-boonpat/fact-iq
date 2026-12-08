package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ingestTopicPrefix is fixed: only this site and area are subscribed.
const ingestTopicPrefix = "jkb/bang_khun_thian/area01/G02/"

// WorkerConfig holds the settings of cmd/worker and cmd/migrate. The variable
// names follow factiq_phase_1_dev_spec.md.
type WorkerConfig struct {
	Env         string
	DatabaseURL string

	TargetMachines []string // mc_code of the pilot machines

	MQTTBrokerURL string
	MQTTClientID  string
	MQTTUsername  string
	MQTTPassword  string
	// TopicFilter is the wildcard subscription, jkb/bang_khun_thian/area01/G02/+/event.
	TopicFilter string
	// MQTTShareGroup subscribes through $share/<group>/<topic>, so several
	// workers split the messages; empty uses a plain subscription.
	MQTTShareGroup string
	// MaxOpenState is how long a Running / Minor Stop / Break Down / Break state
	// may stay open without its Off event before it is closed as stale. The box
	// sends no heartbeat, so this is the only guard against a missing Off.
	MaxOpenState time.Duration

	ERPBaseURL    string
	ERPToken      string
	ERPAuthScheme string // "bearer" or "apikey"
	ERPPageLimit  int
	// ERPSchedule are the daily sync times (HH:MM, Asia/Bangkok), as offsets from midnight.
	ERPSchedule []time.Duration
	// ERPBackfillStart is the first month read for a machine with no backfill_from.
	ERPBackfillStart time.Time
	// ERPQCWindowDays is how long lots still waiting for QC are re-queried and
	// when they age to OUT_OF_RANGE.
	ERPQCWindowDays int
	ERPWorkers      int     // parallel plan/QC queries
	ERPRatePerSec   float64 // TodayERP requests per second (in-process token bucket)
}

// LoadWorker reads and validates the worker settings. Use ValidateERP and
// ValidateMQTT before starting the part that needs them, so one missing group
// does not stop the others.
func LoadWorker() (WorkerConfig, error) {
	c := WorkerConfig{
		Env:            getenv("APP_ENV", envDevelopment),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		TargetMachines: splitList(os.Getenv("TARGET_MACHINES")),
		MQTTBrokerURL:  os.Getenv("MQTT_BROKER_URL"),
		MQTTClientID:   getenv("MQTT_CLIENT_ID", "factiq-worker-1"),
		MQTTUsername:   os.Getenv("MQTT_USERNAME"),
		MQTTPassword:   os.Getenv("MQTT_PASSWORD"),
		TopicFilter:    getenv("MQTT_TOPIC_FILTER", "jkb/bang_khun_thian/area01/G02/+/event"),
		MQTTShareGroup: getenv("MQTT_SHARE_GROUP", "factiq_workers"),
		ERPBaseURL:     os.Getenv("TODAYERP_BASE_URL"),
		ERPToken:       os.Getenv("TODAYERP_API_TOKEN"),
		ERPAuthScheme:  strings.ToLower(getenv("TODAYERP_AUTH_SCHEME", "bearer")),
	}
	var errs []error
	hours, err := strconv.Atoi(getenv("MQTT_MAX_OPEN_STATE_HOURS", "24"))
	if err != nil || hours < 1 || hours > 168 {
		errs = append(errs, errors.New("MQTT_MAX_OPEN_STATE_HOURS must be a whole number from 1 to 168"))
	}
	c.MaxOpenState = time.Duration(hours) * time.Hour
	c.ERPPageLimit, err = strconv.Atoi(getenv("TODAYERP_PAGE_LIMIT", "500"))
	if err != nil || c.ERPPageLimit < 1 {
		errs = append(errs, errors.New("TODAYERP_PAGE_LIMIT must be a positive whole number"))
	}
	if c.ERPSchedule, err = parseSchedule(getenv("ERP_SYNC_SCHEDULE", "06:30,14:30,22:30")); err != nil {
		errs = append(errs, err)
	}
	if v := os.Getenv("ERP_BACKFILL_START"); v != "" {
		if c.ERPBackfillStart, err = time.ParseInLocation(time.DateOnly, v, time.FixedZone("Asia/Bangkok", 7*3600)); err != nil {
			errs = append(errs, errors.New("ERP_BACKFILL_START must be YYYY-MM-DD"))
		}
	}
	if c.ERPQCWindowDays, err = strconv.Atoi(getenv("ERP_QC_WINDOW_DAYS", "90")); err != nil || c.ERPQCWindowDays < 1 || c.ERPQCWindowDays > 365 {
		errs = append(errs, errors.New("ERP_QC_WINDOW_DAYS must be a whole number from 1 to 365"))
	}
	if c.ERPWorkers, err = strconv.Atoi(getenv("ERP_WORKERS", "5")); err != nil || c.ERPWorkers < 1 || c.ERPWorkers > 10 {
		errs = append(errs, errors.New("ERP_WORKERS must be a whole number from 1 to 10"))
	}
	if c.ERPRatePerSec, err = strconv.ParseFloat(getenv("ERP_RATE_PER_SEC", "2"), 64); err != nil || c.ERPRatePerSec <= 0 || c.ERPRatePerSec > 50 {
		errs = append(errs, errors.New("ERP_RATE_PER_SEC must be a number above 0 and at most 50"))
	}
	if c.ERPAuthScheme != "bearer" && c.ERPAuthScheme != "apikey" {
		errs = append(errs, errors.New(`TODAYERP_AUTH_SCHEME must be "bearer" or "apikey"`))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(c.TargetMachines) == 0 {
		errs = append(errs, errors.New("TARGET_MACHINES is required (comma-separated mc_code)"))
	}
	return c, errors.Join(errs...)
}

// ValidateMQTT checks the broker settings.
func (c WorkerConfig) ValidateMQTT() error {
	u, err := url.Parse(c.MQTTBrokerURL)
	if err != nil || u.Host == "" || (u.Scheme != "tcp" && u.Scheme != "ssl" && u.Scheme != "tls") {
		return fmt.Errorf("MQTT_BROKER_URL %q must look like tcp://host:1883", c.MQTTBrokerURL)
	}
	if !strings.HasPrefix(c.TopicFilter, ingestTopicPrefix) || !strings.HasSuffix(c.TopicFilter, "/event") {
		return fmt.Errorf("MQTT_TOPIC_FILTER %q must be %s<McCode or +>/event", c.TopicFilter, ingestTopicPrefix)
	}
	return nil
}

// ValidateERP checks the ERP settings.
func (c WorkerConfig) ValidateERP() error {
	u, err := url.Parse(c.ERPBaseURL)
	if err != nil || u.Host == "" || u.Scheme != "https" {
		return fmt.Errorf("TODAYERP_BASE_URL %q must be an https URL", c.ERPBaseURL)
	}
	if c.ERPToken == "" || strings.HasPrefix(c.ERPToken, "your_") {
		return errors.New("TODAYERP_API_TOKEN is not set to a real token")
	}
	return nil
}

// parseSchedule reads "06:30,14:30" into sorted offsets from midnight.
func parseSchedule(v string) ([]time.Duration, error) {
	var out []time.Duration
	for _, part := range splitList(v) {
		t, err := time.Parse("15:04", part)
		if err != nil {
			return nil, fmt.Errorf("ERP_SYNC_SCHEDULE %q: each time must be HH:MM", part)
		}
		out = append(out, time.Duration(t.Hour())*time.Hour+time.Duration(t.Minute())*time.Minute)
	}
	if len(out) == 0 {
		return nil, errors.New("ERP_SYNC_SCHEDULE needs at least one HH:MM time")
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}
