package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/easyas314159/prometheus-google-environment/internal"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type (
	config struct {
		Address string `mapstructure:"address"`

		APIKey string `mapstructure:"api-key"`

		AirQuality airQuality `mapstructure:"air-quality"`
		Pollen     pollen     `mapstructure:"pollen"`
		Weather    weather    `mapstructure:"weather"`

		Stations []internal.Station `mapstructure:"stations"`
	}

	airQuality struct {
		api
		UniversalAQI bool `mapstructure:"universal-aqi"`
		LocalAQI     bool `mapstructure:"local-aqi"`

		// CustomLocalAQIs []internal.CustomLocalAQI `mapstructure:"custom-local-aqis"`
	}

	pollen struct {
		api
	}

	weather struct {
		api
	}

	api struct {
		MaxCallsPerMonth uint          `mapstructure:"max_calls_per_month"`
		MinPollRate      time.Duration `mapstructure:"min_poll_rate"`
	}
)

var (
	cmd = &cobra.Command{
		Use:  "google-environment-exporter",
		RunE: serve,
	}

	cfgFile string

	cfg = config{
		Address: ":80",
		AirQuality: airQuality{
			api: api{
				MaxCallsPerMonth: 10000,
			},
			UniversalAQI: true,
		},
		Pollen: pollen{
			api: api{
				MaxCallsPerMonth: 5000,
			},
		},
		Weather: weather{
			api: api{
				MaxCallsPerMonth: 10000,
			},
		},
	}
)

func init() {
	logrus.SetFormatter(&logrus.TextFormatter{
		TimestampFormat: time.RFC3339,
		FullTimestamp:   true,
	})
	logrus.SetOutput(os.Stderr)

	cobra.OnInitialize(initConfig)

	cmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.cobra.yaml)")
}

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT, syscall.SIGTERM,
	)
	defer stop()

	if err := cmd.ExecuteContext(ctx); err != nil {
		logrus.Error(err)
	}
}

func initConfig() {
	if cfgFile != "" {
		// Use config file from the flag.
		viper.SetConfigFile(cfgFile)
	} else {
		// Find home directory.
		home, err := os.UserHomeDir()
		cobra.CheckErr(err)

		// Search config in home directory
		viper.AddConfigPath("/etc")
		viper.AddConfigPath(home)
		viper.AddConfigPath(".")

		viper.SetConfigType("yaml")
		viper.SetConfigName("google-environment")
	}

	viper.SetEnvPrefix("GEE")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err == nil {
		logrus.Info("using config file:", viper.ConfigFileUsed())
	}

	if err := viper.Unmarshal(&cfg); err != nil {
		logrus.Error(err)
	}
}

func serve(cmd *cobra.Command, args []string) error {
	reg := prometheus.NewRegistry()

	for _, station := range cfg.Stations {
		if cfg.AirQuality.MaxCallsPerMonth > 0 {
			reg.MustRegister(&internal.AirQualityCollector{
				API: internal.NewAPI(
					cfg.APIKey,
					internal.WithCallRate(cfg.AirQuality.CallRate(len(cfg.Stations))),
				),
				Station:      station,
				UniversalAQI: cfg.AirQuality.UniversalAQI,
				LocalAQI:     cfg.AirQuality.LocalAQI,
				// CustomLocalAQIs: cfg.AirQuality.CustomLocalAQIs,
			})
		}
		if cfg.Pollen.MaxCallsPerMonth > 0 {
			reg.MustRegister(&internal.PollenCollector{
				API: internal.NewAPI(
					cfg.APIKey,
					internal.WithCallRate(cfg.Pollen.CallRate(len(cfg.Stations))),
				),
				Station: station,
			})
		}
		if cfg.Weather.MaxCallsPerMonth > 0 {
			reg.MustRegister(&internal.WeatherCollector{
				API: internal.NewAPI(
					cfg.APIKey,
					internal.WithCallRate(cfg.Weather.CallRate(len(cfg.Stations))),
				),
				Station: station,
			})
		}
	}

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.InstrumentMetricHandler(
		reg, promhttp.HandlerFor(reg, promhttp.HandlerOpts{}),
	))

	srv := http.Server{
		Addr:    cfg.Address,
		Handler: mux,
	}

	go func() {
		<-cmd.Context().Done()

		// We received an interrupt signal, shut down.
		if err := srv.Shutdown(context.Background()); err != nil {
			logrus.Infof("HTTP server Shutdown: %v", err)
		}
	}()

	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		logrus.Fatalf("HTTP server ListenAndServe: %v", err)
	}

	return nil
}

func (api *api) CallRate(stations int) time.Duration {
	apiCallRate := 24 * 31 * time.Hour / time.Duration(stations*int(api.MaxCallsPerMonth))
	if apiCallRate <= api.MinPollRate {
		apiCallRate = api.MinPollRate
	}
	return apiCallRate
}
