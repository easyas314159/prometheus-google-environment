package internal

import (
	"net/http"
	"time"
)

type (
	API struct {
		key    string
		client *http.Client

		callRate  time.Duration
		nextQuery time.Time
	}

	APIOpt func(*API)
)

const (
	LOCAL_AQI                        = "LOCAL_AQI"
	HEALTH_RECOMMENDATIONS           = "HEALTH_RECOMMENDATIONS"
	POLLUTANT_ADDITIONAL_INFO        = "POLLUTANT_ADDITIONAL_INFO"
	DOMINANT_POLLUTANT_CONCENTRATION = "DOMINANT_POLLUTANT_CONCENTRATION"
	POLLUTANT_CONCENTRATION          = "POLLUTANT_CONCENTRATION"
)

func WithCallRate(callRate time.Duration) APIOpt {
	return func(api *API) {
		api.callRate = callRate
	}
}

func WithHttpClient(c *http.Client) APIOpt {
	return func(api *API) {
		api.client = c
	}
}

func NewAPI(key string, opts ...APIOpt) *API {
	api := &API{
		key:    key,
		client: http.DefaultClient,
	}
	for _, opt := range opts {
		opt(api)
	}

	return api
}

func (api *API) CanCall() bool {
	return time.Now().After(api.nextQuery)
}

func (api *API) NextCall() {
	api.nextQuery = time.Now().Add(api.callRate)
}
