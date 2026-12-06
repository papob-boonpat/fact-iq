package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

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
	TopicData     string
	TopicEvent    string
	// UnknownTimeout is the silence after which a machine is UNKNOWN. This is
	// the single source of the heartbeat rule.
	UnknownTimeout time.Duration

	ERPBaseURL    string
	ERPToken      string
	ERPAuthScheme string // "bearer" or "apikey"
	ERPPageLimit  int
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
		TopicData:      getenv("MQTT_TOPIC_DATA", "Data"),
		TopicEvent:     getenv("MQTT_TOPIC_EVENT", "Event"),
		ERPBaseURL:     os.Getenv("TODAYERP_BASE_URL"),
		ERPToken:       os.Getenv("TODAYERP_API_TOKEN"),
		ERPAuthScheme:  strings.ToLower(getenv("TODAYERP_AUTH_SCHEME", "bearer")),
	}
	var errs []error
	secs, err := strconv.Atoi(getenv("MQTT_UNKNOWN_TIMEOUT_SEC", "60"))
	if err != nil || secs < 5 {
		errs = append(errs, errors.New("MQTT_UNKNOWN_TIMEOUT_SEC must be a whole number of at least 5"))
	}
	c.UnknownTimeout = time.Duration(secs) * time.Second
	c.ERPPageLimit, err = strconv.Atoi(getenv("TODAYERP_PAGE_LIMIT", "500"))
	if err != nil || c.ERPPageLimit < 1 {
		errs = append(errs, errors.New("TODAYERP_PAGE_LIMIT must be a positive whole number"))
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
