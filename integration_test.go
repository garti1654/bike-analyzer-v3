package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/garti1654/bike-analyzer-v3/analyzer"
	"github.com/garti1654/bike-analyzer-v3/report"
	"github.com/garti1654/bike-analyzer-v3/storage"
)

type spyGenerator struct {
	calls int
	data  []int
	err   error
}

func (s *spyGenerator) Generate(count int, subject string) ([]int, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	if len(s.data) > 0 {
		return s.data, nil
	}
	res := make([]int, count)
	for i := range res {
		res[i] = (i * 7) % 81
	}
	return res, nil
}

func (s *spyGenerator) GenerateWithSeed(count int, subject string, seed int64) ([]int, error) {
	return s.Generate(count, subject)
}

func TestOnlineToOfflineRoundTripAndZeroGeneratorCalls(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "dataset.json")
	htmlPath := filepath.Join(dir, "report-offline.html")

	fixedCollected := time.Date(2026, 12, 9, 10, 15, 0, 0, time.FixedZone("EET", 2*3600))
	fixedGenerated := time.Date(2026, 12, 9, 11, 30, 0, 0, time.UTC)

	spy := &spyGenerator{data: []int{0, 4, 12, 4, 30, 0}}
	var outOnline, errOnline bytes.Buffer

	code := run(
		[]string{"analyze", "--count", "6", "--subject", "Вінниця", "--seed", "0", "--save", jsonPath},
		&outOnline, &errOnline,
		appDeps{gen: spy, now: func() time.Time { return fixedCollected }},
	)
	if code != exitOK {
		t.Fatalf("online завершився з кодом %d: %s", code, errOnline.String())
	}
	if spy.calls != 1 {
		t.Fatalf("очікувався 1 виклик генератора в online, отримано %d", spy.calls)
	}

	// Запускаємо offline у новому процесі з окремим spy-генератором.
	offlineSpy := &spyGenerator{}
	var outOffline, errOffline bytes.Buffer

	code = run(
		[]string{"analyze", "--mode", "offline", "--input", jsonPath, "--report", htmlPath},
		&outOffline, &errOffline,
		appDeps{gen: offlineSpy, now: func() time.Time { return fixedGenerated }},
	)
	if code != exitOK {
		t.Fatalf("offline завершився з кодом %d: %s", code, errOffline.String())
	}
	if offlineSpy.calls != 0 {
		t.Fatalf("генератор НЕ повинен викликатися у режимі offline (викликів: %d)", offlineSpy.calls)
	}

	htmlBytes, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatalf("не вдалося прочитати створений HTML: %v", err)
	}
	htmlStr := string(htmlBytes)

	expectedSubstrings := []string{
		"Вінниця",
		"offline",
		"generator",
		"seed = 0",
		"2026-12-09T10:15:00&#43;02:00",
		"2026-12-09T11:30:00Z",
		"8.33", // середнє 50 / 6 = 8.33
	}
	for _, sub := range expectedSubstrings {
		if !strings.Contains(htmlStr, sub) {
			t.Errorf("у HTML-звіті відсутній очікуваний фрагмент %q", sub)
		}
	}
}

func TestOfflineDefaultInputPath(t *testing.T) {
	dir := t.TempDir()
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	net, _ := analyzer.NewStationNetwork("Київ", []int{5, 10, 15, 20, 25})
	doc := storage.BuildDocument(net, time.Now().UTC(), false, 0)
	raw, _ := storage.MarshalDocument(doc)
	if err := os.WriteFile("dataset.json", raw, 0o600); err != nil {
		t.Fatal(err)
	}

	spy := &spyGenerator{}
	var out, stderr bytes.Buffer
	code := run([]string{"analyze", "--mode", "offline"}, &out, &stderr, appDeps{gen: spy, now: time.Now})
	if code != exitOK {
		t.Fatalf("очікувався код 0 для offline без --input, отримано %d: %s", code, stderr.String())
	}
	if spy.calls != 0 {
		t.Fatalf("генератор викликався у offline: %d", spy.calls)
	}
}

func TestBoundaryCountsAndInvalidJSONCases(t *testing.T) {
	validNet, _ := analyzer.NewStationNetwork("Львів", []int{0, 10, 20, 30, 80})
	validDoc := storage.BuildDocument(validNet, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), false, 0)
	validRaw, _ := storage.MarshalDocument(validDoc)
	validJSON := string(validRaw)

	// Перевірка 5 та 100 станцій (приймаються), 4 та 101 (відхиляються).
	if _, err := storage.LoadFromReader(strings.NewReader(validJSON)); err != nil {
		t.Fatalf("набір із 5 станцій має прийматися: %v", err)
	}

	net100, err := analyzer.NewStationNetwork("Львів", make([]int, 100))
	if err != nil {
		t.Fatal(err)
	}
	raw100, _ := storage.MarshalDocument(storage.BuildDocument(net100, time.Now().UTC(), false, 0))
	if _, err := storage.LoadFromReader(bytes.NewReader(raw100)); err != nil {
		t.Fatalf("набір зі 100 станцій має прийматися: %v", err)
	}

	doc4 := validDoc
	c4 := 4
	doc4.StationCount = &c4
	doc4.Values = []int{0, 10, 20, 30}
	raw4, _ := storage.MarshalDocument(doc4)

	doc101 := validDoc
	c101 := 101
	doc101.StationCount = &c101
	doc101.Values = make([]int, 101)
	raw101, _ := storage.MarshalDocument(doc101)

	invalidCases := map[string]string{
		"empty":           "",
		"broken_json":     "{",
		"unknown_field":   strings.Replace(validJSON, `"subject":`, `"extra": 123, "subject":`, 1),
		"second_document": validJSON + `{"a":1}`,
		"trailing_text":   validJSON + ` зайвий текст`,
		"bad_schema":      strings.Replace(validJSON, `"1.0"`, `"2.0"`, 1),
		"wrong_variant":   strings.Replace(validJSON, `"variantId": 12`, `"variantId": 99`, 1),
		"bad_time":        strings.Replace(validJSON, "2026-12-09T12:00:00Z", "09.12.2026", 1),
		"wrong_type":      strings.Replace(validJSON, `"variantId": 12`, `"variantId": "12"`, 1),
		"out_of_range":    strings.Replace(validJSON, "80", "81", 1),
		"too_few_4":       string(raw4),
		"too_many_101":    string(raw101),
		"too_large_1mib":  strings.Repeat(" ", storage.MaxInputBytes+1),
	}

	for name, payload := range invalidCases {
		t.Run(name, func(t *testing.T) {
			if _, err := storage.LoadFromReader(strings.NewReader(payload)); err == nil {
				t.Fatalf("сценарій %q мав завершитися помилкою валідації", name)
			}
		})
	}
}

func TestCLIUsageErrorsAndFileProtection(t *testing.T) {
	dir := t.TempDir()
	existingFile := filepath.Join(dir, "existing.json")
	if err := os.WriteFile(existingFile, []byte("original-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	spy := &spyGenerator{}
	deps := appDeps{gen: spy, now: time.Now}

	usageErrorCases := [][]string{
		{"analyze", "--mode", "unknown"},
		{"analyze", "--mode", "online", "--count", "10", "--subject", "Вінниця", "--input", "a.json"},
		{"analyze", "--mode", "offline", "--seed", "0"},
		{"analyze", "--mode", "offline", "--count", "10"},
		{"analyze", "--mode", "offline", "--subject", "Вінниця"},
		{"analyze", "--mode", "offline", "--save", "out.json"},
		{"analyze", "--count", "10", "--subject", "Вінниця", "--save", ""},
		{"analyze", "--count", "10", "--subject", "Вінниця", "--save", "same.out", "--report", "same.out"},
	}

	for _, args := range usageErrorCases {
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr, deps); code != exitUsageError {
			t.Errorf("для аргументів %v очікувався код 2, отримано %d", args, code)
		}
	}

	// Заборона перезапису наявного файлу.
	var out, stderr bytes.Buffer
	code := run(
		[]string{"analyze", "--count", "5", "--subject", "Вінниця", "--save", existingFile},
		&out, &stderr, deps,
	)
	if code != exitDataError {
		t.Fatalf("очікувався код 1 при спробі перезапису, отримано %d", code)
	}
	after, _ := os.ReadFile(existingFile)
	if string(after) != "original-bytes" {
		t.Fatalf("наявний файл було змінено: %q", string(after))
	}

	// Відсутній батьківський каталог виходу.
	missingParent := filepath.Join(dir, "no-such-dir", "out.json")
	if code := run([]string{"analyze", "--count", "5", "--subject", "Вінниця", "--save", missingParent}, &out, &stderr, deps); code != exitDataError {
		t.Fatalf("очікувався код 1 для відсутнього батьківського каталогу, отримано %d", code)
	}

	// Успішне збереження JSON, але недоступний шлях для HTML.
	savedJSON := filepath.Join(dir, "saved.json")
	badHTML := filepath.Join(dir, "missing-subdir", "report.html")
	out.Reset()
	stderr.Reset()
	code = run(
		[]string{"analyze", "--count", "5", "--subject", "Вінниця", "--save", savedJSON, "--report", badHTML},
		&out, &stderr, deps,
	)
	if code != exitDataError {
		t.Fatalf("очікувався код 1 при помилці запису HTML, отримано %d", code)
	}
	if _, err := os.Stat(savedJSON); err != nil {
		t.Fatalf("JSON-файл мав бути збережений першим: %v", err)
	}
	if !strings.Contains(stderr.String(), "saved.json") || !strings.Contains(stderr.String(), "вже успішно створено") {
		t.Fatalf("повідомлення про помилку має інформувати про вже створений JSON: %s", stderr.String())
	}
}

func TestHTMLInjectionEscapingAndNoDuplicates(t *testing.T) {
	maliciousSubject := `<script>document.title='НЕБЕЗПЕЧНО'</script> & <b>Тест</b>`
	net, err := analyzer.NewStationNetwork(maliciousSubject, []int{0, 2, 10, 30, 50})
	if err != nil {
		t.Fatal(err)
	}
	res := net.Analyze()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	view := report.BuildView(net, res, "offline", "generator", nil, now, now)
	htmlBytes, err := report.RenderDefault(view)
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlBytes)

	if strings.Contains(html, "<script>document.title='НЕБЕЗПЕЧНО'</script>") {
		t.Fatal("недовірений скрипт не було екрановано")
	}
	if !strings.Contains(html, "&lt;script&gt;document.title=&#39;НЕБЕЗПЕЧНО&#39;&lt;/script&gt;") {
		t.Fatal("очікувався екранований текст у HTML")
	}
	if !strings.Contains(html, "Повторів немає") {
		t.Fatal("очікувалося повідомлення про відсутність повторів")
	}

	// Перевірка пошкодженого шаблону та невідомого поля.
	for _, badTmpl := range []string{"{{", "{{.NonExistentField}}"} {
		if _, err := report.RenderWithTemplate(badTmpl, view); err == nil {
			t.Fatalf("очікувалася помилка для шаблону %q", badTmpl)
		}
	}

	// Перевірка відсутності виклику генератора коли в offline файл відсутній.
	var out, stderr bytes.Buffer
	spy := &spyGenerator{err: errors.New("не повинен викликатися")}
	code := run([]string{"analyze", "--mode", "offline", "--input", filepath.Join(t.TempDir(), "absent.json")}, &out, &stderr, appDeps{gen: spy, now: time.Now})
	if code != exitDataError || spy.calls != 0 {
		t.Fatalf("очікувався код 1 і 0 викликів генератора, отримано code=%d calls=%d", code, spy.calls)
	}
}
