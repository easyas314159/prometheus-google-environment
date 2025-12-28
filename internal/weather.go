package internal

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/sirupsen/logrus"
)

type (
	WeatherCollector struct {
		*API
		Station

		conditions weatherResponse
	}

	localizedText struct {
		Text         string `json:"text"`
		LanguageCode string `json:"languageCode"`
	}
	temperature struct {
		Unit    string  `json:"unit"`
		Degrees float64 `json:"degrees"`
	}
	quantitativePrecipitationForecast struct {
		Unit     string  `json:"unit"`
		Quantity float64 `json:"quantity"`
	}
	windSpeed struct {
		Unit  string  `json:"unit"`
		Value float64 `json:"value"`
	}

	weatherResponse struct {
		CurrentTime string `json:"currentTime"`
		TimeZone    struct {
			ID      string `json:"id"`
			Version string `json:"version"`
		} `json:"timeZone"`

		WeatherCondition struct {
			IconBaseUri string        `json:"iconBaseUri"`
			Description localizedText `json:"description"`
			Type        string        `json:"type"`
		} `json:"weatherCondition"`

		Temperature          temperature `json:"temperature"`
		FeelsLikeTemperature temperature `json:"feelsLikeTemperature"`
		DewPoint             temperature `json:"dewPoint"`
		HeatIndex            temperature `json:"heatIndex"`
		WindChill            temperature `json:"windChill"`

		Precipitation struct {
			Probability struct {
				Type    string `json:"type"`
				Percent int    `json:"percent"`
			} `json:"probability"`
			QPF quantitativePrecipitationForecast `json:"qpf"`
		} `json:"precipitation"`

		AirPressure struct {
			MeanSeaLevelMillibars float64 `json:"meanSeaLevelMillibars"`
		} `json:"airPressure"`

		Wind struct {
			Direction struct {
				Cardinal string `json:"cardinal"`
				Degrees  int    `json:"degrees"`
			} `json:"direction"`
			Speed windSpeed `json:"speed"`
			Gust  windSpeed `json:"gust"`
		} `json:"wind"`

		Visibility struct {
			Unit     string  `json:"unit"`
			Distance float64 `json:"distance"`
		} `json:"visibility"`

		CurrentConditionsHistory struct {
			TemperatureChange temperature `json:"temperatureChange"`
			MaxTemperature    temperature `json:"maxTemperature"`
			MinTemperature    temperature `json:"minTemperature"`

			QPF quantitativePrecipitationForecast `json:"qpf"`
		} `json:"currentConditionsHistory"`

		IsDaytime               bool `json:"isDaytime"`
		RelativeHumidity        int  `json:"relativeHumidity"`
		UVIndex                 int  `json:"uvIndex"`
		ThunderstormProbability int  `json:"thunderstormProbability"`
		CloudCover              int  `json:"cloudCover"`
	}
)

var (
	descWeatherCondition = prometheus.NewDesc(
		"googlemaps_weather_condition",
		"Weather condition",
		[]string{"station", "type"}, nil,
	)

	descTemperature = prometheus.NewDesc(
		"googlemaps_weather_temperature",
		"Temperature",
		[]string{"station", "unit"}, nil,
	)
	descFeelsLike = prometheus.NewDesc(
		"googlemaps_weather_feels_like",
		"Feels like temperature",
		[]string{"station", "unit"}, nil,
	)
	descDewPoint = prometheus.NewDesc(
		"googlemaps_weather_dew_point",
		"Dew point temperature",
		[]string{"station", "unit"}, nil,
	)
	descHeatIndex = prometheus.NewDesc(
		"googlemaps_weather_heat_index",
		"Heat index temperature",
		[]string{"station", "unit"}, nil,
	)
	descWindChill = prometheus.NewDesc(
		"googlemaps_weather_wind_chill",
		"Wind chill temperature",
		[]string{"station", "unit"}, nil,
	)
	descWetBulb = prometheus.NewDesc(
		"googlemaps_weather_wet_bulb",
		"Wet bulb temperature",
		[]string{"station", "unit"}, nil,
	)

	descPrecipitationProbability = prometheus.NewDesc(
		"googlemaps_weather_precipitation_probability",
		"Precipitation probability",
		[]string{"station", "type"}, nil,
	)
	descPrecipitationQuantity = prometheus.NewDesc(
		"googlemaps_weather_precipitation_quantity",
		"Precipitation quantity",
		[]string{"station", "unit"}, nil,
	)

	descAirPressure = prometheus.NewDesc(
		"googlemaps_weather_air_pressure",
		"Air pressue",
		[]string{"station"}, nil,
	)

	descWindCardinal = prometheus.NewDesc(
		"googlemaps_weather_wind_cardinal",
		"Wind cardinal",
		[]string{"station", "cardinal"}, nil,
	)
	descWindDirection = prometheus.NewDesc(
		"googlemaps_weather_wind_direction",
		"Wind direction",
		[]string{"station"}, nil,
	)
	descWindSpeed = prometheus.NewDesc(
		"googlemaps_weather_wind_speed",
		"Wind speed",
		[]string{"station", "unit"}, nil,
	)
	descWindGust = prometheus.NewDesc(
		"googlemaps_weather_wind_gust",
		"Wind gust",
		[]string{"station", "unit"}, nil,
	)

	descVisibility = prometheus.NewDesc(
		"googlemaps_weather_visibility",
		"Visibility",
		[]string{"station", "unit"}, nil,
	)

	descRelativeHumidity = prometheus.NewDesc(
		"googlemaps_weather_relative_humidity",
		"Relative humidity",
		[]string{"station"}, nil,
	)
	descUVIndex = prometheus.NewDesc(
		"googlemaps_weather_uv_index",
		"UV index",
		[]string{"station"}, nil,
	)
	descThunderstormProbability = prometheus.NewDesc(
		"googlemaps_weather_thunderstorm_probability",
		"Thunderstorm probability",
		[]string{"station"}, nil,
	)
	descCloudCover = prometheus.NewDesc(
		"googlemaps_weather_cloud_cover",
		"Cloud cover",
		[]string{"station"}, nil,
	)
)

func (c *WeatherCollector) Describe(ch chan<- *prometheus.Desc) {
	prometheus.DescribeByCollect(c, ch)
}

func (c *WeatherCollector) Collect(ch chan<- prometheus.Metric) {
	if c.API.CanCall() {
		defer c.API.NextCall()

		endpoint, err := url.Parse("https://weather.googleapis.com/v1/currentConditions:lookup")
		if err != nil {
			panic(err)
		}

		q := endpoint.Query()
		q.Add("key", c.API.key)
		q.Add("location.latitude", fmt.Sprintf("%f", c.Latitude))
		q.Add("location.longitude", fmt.Sprintf("%f", c.Longitude))
		q.Add("unitsSystem", "METRIC")
		endpoint.RawQuery = q.Encode()

		// TODO: {KL} Need the global context here
		rsp, err := c.API.client.Get(endpoint.String())
		if err != nil {
			logrus.Error(err)
			return
		}
		defer rsp.Body.Close()

		if rsp.StatusCode != 200 {
			logrus.Errorf("status %d", rsp.StatusCode)
			return
		}

		dec := json.NewDecoder(rsp.Body)
		if err := dec.Decode(&c.conditions); err != nil {
			logrus.Error(err)
			return
		}
	}

	metrics := []prometheus.Metric{
		c.Gauge(descWeatherCondition, 1.0, c.conditions.WeatherCondition.Type),

		c.Gauge(descTemperature, c.conditions.Temperature.Degrees, c.conditions.Temperature.Unit),
		c.Gauge(descFeelsLike, c.conditions.FeelsLikeTemperature.Degrees, c.conditions.FeelsLikeTemperature.Unit),
		c.Gauge(descDewPoint, c.conditions.DewPoint.Degrees, c.conditions.DewPoint.Unit),
		c.Gauge(descHeatIndex, c.conditions.HeatIndex.Degrees, c.conditions.HeatIndex.Unit),
		c.Gauge(descWindChill, c.conditions.WindChill.Degrees, c.conditions.WindChill.Unit),

		c.Gauge(descAirPressure, c.conditions.AirPressure.MeanSeaLevelMillibars),

		c.Gauge(descWindCardinal, 1.0, c.conditions.Wind.Direction.Cardinal),
		c.Gauge(descWindDirection, float64(c.conditions.Wind.Direction.Degrees)),
		c.Gauge(descWindSpeed, c.conditions.Wind.Speed.Value, c.conditions.Wind.Speed.Unit),
		c.Gauge(descWindGust, c.conditions.Wind.Gust.Value, c.conditions.Wind.Gust.Unit),

		c.Gauge(descVisibility, c.conditions.Visibility.Distance, c.conditions.Visibility.Unit),

		// TODO: {KL} Condition history

		c.Gauge(descRelativeHumidity, float64(c.conditions.RelativeHumidity)),
		c.Gauge(descUVIndex, float64(c.conditions.UVIndex)),
		c.Gauge(descCloudCover, float64(c.conditions.CloudCover)),
	}

	wetBulb := c.conditions.Temperature.Degrees
	switch c.conditions.Temperature.Unit {
	case "FAHRENHEIT":
		wetBulb = 5 * (wetBulb - 32) / 9
		fallthrough
	case "CELSIUS":
		wetBulb = CalculateWetBulbTemperature(
			wetBulb,
			float64(c.conditions.RelativeHumidity),
		)
	}

	switch c.conditions.Temperature.Unit {
	case "FAHRENHEIT":
		wetBulb = 9*wetBulb/5 + 32
		fallthrough
	case "CELSIUS":
		metrics = append(metrics, c.Gauge(descWetBulb,
			wetBulb,
			c.conditions.Temperature.Unit,
		))
	}

	if c.conditions.Precipitation.Probability.Percent > 0 {
		metrics = append(metrics, c.Gauge(descPrecipitationProbability, float64(c.conditions.Precipitation.Probability.Percent), c.conditions.Precipitation.Probability.Type))
	}
	if c.conditions.Precipitation.QPF.Quantity > 0 {
		metrics = append(metrics, c.Gauge(descPrecipitationQuantity, c.conditions.Precipitation.QPF.Quantity, c.conditions.Precipitation.QPF.Unit))
	}
	if c.conditions.ThunderstormProbability > 0 {
		metrics = append(metrics, c.Gauge(descThunderstormProbability, float64(c.conditions.ThunderstormProbability)))
	}

	for _, metric := range metrics {
		ch <- metric
	}
}

func CalculateWetBulbTemperature(t, rh float64) float64 {
	// Using formula from here: https://perryweather.com/2020/04/01/what-is-wbgt-and-how-do-you-calculate-it/
	return t*math.Atan(0.151977*math.Sqrt(rh+8.313659)) + math.Atan(t+rh) - math.Atan(rh-1.676331) + 0.00391838*math.Pow(rh, 1.5)*math.Atan(0.023101*rh) - 4.686035
}
