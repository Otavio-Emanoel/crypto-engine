package currency

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
)

type DollarApiResponse struct {
	USDBRL struct {
		Code       string `json:"code"`
		Codein     string `json:"codein"`
		Name       string `json:"name"`
		High       string `json:"high"`
		Low        string `json:"low"`
		VarBid     string `json:"varBid"`
		PctChange  string `json:"pctChange"`
		Bid        string `json:"bid"`
		Ask        string `json:"ask"`
		Timestamp  string `json:"timestamp"`
		CreateDate string `json:"create_date"`
	} `json:"USDBRL"`
}

func CurrentDollar() (float64, error) {
	url := "https://economia.awesomeapi.com.br/last/USD-BRL"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0.0, err
	}

	apiKey := os.Getenv("AWESOME_API_KEY")
	if apiKey != "" {
		req.Header.Set("x-api-key", apiKey)
	}

	client := &http.Client{Timeout: 3 * time.Second}

	resp, err := client.Do(req)
	if err != nil {
		return 0.0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0.0, errors.New("requisição falhou com status: " + resp.Status)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0.0, err
	}

	var response DollarApiResponse
	err = json.Unmarshal(respBody, &response)
	if err != nil {
		return 0.0, err
	}

	return pkg.ParseFloat64(response.USDBRL.Bid), nil
}
