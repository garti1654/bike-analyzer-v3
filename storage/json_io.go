package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/garti1654/bike-analyzer-v3/analyzer"
)

const (
	SchemaVersion = "1.0"
	VariantID     = 12
	VariantName   = "Міський велопрокат"
	UnitsName     = "велосипедів на станції (шт.)"
	OriginSource  = "generator"
	MaxInputBytes = 1 << 20 // 1 MiB (1 048 576 байтів)
)

// DatasetDocument описує суворий JSON-контракт первинного набору даних.
type DatasetDocument struct {
	SchemaVersion string `json:"schemaVersion"`
	VariantID     int    `json:"variantId"`
	VariantName   string `json:"variantName"`
	Subject       string `json:"subject"`
	Units         string `json:"units"`
	Origin        string `json:"origin"`
	CollectedAt   string `json:"collectedAt"`
	Seed          *int64 `json:"seed,omitempty"`
	StationCount  *int   `json:"stationCount,omitempty"`
	Values        []int  `json:"values"`
}

// LoadedDataset містить перевірені предметні дані та метадані завантаженого JSON.
type LoadedDataset struct {
	Network     analyzer.StationNetwork
	CollectedAt time.Time
	Origin      string
	Seed        *int64
	Units       string
}

// BuildDocument формує структуру JSON-документа з перевіреної моделі мережі.
func BuildDocument(net analyzer.StationNetwork, collectedAt time.Time, hasSeed bool, seed int64) DatasetDocument {
	raw := net.Values()
	ints := make([]int, len(raw))
	for i, v := range raw {
		ints[i] = int(v)
	}
	count := len(ints)

	var seedPtr *int64
	if hasSeed {
		s := seed
		seedPtr = &s
	}

	return DatasetDocument{
		SchemaVersion: SchemaVersion,
		VariantID:     VariantID,
		VariantName:   VariantName,
		Subject:       net.City(),
		Units:         UnitsName,
		Origin:        OriginSource,
		CollectedAt:   collectedAt.Format(time.RFC3339),
		Seed:          seedPtr,
		StationCount:  &count,
		Values:        ints,
	}
}

// MarshalDocument серіалізує набір у форматований JSON у пам'яті.
func MarshalDocument(doc DatasetDocument) ([]byte, error) {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("серіалізація JSON: %w", err)
	}
	return append(data, '\n'), nil
}

// LoadFromReader читає JSON з обмеженням 1 МіВ, відхиляє зайві поля/документи
// та повторно валідує предметну модель через analyzer.NewStationNetwork.
func LoadFromReader(r io.Reader) (LoadedDataset, error) {
	raw, err := io.ReadAll(io.LimitReader(r, MaxInputBytes+1))
	if err != nil {
		return LoadedDataset{}, fmt.Errorf("читання вхідного потоку: %w", err)
	}
	if len(raw) > MaxInputBytes {
		return LoadedDataset{}, fmt.Errorf("розмір файла перевищує ліміт %d байтів (1 МіВ)", MaxInputBytes)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return LoadedDataset{}, errors.New("JSON-файл порожній")
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	var doc DatasetDocument
	if err := dec.Decode(&doc); err != nil {
		return LoadedDataset{}, fmt.Errorf("декодування JSON: %w", err)
	}

	// Перевірка відсутності другого JSON-документа чи стороннього тексту після першого об'єкта.
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return LoadedDataset{}, errors.New("після JSON-об'єкта дозволено лише пробіли; виявлено другий документ або зайвий текст")
	}

	if doc.SchemaVersion != SchemaVersion {
		return LoadedDataset{}, fmt.Errorf("непідтримувана версія схеми %q (очікується %q)", doc.SchemaVersion, SchemaVersion)
	}
	if doc.VariantID != VariantID {
		return LoadedDataset{}, fmt.Errorf("чужий ідентифікатор варіанта %d (очікується %d — %s)", doc.VariantID, VariantID, VariantName)
	}
	if strings.TrimSpace(doc.VariantName) != VariantName {
		return LoadedDataset{}, fmt.Errorf("невідповідна назва варіанта %q", doc.VariantName)
	}
	if strings.TrimSpace(doc.Units) == "" {
		return LoadedDataset{}, errors.New("одиниці вимірювання (units) мають бути вказані")
	}
	if doc.Origin != OriginSource {
		return LoadedDataset{}, fmt.Errorf("некоректне походження набору %q (очікується %q)", doc.Origin, OriginSource)
	}
	if strings.TrimSpace(doc.CollectedAt) == "" {
		return LoadedDataset{}, errors.New("відсутній час отримання набору (collectedAt)")
	}
	collectedAt, err := time.Parse(time.RFC3339, doc.CollectedAt)
	if err != nil {
		return LoadedDataset{}, fmt.Errorf("час отримання набору має відповідати RFC 3339 із часовим поясом: %w", err)
	}
	if doc.Values == nil {
		return LoadedDataset{}, errors.New("відсутнє обов'язкове поле values")
	}
	if doc.StationCount != nil && *doc.StationCount != len(doc.Values) {
		return LoadedDataset{}, fmt.Errorf("невідповідність stationCount (%d) фактичній довжині values (%d)", *doc.StationCount, len(doc.Values))
	}

	net, err := analyzer.NewStationNetwork(doc.Subject, doc.Values)
	if err != nil {
		return LoadedDataset{}, fmt.Errorf("порушення предметних правил у JSON: %w", err)
	}

	var seedCopy *int64
	if doc.Seed != nil {
		s := *doc.Seed
		seedCopy = &s
	}

	return LoadedDataset{
		Network:     net,
		CollectedAt: collectedAt,
		Origin:      doc.Origin,
		Seed:        seedCopy,
		Units:       doc.Units,
	}, nil
}

// LoadFromFile відкриває файл і завантажує набір даних.
func LoadFromFile(path string) (LoadedDataset, error) {
	info, err := os.Stat(path)
	if err != nil {
		return LoadedDataset{}, fmt.Errorf("не вдалося відкрити файл %q: %w", path, err)
	}
	if info.IsDir() {
		return LoadedDataset{}, fmt.Errorf("шлях %q вказує на каталог, а не на файл", path)
	}

	f, err := os.Open(path)
	if err != nil {
		return LoadedDataset{}, fmt.Errorf("відкриття файла %q: %w", path, err)
	}
	ds, readErr := LoadFromReader(f)
	if closeErr := f.Close(); readErr != nil || closeErr != nil {
		return LoadedDataset{}, errors.Join(readErr, closeErr)
	}
	return ds, nil
}

// WriteNewFile створює новий файл за допомогою os.O_EXCL без перезапису наявного.
// Батьківські каталоги не створюються. У разі помилки запису новий неповний файл видаляється.
func WriteNewFile(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("створення файла %q: %w", path, err)
	}

	n, writeErr := f.Write(content)
	if writeErr == nil && n != len(content) {
		writeErr = io.ErrShortWrite
	}
	closeErr := f.Close()

	if err := errors.Join(writeErr, closeErr); err != nil {
		if rmErr := os.Remove(path); rmErr != nil {
			return fmt.Errorf("запис у %q: %w (додатково не вдалося прибрати неповний файл: %v)", path, err, rmErr)
		}
		return fmt.Errorf("запис у %q (неповний файл прибрано): %w", path, err)
	}
	return nil
}
