package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"time"

	"github.com/garti1654/bike-analyzer-v3/analyzer"
	"github.com/garti1654/bike-analyzer-v3/storage"
)

//go:embed report.tmpl.html
var defaultTemplateSource string

// StationRow описує один рядок первинного набору в HTML-таблиці.
type StationRow struct {
	Position int
	Bikes    int
	Category string
	IsEmpty  bool
}

// ReportView містить підготовлені та перевірені дані для html/template.
type ReportView struct {
	ReportTitle      string
	VariantID        int
	VariantName      string
	Subject          string
	Origin           string
	SeedLabel        string
	RunMode          string
	CollectedAt      string
	GeneratedAt      string
	Units            string
	StationCount     int
	TotalBikes       int
	MinBikes         int
	MaxBikes         int
	AverageFormatted string
	ZeroStations     int
	Categories       []analyzer.CategoryStat
	HasDuplicates    bool
	Duplicates       []analyzer.DuplicateStat
	Rows             []StationRow
}

// BuildView формує модель представлення з результату аналізу та метаданих набору.
func BuildView(
	net analyzer.StationNetwork,
	res analyzer.AnalysisReport,
	runMode string,
	origin string,
	seed *int64,
	collectedAt time.Time,
	generatedAt time.Time,
) ReportView {
	seedLabel := "не задано (випадкова генерація)"
	if seed != nil {
		seedLabel = fmt.Sprintf("seed = %d", *seed)
	}

	rawVals := net.Values()
	rows := make([]StationRow, len(rawVals))
	for i, v := range rawVals {
		rows[i] = StationRow{
			Position: i + 1,
			Bikes:    int(v),
			Category: classifyStation(int(v)),
			IsEmpty:  v == 0,
		}
	}

	cats := make([]analyzer.CategoryStat, len(res.Categories))
	copy(cats, res.Categories)

	dups := make([]analyzer.DuplicateStat, len(res.Duplicates))
	copy(dups, res.Duplicates)

	return ReportView{
		ReportTitle:      "Аналітичний звіт мережі міського велопрокату",
		VariantID:        storage.VariantID,
		VariantName:      storage.VariantName,
		Subject:          res.City,
		Origin:           origin,
		SeedLabel:        seedLabel,
		RunMode:          runMode,
		CollectedAt:      collectedAt.Format(time.RFC3339),
		GeneratedAt:      generatedAt.Format(time.RFC3339),
		Units:            storage.UnitsName,
		StationCount:     res.StationCount,
		TotalBikes:       res.TotalBikes,
		MinBikes:         int(res.MinBikes),
		MaxBikes:         int(res.MaxBikes),
		AverageFormatted: fmt.Sprintf("%.2f", res.AverageBikes),
		ZeroStations:     res.ZeroStations,
		Categories:       cats,
		HasDuplicates:    len(dups) > 0,
		Duplicates:       dups,
		Rows:             rows,
	}
}

func classifyStation(v int) string {
	switch {
	case v == 0:
		return "немає (0)"
	case v >= 1 && v <= 5:
		return "мало (1-5)"
	case v >= 6 && v <= 25:
		return "достатньо (6-25)"
	default:
		return "багато (>25)"
	}
}

// RenderDefault рендерить звіт за допомогою вбудованого перевіреного шаблону.
func RenderDefault(view ReportView) ([]byte, error) {
	return RenderWithTemplate(defaultTemplateSource, view)
}

// RenderWithTemplate виконує шаблон у пам'яті (bytes.Buffer) з missingkey=error.
func RenderWithTemplate(tmplSource string, view ReportView) ([]byte, error) {
	tmpl, err := template.New("report").Option("missingkey=error").Parse(tmplSource)
	if err != nil {
		return nil, fmt.Errorf("розбір HTML-шаблону: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, view); err != nil {
		return nil, fmt.Errorf("виконання HTML-шаблону: %w", err)
	}
	return buf.Bytes(), nil
}
