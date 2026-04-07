package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultWeatherAPIBaseURL = "https://wttr.in"

type WeatherAPIClient struct {
	baseURL    string
	httpClient *http.Client
}

type WeatherResponse struct {
	Location    string  `json:"location"`
	Temperature float64 `json:"temperature_c"`
	Condition   string  `json:"condition"`
	Humidity    int     `json:"humidity_percent"`
	WindSpeed   float64 `json:"wind_kmph"`
}

type wttrResponse struct {
	CurrentCondition []struct {
		TempC         string `json:"temp_C"`
		Humidity      string `json:"humidity"`
		WindspeedKmph string `json:"windspeedKmph"`
		WeatherDesc   []struct {
			Value string `json:"value"`
		} `json:"weatherDesc"`
	} `json:"current_condition"`
	NearestArea []struct {
		AreaName []struct {
			Value string `json:"value"`
		} `json:"areaName"`
	} `json:"nearest_area"`
}

func NewWeatherAPIClient() *WeatherAPIClient {
	return &WeatherAPIClient{
		baseURL: defaultWeatherAPIBaseURL,
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *WeatherAPIClient) GetWeather(ctx context.Context, city string) (*WeatherResponse, error) {
	city = strings.TrimSpace(city)
	if city == "" {
		return nil, fmt.Errorf("city is empty")
	}

	apiURL := fmt.Sprintf("%s/%s?format=j1&lang=zh", strings.TrimRight(c.baseURL, "/"), url.PathEscape(city))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request failed: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("weather api status=%d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response failed: %w", err)
	}

	var wr wttrResponse
	if err := json.Unmarshal(body, &wr); err != nil {
		return nil, fmt.Errorf("json parse failed: %w", err)
	}
	if len(wr.CurrentCondition) == 0 {
		return nil, fmt.Errorf("no weather data")
	}

	cc := wr.CurrentCondition[0]
	temp, _ := strconv.ParseFloat(cc.TempC, 64)
	humidity, _ := strconv.Atoi(cc.Humidity)
	wind, _ := strconv.ParseFloat(cc.WindspeedKmph, 64)

	location := city
	if len(wr.NearestArea) > 0 && len(wr.NearestArea[0].AreaName) > 0 {
		if name := strings.TrimSpace(wr.NearestArea[0].AreaName[0].Value); name != "" {
			location = name
		}
	}

	condition := "未知"
	if len(cc.WeatherDesc) > 0 {
		if desc := strings.TrimSpace(cc.WeatherDesc[0].Value); desc != "" {
			condition = desc
		}
	}

	return &WeatherResponse{
		Location:    location,
		Temperature: temp,
		Condition:   condition,
		Humidity:    humidity,
		WindSpeed:   wind,
	}, nil
}
