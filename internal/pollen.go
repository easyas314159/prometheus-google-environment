package internal

import (
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/sirupsen/logrus"
)

type (
	PollenCollector struct {
		*API
		Station

		conditions pollenResponse
	}

	pollenResponse struct {
		RegionCode string `json:"regionCode"`
		DailyInfo  []struct {
			Date struct {
				Year  int `json:"year"`
				Month int `json:"month"`
				Day   int `json:"day"`
			} `json:"date"`

			PollenTypeInfo []struct {
				Code        string `json:"code"`
				DisplayName string `json:"displayName"`
				IndexInfo   struct {
					Code             string `json:"code"`
					DisplayName      string `json:"displayName"`
					Category         string `json:"category"`
					IndexDescription string `json:"indexDescription"`
					Color            Color  `json:"color"`
					Value            int    `json:"value"`
				} `json:"indexInfo"`
				HealthRecommendations []string `json:"healthRecommendations"`
				InSeason              bool     `json:"inSeason"`
			} `json:"pollenTypeInfo"`

			PlantInfo []struct {
				Code        string `json:"code"`
				DisplayName string `json:"displayName"`
				IndexInfo   struct {
					Code             string `json:"code"`
					DisplayName      string `json:"displayName"`
					Category         string `json:"category"`
					IndexDescription string `json:"indexDescription"`
					Color            Color  `json:"color"`
					Value            int    `json:"value"`
				} `json:"indexInfo"`
				PlantDescription struct {
					Type           string `json:"type"`
					Family         string `json:"family"`
					Season         string `json:"season"`
					SpecialColors  string `json:"specialColors"`
					SpecialShapes  string `json:"specialShapes"`
					CrossReaction  string `json:"crossReaction"`
					Picture        string `json:"picture"`
					PictureCloseup string `json:"pictureCloseup"`
				} `json:"plantDescription"`
				InSeason bool `json:"inSeason"`
			} `json:"plantInfo"`
		} `json:"dailyInfo"`
		NextPageToken string `json:"nextPageToken"`
	}
)

var (
	descPollenIndex = prometheus.NewDesc(
		"googlemaps_pollen_index",
		"Pollen Index",
		[]string{"station", "code"}, nil,
	)
	descInSeason = prometheus.NewDesc(
		"googlemaps_pollen_in_season",
		"Pollen In Season",
		[]string{"station", "code"}, nil,
	)
)

func (c *PollenCollector) Describe(ch chan<- *prometheus.Desc) {
	prometheus.DescribeByCollect(c, ch)
}

func (c *PollenCollector) Collect(ch chan<- prometheus.Metric) {
	if c.API.CanCall() {
		defer c.API.NextCall()

		endpoint, err := url.Parse("https://pollen.googleapis.com/v1/forecast:lookup")
		if err != nil {
			panic(err)
		}

		q := endpoint.Query()
		q.Add("key", c.API.key)
		q.Add("location.latitude", fmt.Sprintf("%f", c.Latitude))
		q.Add("location.longitude", fmt.Sprintf("%f", c.Longitude))
		q.Add("days", "1")
		q.Add("pageSize", "5")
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

	metrics := []prometheus.Metric{}

	today := c.conditions.DailyInfo[0]
	for _, pollen := range today.PollenTypeInfo {
		if pollen.IndexInfo.Value > 0 {
			metrics = append(
				metrics,
				c.Gauge(descPollenIndex, float64(pollen.IndexInfo.Value), pollen.DisplayName),
			)
		}
		if pollen.InSeason {
			metrics = append(
				metrics,
				c.Gauge(descInSeason, 1.0, pollen.DisplayName),
			)
		}
	}

	for _, plant := range today.PlantInfo {
		if plant.IndexInfo.Value > 0 {
			metrics = append(
				metrics,
				c.Gauge(descPollenIndex, float64(plant.IndexInfo.Value), plant.DisplayName),
			)
		}

		if plant.InSeason {
			metrics = append(
				metrics,
				c.Gauge(descInSeason, 1.0, plant.DisplayName),
			)
		}
	}

	for _, metric := range metrics {
		ch <- metric
	}
}
