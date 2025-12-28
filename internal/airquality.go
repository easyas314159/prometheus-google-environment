package internal

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/url"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/sirupsen/logrus"
)

type (
	AirQualityCollector struct {
		*API
		Station

		UniversalAQI bool
		LocalAQI     bool
		// CustomLocalAQIs []CustomLocalAQI

		conditions airQualityResponse
	}

	// CustomLocalAQI struct {
	// 	RegionCode string `json:"regionCode" mapstructure:"region-code"`
	// 	AQI        string `json:"aqi" mapstructure:"aqi"`
	// }

	airQualityRequest struct {
		UniversalAQI bool `json:"universalAqi"`

		Location struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"location"`

		ExtraComputations []string `json:"extraComputations,omitempty"`
		// CustomLocalAQIs   []CustomLocalAQI `json:"customLocalAqis,omitempty"`

		Language string `json:"languageCode,omitempty"`
	}

	airQualityResponse struct {
		DateTime   string `json:"dateTime"`
		RegionCode string `json:"regionCode"`

		Indexes []struct {
			Code              string `json:"code"`
			DisplayName       string `json:"displayName"`
			AQIDisplay        string `json:"aqiDisplay"`
			Color             Color  `json:"color"`
			Category          string `json:"category"`
			DominantPollutant string `json:"dominantPollutant"`
			AQI               int    `json:"aqi"`
		} `json:"indexes"`

		Pollutants []struct {
			Code        string `json:"code"`
			DisplayName string `json:"displayName"`
			FullName    string `json:"fullName"`

			Concentration struct {
				Units string  `json:"units"`
				Value float64 `json:"value"`
			} `json:"concentration"`

			AdditionalInfo struct {
				Sources string `json:"sources"`
				Effects string `json:"effects"`
			} `json:"additionalInfo"`
		} `json:"pollutants"`

		HealthRecommendations struct {
			GeneralPopulation      string `json:"generalPopulation"`
			Elderly                string `json:"elderly"`
			LungDiseasePopulation  string `json:"lungDiseasePopulation"`
			HeartDiseasePopulation string `json:"heartDiseasePopulation"`
			Athletes               string `json:"athletes"`
			PregnantWomen          string `json:"pregnantWomen"`
			Children               string `json:"children"`
		} `json:"healthRecommendations"`
	}
)

var (
	descAQI = prometheus.NewDesc(
		"googlemaps_airquality_aqi",
		"Air Quality Index",
		[]string{"station", "aqi"}, nil,
	)

	descDominantPollutant = prometheus.NewDesc(
		"googlemaps_airquality_dominant_pollutant",
		"Dominant Pollutant",
		[]string{"station", "aqi", "pollutant"}, nil,
	)

	descPollutant = prometheus.NewDesc(
		"googlemaps_airquality_pollutant",
		"Pollutant",
		[]string{"station", "pollutant", "units"}, nil,
	)

	descEPAAQI = prometheus.NewDesc(
		"us_epa_aqi",
		"Pollutant",
		[]string{"station", "pollutant"}, nil,
	)

	units = map[string]string{
		"PARTS_PER_BILLION":          "ppb",
		"MICROGRAMS_PER_CUBIC_METER": "\u03BC/m\u00B3",
	}
)

func (c *AirQualityCollector) Describe(ch chan<- *prometheus.Desc) {
	prometheus.DescribeByCollect(c, ch)
}

func (c *AirQualityCollector) Collect(ch chan<- prometheus.Metric) {
	if c.API.CanCall() {
		defer c.API.NextCall()

		endpoint, err := url.Parse("https://airquality.googleapis.com/v1/currentConditions:lookup")
		if err != nil {
			panic(err)
		}

		q := endpoint.Query()
		q.Add("key", c.API.key)
		endpoint.RawQuery = q.Encode()

		aq := airQualityRequest{
			UniversalAQI: c.UniversalAQI,
			ExtraComputations: []string{
				DOMINANT_POLLUTANT_CONCENTRATION,
				POLLUTANT_CONCENTRATION,
			},
			// CustomLocalAQIs: c.CustomLocalAQIs,
		}
		aq.Location.Latitude = c.Latitude
		aq.Location.Longitude = c.Longitude

		if c.LocalAQI {
			aq.ExtraComputations = append(aq.ExtraComputations, LOCAL_AQI)
		}

		payload, err := json.Marshal(aq)
		if err != nil {
			logrus.
				WithField("subsystem", "air-quality").
				Errorf("json.Marshal: %v", err)
			return
		}

		// TODO: {KL} Need the global context here
		rsp, err := c.API.client.Post(endpoint.String(), "application/json", bytes.NewBuffer(payload))
		if err != nil {
			logrus.
				WithField("subsystem", "air-quality").
				Errorf("http.Post: %v", err)
			return
		}
		defer rsp.Body.Close()

		if rsp.StatusCode != 200 {
			body, _ := io.ReadAll(rsp.Body)
			logrus.
				WithField("subsystem", "air-quality").
				Errorf("status %d: %s", rsp.StatusCode, string(body))
			return
		}

		dec := json.NewDecoder(rsp.Body)
		if err := dec.Decode(&c.conditions); err != nil {
			logrus.
				WithField("subsystem", "air-quality").
				Errorf("json.Decode: %v", err)
			return
		}
	}

	metrics := []prometheus.Metric{}

	for _, aqi := range c.conditions.Indexes {
		metrics = append(
			metrics,
			c.Gauge(descAQI, float64(aqi.AQI), aqi.Code),
			c.Gauge(descDominantPollutant, 1.0, aqi.Code, aqi.DominantPollutant),
		)
	}

	for _, pollutant := range c.conditions.Pollutants {
		unit, ok := units[pollutant.Concentration.Units]
		if !ok {
			unit = "unknown"
		}
		if pollutant.Concentration.Value > 0 {
			metrics = append(metrics, c.Gauge(descPollutant, pollutant.Concentration.Value, pollutant.Code, unit))

			usEPA, ok := lutUSAQIBreakpoints[pollutant.Code]
			if ok {
				value := pollutant.Concentration.Value
				// The EPA uses ppm for the O3 and CO components of the AQI
				if pollutant.Code == "o3" || pollutant.Code == "co" {
					value /= 1000.0
				}
				pAQI := math.Round(usEPA.AQI(value))
				metrics = append(metrics, c.Gauge(descEPAAQI, pAQI, pollutant.Code))
			}
		}
	}

	for _, metric := range metrics {
		ch <- metric
	}
}

type (
	usAQIBreakpoints struct {
		Trunc       float64
		Breakpoints []usAQIBreakpoint
	}
	usAQIBreakpoint struct {
		BP, AQI float64
	}
)

var (
	// https://document.airnow.gov/technical-assistance-document-for-the-reporting-of-daily-air-quailty.pdf
	lutUSAQIBreakpoints = map[string]usAQIBreakpoints{
		"o3": {1000, []usAQIBreakpoint{
			{0.000, 0},
			{0.054, 50},
			{0.070, 100},
			{0.085, 150},
			{0.105, 200},
			{0.200, 300},
			{0.604, 500},
		}},
		"pm25": {10, []usAQIBreakpoint{
			{0.0, 0},
			{9.0, 50},
			{35.4, 100},
			{55.4, 150},
			{125.4, 200},
			{225.4, 300},
			{325.4, 500},
		}},
		"pm10": {1, []usAQIBreakpoint{
			{0, 0},
			{54, 50},
			{154, 100},
			{254, 150},
			{354, 200},
			{424, 300},
			{604, 500},
		}},
		"co": {10, []usAQIBreakpoint{
			{0.0, 0},
			{4.4, 50},
			{9.4, 100},
			{12.4, 150},
			{15.4, 200},
			{30.4, 300},
			{50.4, 500},
		}},
		"so2": {1, []usAQIBreakpoint{
			{0, 0},
			{35, 50},
			{75, 100},
			{185, 150},
			{304, 200},
			{604, 300},
			{1004, 500},
		}},
		"no2": {1, []usAQIBreakpoint{
			{0, 0},
			{53, 50},
			{100, 100},
			{360, 150},
			{649, 200},
			{1249, 300},
			{2049, 500},
		}},
	}
)

func remap(x, fromLo, fromHi, toLo, toHi float64) float64 {
	return (toHi-toLo)*(x-fromLo)/(fromHi-fromLo) + toLo
}

func (bp *usAQIBreakpoints) AQI(conc float64) float64 {
	if bp.Trunc > 0 {
		conc = math.Trunc(conc*bp.Trunc) / bp.Trunc
	}

	N := len(bp.Breakpoints)
	if N < 2 {
		return 0.0
	}
	for n := 1; n < N; n++ {
		if bp.Breakpoints[n].BP < conc {
			continue
		}

		return remap(
			conc,
			bp.Breakpoints[n-1].BP, bp.Breakpoints[n].BP,
			bp.Breakpoints[n-1].AQI, bp.Breakpoints[n].AQI,
		)
	}
	return remap(
		conc,
		bp.Breakpoints[N-2].BP, bp.Breakpoints[N-1].BP,
		bp.Breakpoints[N-2].AQI, bp.Breakpoints[N-1].AQI,
	)
}
