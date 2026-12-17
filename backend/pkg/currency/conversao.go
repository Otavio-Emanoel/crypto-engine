package currency

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Otavio-Emanoel/crypto-engine/pkg"
	"github.com/valyala/fastjson"
)

type CurrencyService struct {
	ConversionRates map[string]float64
	apiKey          string
	exchangeApiKey  string
	lastUpdate      time.Time
}

var (
	instance *CurrencyService
	once     sync.Once
)

func GetCurrencyService() *CurrencyService {
	once.Do(func() {
		apiKey := os.Getenv("FREE_CURRENCY_API_KEY")
		exchangeApiKey := os.Getenv("EXCHANGERATE_API_KEY")
		if apiKey == "" && exchangeApiKey == "" {
			pkg.LogV("AVISO: FREE_CURRENCY_API_KEY e EXCHANGERATE_API_KEY não definidas. Usando taxas de conversão padrão.")
		}

		instance = &CurrencyService{
			ConversionRates: map[string]float64{
				"USD": 1.0,
				"BRL": 5.20,
				"EUR": 0.92,
			},
			apiKey:         apiKey,
			exchangeApiKey: exchangeApiKey,
			lastUpdate:     time.Time{},
		}
	})
	return instance
}

func (c *CurrencyService) shouldUpdateRates() bool {
	if len(c.ConversionRates) == 0 {
		return true
	}

	now := pkg.GetNowInSaoPaulo()
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return false
	}

	hour := now.Hour()
	if hour < 10 || hour >= 18 {
		return false
	}

	if now.Sub(c.lastUpdate) < 10*time.Minute {
		return false
	}

	return true
}

func (c *CurrencyService) FillConversionRates() error {
	if !c.shouldUpdateRates() {
		return nil
	}

	currenciesList := []string{"USD", "EUR", "BRL"}
	baseCurrency := "USD"

	if c.apiKey == "" && c.exchangeApiKey == "" {
		pkg.LogV("Sem API keys de conversão configuradas, usando taxas padrão")
		return nil
	}

	pkg.LogV("Fetching conversion rates from free currency API")
	err := c.fetchFromFreeCurrencyAPI(currenciesList, baseCurrency)
	if err != nil && c.exchangeApiKey != "" {
		return c.fetchFromExchangeRateAPI()
	}
	return err
}

func (c *CurrencyService) fetchFromFreeCurrencyAPI(currenciesList []string, baseCurrency string) error {
	baseURL := "https://api.freecurrencyapi.com/v1/latest"
	currencies := strings.Join(currenciesList, ",")

	reqURL := fmt.Sprintf("%s?apikey=%s&base_currency=%s&currencies=%s", baseURL, url.QueryEscape(c.apiKey), url.QueryEscape(baseCurrency), url.QueryEscape(currencies))

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return err
	}

	req.Header.Add("Content-Type", "application/json")

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("requisição falhou com status: " + resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var p fastjson.Parser
	value, err := p.Parse(string(body))
	if err != nil {
		return err
	}

	dataJson := value.Get("data")
	BRL := dataJson.GetFloat64("BRL")
	EUR := dataJson.GetFloat64("EUR")
	USD := dataJson.GetFloat64("USD")

	c.ConversionRates["BRL"] = BRL
	c.ConversionRates["EUR"] = EUR
	c.ConversionRates["USD"] = USD
	c.lastUpdate = time.Now()
	return nil
}

func (c *CurrencyService) fetchFromExchangeRateAPI() error {
	baseURL := fmt.Sprintf("https://v6.exchangerate-api.com/v6/%s/latest/USD", c.exchangeApiKey)

	req, err := http.NewRequest("GET", baseURL, nil)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("requisição falhou com status: " + resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var p fastjson.Parser
	value, err := p.Parse(string(body))
	if err != nil {
		return err
	}

	conversionRates := value.Get("conversion_rates")
	BRL := conversionRates.GetFloat64("BRL")
	EUR := conversionRates.GetFloat64("EUR")
	USD := conversionRates.GetFloat64("USD")

	c.ConversionRates["BRL"] = BRL
	c.ConversionRates["EUR"] = EUR
	c.ConversionRates["USD"] = USD
	c.lastUpdate = time.Now()
	return nil
}

func (c *CurrencyService) ConvertToUsd(value float64, currency string) (float64, error) {
	return ConvertToUSD(value, currency, c)
}

func ConvertToUSD(value float64, currency string, svc *CurrencyService) (float64, error) {
	rate, exists := svc.ConversionRates[currency]
	if !exists {
		return 0, errors.New("moeda não suportada")
	}

	convertedValue := value / rate
	return convertedValue, nil
}
