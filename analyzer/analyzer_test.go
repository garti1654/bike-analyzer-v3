package analyzer

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestNewStationNetwork(t *testing.T) {
	tests := []struct {
		name      string
		city      string
		raw       []int
		wantCity  string
		wantError bool
	}{
		{
			name:      "коректний набір з пробілами навколо назви міста",
			city:      "  Вінниця  ",
			raw:       []int{0, 5, 15, 25, 40},
			wantCity:  "Вінниця",
			wantError: false,
		},
		{
			name:      "порожня назва міста",
			city:      "   ",
			raw:       []int{1, 2, 3, 4, 5},
			wantError: true,
		},
		{
			name:      "надто довга назва міста (> 100 символів)",
			city:      strings.Repeat("А", 101),
			raw:       []int{1, 2, 3, 4, 5},
			wantError: true,
		},
		{
			name:      "недостатня кількість станцій (менше 5)",
			city:      "Київ",
			raw:       []int{10, 20, 30, 40},
			wantError: true,
		},
		{
			name:      "порожній зріз станцій",
			city:      "Київ",
			raw:       []int{},
			wantError: true,
		},
		{
			name:      "перевищено максимальну кількість станцій (> 100)",
			city:      "Львів",
			raw:       make([]int, 101),
			wantError: true,
		},
		{
			name:      "від'ємна кількість велосипедів (< 0)",
			city:      "Одеса",
			raw:       []int{10, -1, 15, 20, 25},
			wantError: true,
		},
		{
			name:      "кількість велосипедів перевищує максимум (> 80)",
			city:      "Дніпро",
			raw:       []int{10, 20, 81, 30, 40},
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewStationNetwork(tc.city, tc.raw)
			if tc.wantError {
				if err == nil {
					t.Fatalf("очікували помилку, але отримали nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("неочікувана помилка: %v", err)
			}
			if got.City() != tc.wantCity {
				t.Errorf("City() = %q, очікували %q", got.City(), tc.wantCity)
			}
		})
	}
}

func TestStationNetwork_DefensiveCopy(t *testing.T) {
	input := []int{5, 10, 15, 20, 25}
	net, err := NewStationNetwork("Вінниця", input)
	if err != nil {
		t.Fatalf("неочікувана помилка: %v", err)
	}

	input[0] = 77
	got := net.Values()
	if got[0] != 5 {
		t.Errorf("інваріант порушено: після зміни вхідного зрізу got[0] = %d, очікували 5", got[0])
	}

	got[1] = 66
	if net.Values()[1] != 10 {
		t.Errorf("інваріант порушено: після зміни зрізу з Values() отримали %d, очікували 10", net.Values()[1])
	}
}

func TestStationNetwork_Analyze(t *testing.T) {
	tests := []struct {
		name           string
		city           string
		values         []int
		wantCount      int
		wantSum        int
		wantMin        BikeCount
		wantMax        BikeCount
		wantAvg        float64
		wantCategories []CategoryStat
		wantDuplicates []DuplicateStat
		wantZero       int
	}{
		{
			name:      "статичний набір з повторами та всіма категоріями",
			city:      "Вінниця",
			values:    []int{0, 4, 12, 4, 30, 0},
			wantCount: 6,
			wantSum:   50,
			wantMin:   0,
			wantMax:   30,
			wantAvg:   50.0 / 6.0,
			wantCategories: []CategoryStat{
				{Name: "немає (0)", Count: 2},
				{Name: "мало (1-5)", Count: 2},
				{Name: "достатньо (6-25)", Count: 1},
				{Name: "багато (>25)", Count: 1},
			},
			wantDuplicates: []DuplicateStat{
				{Bikes: 0, Count: 2},
				{Bikes: 4, Count: 2},
			},
			wantZero: 2,
		},
		{
			name:      "граничні значення категорій (0, 1, 5, 6, 25, 26, 80)",
			city:      "Київ",
			values:    []int{0, 1, 5, 6, 25, 26, 80},
			wantCount: 7,
			wantSum:   143,
			wantMin:   0,
			wantMax:   80,
			wantAvg:   143.0 / 7.0,
			wantCategories: []CategoryStat{
				{Name: "немає (0)", Count: 1},
				{Name: "мало (1-5)", Count: 2},
				{Name: "достатньо (6-25)", Count: 2},
				{Name: "багато (>25)", Count: 2},
			},
			wantDuplicates: nil,
			wantZero:       1,
		},
		{
			name:      "набір без повторів і без порожніх станцій",
			city:      "Львів",
			values:    []int{2, 7, 14, 28, 50},
			wantCount: 5,
			wantSum:   101,
			wantMin:   2,
			wantMax:   50,
			wantAvg:   20.2,
			wantCategories: []CategoryStat{
				{Name: "немає (0)", Count: 0},
				{Name: "мало (1-5)", Count: 1},
				{Name: "достатньо (6-25)", Count: 2},
				{Name: "багато (>25)", Count: 2},
			},
			wantDuplicates: nil,
			wantZero:       0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			net, err := NewStationNetwork(tc.city, tc.values)
			if err != nil {
				t.Fatalf("неочікувана помилка створення: %v", err)
			}

			got := net.Analyze()

			if got.StationCount != tc.wantCount {
				t.Errorf("StationCount = %d, очікували %d", got.StationCount, tc.wantCount)
			}
			if got.TotalBikes != tc.wantSum {
				t.Errorf("TotalBikes = %d, очікували %d", got.TotalBikes, tc.wantSum)
			}
			if got.MinBikes != tc.wantMin {
				t.Errorf("MinBikes = %d, очікували %d", got.MinBikes, tc.wantMin)
			}
			if got.MaxBikes != tc.wantMax {
				t.Errorf("MaxBikes = %d, очікували %d", got.MaxBikes, tc.wantMax)
			}
			if math.Abs(got.AverageBikes-tc.wantAvg) > 1e-9 {
				t.Errorf("AverageBikes = %.6f, очікували %.6f", got.AverageBikes, tc.wantAvg)
			}
			if got.ZeroStations != tc.wantZero {
				t.Errorf("ZeroStations = %d, очікували %d", got.ZeroStations, tc.wantZero)
			}
			if !reflect.DeepEqual(got.Categories, tc.wantCategories) {
				t.Errorf("Categories = %+v, очікували %+v", got.Categories, tc.wantCategories)
			}
			if !reflect.DeepEqual(got.Duplicates, tc.wantDuplicates) {
				t.Errorf("Duplicates = %+v, очікували %+v", got.Duplicates, tc.wantDuplicates)
			}
		})
	}
}
