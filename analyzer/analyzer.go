package analyzer

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	MinStations = 5
	MaxStations = 100
	MinBikes    = 0
	MaxBikes    = 80
	MaxCityLen  = 100
)

// BikeCount подає кількість доступних велосипедів на одній станції (шт.).
type BikeCount int

// StationNetwork зберігає перевірений набір даних мережі велопрокату міста.
type StationNetwork struct {
	city      string
	available []BikeCount
}

// CategoryStat описує кількість станцій у певній предметній категорії.
type CategoryStat struct {
	Name  string
	Count int
}

// DuplicateStat описує значення кількості велосипедів, що повторюється, та його частоту.
type DuplicateStat struct {
	Bikes BikeCount
	Count int
}

// AnalysisReport містить підсумкові результати аналізу мережі велопрокату.
type AnalysisReport struct {
	City         string
	StationCount int
	TotalBikes   int
	MinBikes     BikeCount
	MaxBikes     BikeCount
	AverageBikes float64
	Categories   []CategoryStat
	Duplicates   []DuplicateStat
	ZeroStations int
}

// NewStationNetwork перевіряє інваріанти предметної області та створює StationNetwork.
func NewStationNetwork(city string, raw []int) (StationNetwork, error) {
	cleanedCity := strings.TrimSpace(city)
	if cleanedCity == "" {
		return StationNetwork{}, fmt.Errorf("назва міста не може бути порожньою")
	}
	if utf8.RuneCountInString(cleanedCity) > MaxCityLen {
		return StationNetwork{}, fmt.Errorf("назва міста перевищує %d символів", MaxCityLen)
	}
	if len(raw) < MinStations || len(raw) > MaxStations {
		return StationNetwork{}, fmt.Errorf("кількість станцій має бути від %d до %d, отримано %d", MinStations, MaxStations, len(raw))
	}

	copied := make([]BikeCount, len(raw))
	for i, v := range raw {
		if v < MinBikes || v > MaxBikes {
			return StationNetwork{}, fmt.Errorf("значення на станції [%d] = %d виходить за допустимий діапазон %d–%d шт.", i, v, MinBikes, MaxBikes)
		}
		copied[i] = BikeCount(v)
	}

	return StationNetwork{
		city:      cleanedCity,
		available: copied,
	}, nil
}

// City повертає очищену назву міста.
func (sn StationNetwork) City() string {
	return sn.city
}

// Values повертає захисну копію значень доступних велосипедів по станціях.
func (sn StationNetwork) Values() []BikeCount {
	out := make([]BikeCount, len(sn.available))
	copy(out, sn.available)
	return out
}

// Analyze виконує статистичний аналіз, підрахунок категорій та пошук повторів.
func (sn StationNetwork) Analyze() AnalysisReport {
	if len(sn.available) == 0 {
		return AnalysisReport{City: sn.city}
	}

	sum, minVal, maxVal, avgVal := sn.calcStats()
	categories, zeroCount := sn.calcCategories()
	duplicates := sn.findDuplicates()

	return AnalysisReport{
		City:         sn.city,
		StationCount: len(sn.available),
		TotalBikes:   sum,
		MinBikes:     minVal,
		MaxBikes:     maxVal,
		AverageBikes: avgVal,
		Categories:   categories,
		Duplicates:   duplicates,
		ZeroStations: zeroCount,
	}
}

func (sn StationNetwork) calcStats() (int, BikeCount, BikeCount, float64) {
	sum := 0
	minVal := sn.available[0]
	maxVal := sn.available[0]

	for _, v := range sn.available {
		sum += int(v)
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}

	avg := float64(sum) / float64(len(sn.available))
	return sum, minVal, maxVal, avg
}

func (sn StationNetwork) calcCategories() ([]CategoryStat, int) {
	counts := map[string]int{
		"немає (0)":        0,
		"мало (1-5)":       0,
		"достатньо (6-25)": 0,
		"багато (>25)":     0,
	}

	for _, v := range sn.available {
		switch {
		case v == 0:
			counts["немає (0)"]++
		case v >= 1 && v <= 5:
			counts["мало (1-5)"]++
		case v >= 6 && v <= 25:
			counts["достатньо (6-25)"]++
		default:
			counts["багато (>25)"]++
		}
	}

	order := []string{
		"немає (0)",
		"мало (1-5)",
		"достатньо (6-25)",
		"багато (>25)",
	}

	res := make([]CategoryStat, 0, len(order))
	for _, name := range order {
		res = append(res, CategoryStat{
			Name:  name,
			Count: counts[name],
		})
	}

	return res, counts["немає (0)"]
}

func (sn StationNetwork) findDuplicates() []DuplicateStat {
	freq := make(map[BikeCount]int, len(sn.available))
	for _, v := range sn.available {
		freq[v]++
	}

	var duplicates []DuplicateStat
	seen := make(map[BikeCount]bool, len(freq))
	for _, v := range sn.available {
		if freq[v] > 1 && !seen[v] {
			duplicates = append(duplicates, DuplicateStat{
				Bikes: v,
				Count: freq[v],
			})
			seen[v] = true
		}
	}

	return duplicates
}
