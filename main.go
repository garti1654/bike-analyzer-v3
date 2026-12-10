package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/bikesharing"
	"github.com/garti1654/bike-analyzer-v3/analyzer"
	"github.com/garti1654/bike-analyzer-v3/report"
	"github.com/garti1654/bike-analyzer-v3/storage"
)

const (
	appName    = "bike-analyzer-v3"
	appVersion = "0.4.0"

	defaultInputPath = "dataset.json"

	exitOK         = 0
	exitDataError  = 1
	exitUsageError = 2
)

// DataGenerator абстрагує джерело генерації даних для тестування відсутності викликів у offline.
type DataGenerator interface {
	Generate(count int, subject string) ([]int, error)
	GenerateWithSeed(count int, subject string, seed int64) ([]int, error)
}

type realGenerator struct{}

func (realGenerator) Generate(count int, subject string) ([]int, error) {
	return bikesharing.Generate(count, subject)
}

func (realGenerator) GenerateWithSeed(count int, subject string, seed int64) ([]int, error) {
	return bikesharing.GenerateWithSeed(count, subject, seed)
}

type appDeps struct {
	gen DataGenerator
	now func() time.Time
}

func defaultDeps() appDeps {
	return appDeps{
		gen: realGenerator{},
		now: time.Now,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, defaultDeps()))
}

func run(args []string, stdout, stderr io.Writer, deps appDeps) int {
	if len(args) == 0 {
		printGeneralHelp(stderr)
		return exitUsageError
	}

	switch args[0] {
	case "analyze":
		return runAnalyze(args[1:], stdout, stderr, deps)
	case "help", "-h", "--help":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "Помилка: підкоманда %q не приймає додаткових аргументів\n", args[0])
			return exitUsageError
		}
		printGeneralHelp(stdout)
		return exitOK
	case "version", "-v", "--version":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "Помилка: підкоманда %q не приймає додаткових аргументів\n", args[0])
			return exitUsageError
		}
		fmt.Fprintf(stdout, "%s v%s (Варіант 12: Міський велопрокат)\n", appName, appVersion)
		return exitOK
	default:
		fmt.Fprintf(stderr, "Помилка: невідома підкоманда %q\n", args[0])
		printGeneralHelp(stderr)
		return exitUsageError
	}
}

func runAnalyze(args []string, stdout, stderr io.Writer, deps appDeps) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		mode       string
		count      int
		subject    string
		seed       int64
		minBikes   int
		savePath   string
		inputPath  string
		reportPath string
	)

	fs.StringVar(&mode, "mode", "online", "режим роботи: online або offline")
	fs.IntVar(&count, "count", 0, "кількість станцій для online (обов'язково, від 5 до 100)")
	fs.StringVar(&subject, "subject", "", "назва міста для online (обов'язково, 1..100 символів)")
	fs.Int64Var(&seed, "seed", 0, "фіксований seed для online (необов'язково)")
	fs.IntVar(&minBikes, "min", 0, "мінімальний поріг велосипедів для збереження у JSON: зберігаються станції > min")
	fs.StringVar(&savePath, "save", "", "шлях нового JSON-файла для збереження (лише online; перезапис заборонено)")
	fs.StringVar(&inputPath, "input", defaultInputPath, "вхідний JSON-файл для offline (типово dataset.json)")
	fs.StringVar(&reportPath, "report", "", "шлях нового HTML-файла звіту (необов'язково; перезапис заборонено)")

	fs.Usage = func() { printAnalyzeHelp(stderr) }

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsageError
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "Помилка: зайві позиційні аргументи: %s\n", strings.Join(fs.Args(), " "))
		return exitUsageError
	}

	provided := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { provided[f.Name] = true })

	// Перевірка порожніх явно переданих шляхів.
	if provided["save"] && strings.TrimSpace(savePath) == "" {
		fmt.Fprintln(stderr, "Помилка: прапорець --save не може мати порожній шлях")
		return exitUsageError
	}
	if provided["input"] && strings.TrimSpace(inputPath) == "" {
		fmt.Fprintln(stderr, "Помилка: прапорець --input не може мати порожній шлях")
		return exitUsageError
	}
	if provided["report"] && strings.TrimSpace(reportPath) == "" {
		fmt.Fprintln(stderr, "Помилка: прапорець --report не може мати порожній шлях")
		return exitUsageError
	}

	switch mode {
	case "online":
		return runOnline(provided, count, subject, seed, minBikes, savePath, reportPath, stdout, stderr, deps)
	case "offline":
		return runOffline(provided, inputPath, reportPath, stdout, stderr, deps)
	default:
		fmt.Fprintf(stderr, "Помилка: невідомий режим %q (дозволено лише online або offline)\n", mode)
		return exitUsageError
	}
}

func runOnline(
	provided map[string]bool,
	count int,
	subject string,
	seed int64,
	minBikes int,
	savePath string,
	reportPath string,
	stdout, stderr io.Writer,
	deps appDeps,
) int {
	if provided["input"] {
		fmt.Fprintln(stderr, "Помилка: прапорець --input заборонений у режимі online")
		return exitUsageError
	}
	if !provided["count"] || !provided["subject"] {
		fmt.Fprintln(stderr, "Помилка: у режимі online обов'язкові прапорці --count та --subject")
		return exitUsageError
	}
	if count < analyzer.MinStations || count > analyzer.MaxStations {
		fmt.Fprintf(stderr, "Помилка: --count має бути в межах від %d до %d (отримано %d)\n",
			analyzer.MinStations, analyzer.MaxStations, count)
		return exitUsageError
	}
	if provided["min"] && (minBikes < analyzer.MinBikes || minBikes >= analyzer.MaxBikes) {
		fmt.Fprintf(stderr, "Помилка: --min має бути в межах від %d до %d (отримано %d)\n",
			analyzer.MinBikes, analyzer.MaxBikes-1, minBikes)
		return exitUsageError
	}
	cleanedSubject := strings.TrimSpace(subject)
	if cleanedSubject == "" || utf8.RuneCountInString(cleanedSubject) > analyzer.MaxCityLen {
		fmt.Fprintln(stderr, "Помилка: некоректне значення прапорця --subject")
		return exitUsageError
	}
	if provided["save"] && provided["report"] && sameFilePath(savePath, reportPath) {
		fmt.Fprintln(stderr, "Помилка: шляхи --save та --report не можуть вказувати на один і той самий файл")
		return exitUsageError
	}

	var (
		rawValues []int
		err       error
	)
	if provided["seed"] {
		rawValues, err = deps.gen.GenerateWithSeed(count, cleanedSubject, seed)
	} else {
		rawValues, err = deps.gen.Generate(count, cleanedSubject)
	}
	if err != nil {
		fmt.Fprintf(stderr, "Помилка генератора даних: %v\n", err)
		return exitDataError
	}

	network, err := analyzer.NewStationNetwork(cleanedSubject, rawValues)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка валідації даних: %v\n", err)
		return exitDataError
	}

	collectedAt := deps.now()
	analysis := network.Analyze()

	// Попередня підготовка обох файлів у пам'яті до будь-якого запису на диск.
	var jsonBytes []byte
	if provided["save"] {
		networkToSave := network
		if provided["min"] {
			filtered := make([]int, 0, len(rawValues))
			for _, v := range rawValues {
				if v > minBikes {
					filtered = append(filtered, v)
				}
			}
			networkToSave, err = analyzer.NewStationNetwork(cleanedSubject, filtered)
			if err != nil {
				fmt.Fprintf(stderr, "Помилка фільтрації для збереження JSON (--min %d): %v\n", minBikes, err)
				return exitDataError
			}
		}

		doc := storage.BuildDocument(networkToSave, collectedAt, provided["seed"], seed)
		jsonBytes, err = storage.MarshalDocument(doc)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка підготовки JSON: %v\n", err)
			return exitDataError
		}
	}

	var htmlBytes []byte
	if provided["report"] {
		var seedPtr *int64
		if provided["seed"] {
			s := seed
			seedPtr = &s
		}
		view := report.BuildView(network, analysis, "online", storage.OriginSource, seedPtr, collectedAt, deps.now())
		htmlBytes, err = report.RenderDefault(view)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка формування HTML-звіту: %v\n", err)
			return exitDataError
		}
	}

	// Записуємо JSON першим; якщо запис HTML впаде, явно повідомляємо про вже створений JSON.
	if provided["save"] {
		if err := storage.WriteNewFile(savePath, jsonBytes); err != nil {
			fmt.Fprintf(stderr, "Помилка збереження JSON: %v\n", err)
			return exitDataError
		}
	}

	if provided["report"] {
		if err := storage.WriteNewFile(reportPath, htmlBytes); err != nil {
			if provided["save"] {
				fmt.Fprintf(stderr, "Помилка збереження HTML: %v (увага: JSON-файл %q вже успішно створено)\n", err, savePath)
			} else {
				fmt.Fprintf(stderr, "Помилка збереження HTML: %v\n", err)
			}
			return exitDataError
		}
	}

	var seedPtr *int64
	if provided["seed"] {
		s := seed
		seedPtr = &s
	}
	printConsoleReport(stdout, network, analysis, "online", storage.OriginSource, seedPtr, collectedAt)
	if provided["save"] {
		fmt.Fprintf(stdout, "JSON-набір збережено: %s\n", savePath)
	}
	if provided["report"] {
		fmt.Fprintf(stdout, "HTML-звіт створено: %s\n", reportPath)
	}
	return exitOK
}

func runOffline(
	provided map[string]bool,
	inputPath string,
	reportPath string,
	stdout, stderr io.Writer,
	deps appDeps,
) int {
	// У режимі offline заборонені параметри генератора та збереження JSON.
	for _, forbidden := range []string{"count", "subject", "seed", "save", "min"} {
		if provided[forbidden] {
			fmt.Fprintf(stderr, "Помилка: прапорець --%s заборонений у режимі offline\n", forbidden)
			return exitUsageError
		}
	}

	if provided["report"] && sameFilePath(inputPath, reportPath) {
		fmt.Fprintln(stderr, "Помилка: шляхи --input та --report не можуть вказувати на один і той самий файл")
		return exitUsageError
	}

	loaded, err := storage.LoadFromFile(inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "Помилка читання вхідного набору: %v\n", err)
		return exitDataError
	}

	// Повторний аналіз виконується тією самою функцією analyzer.StationNetwork.Analyze().
	analysis := loaded.Network.Analyze()

	var htmlBytes []byte
	if provided["report"] {
		view := report.BuildView(
			loaded.Network,
			analysis,
			"offline",
			loaded.Origin,
			loaded.Seed,
			loaded.CollectedAt,
			deps.now(),
		)
		htmlBytes, err = report.RenderDefault(view)
		if err != nil {
			fmt.Fprintf(stderr, "Помилка формування HTML-звіту: %v\n", err)
			return exitDataError
		}
		if err := storage.WriteNewFile(reportPath, htmlBytes); err != nil {
			fmt.Fprintf(stderr, "Помилка збереження HTML: %v\n", err)
			return exitDataError
		}
	}

	printConsoleReport(stdout, loaded.Network, analysis, "offline", loaded.Origin, loaded.Seed, loaded.CollectedAt)
	if provided["report"] {
		fmt.Fprintf(stdout, "HTML-звіт створено: %s\n", reportPath)
	}
	return exitOK
}

func sameFilePath(a, b string) bool {
	absA, errA := filepath.Abs(filepath.Clean(a))
	absB, errB := filepath.Abs(filepath.Clean(b))
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return strings.EqualFold(absA, absB)
}

func printConsoleReport(
	w io.Writer,
	net analyzer.StationNetwork,
	rep analyzer.AnalysisReport,
	runMode string,
	origin string,
	seed *int64,
	collectedAt time.Time,
) {
	seedText := "не задано"
	if seed != nil {
		seedText = fmt.Sprintf("%d", *seed)
	}

	fmt.Fprintf(w, "=== АНАЛІЗАТОР МІСЬКОГО ВЕЛОПРОКАТУ (Варіант 12) ===\n")
	fmt.Fprintf(w, "Місто: %s | Станцій: %d | Режим: %s | Походження: %s | Seed: %s\n",
		rep.City, rep.StationCount, runMode, origin, seedText)
	fmt.Fprintf(w, "Час отримання набору: %s\n", collectedAt.Format(time.RFC3339))

	vals := net.Values()
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = fmt.Sprintf("%d шт.", v)
	}
	fmt.Fprintf(w, "Дані по станціях: %s\n\n", strings.Join(parts, ", "))

	fmt.Fprintf(w, "--- СТАТИСТИКА ---\n")
	fmt.Fprintf(w, "Всього велосипедів: %d шт.\n", rep.TotalBikes)
	fmt.Fprintf(w, "Мінімум:            %d шт.\n", rep.MinBikes)
	fmt.Fprintf(w, "Максимум:           %d шт.\n", rep.MaxBikes)
	fmt.Fprintf(w, "Середнє:            %.2f шт.\n\n", rep.AverageBikes)

	fmt.Fprintf(w, "--- РОЗПОДІЛ ЗА КАТЕГОРІЯМИ ---\n")
	for _, cat := range rep.Categories {
		fmt.Fprintf(w, "%-18s: %d станцій\n", cat.Name, cat.Count)
	}
	if rep.ZeroStations > 0 {
		fmt.Fprintf(w, "УВАГА: %d станцій зовсім без велосипедів!\n", rep.ZeroStations)
	}

	fmt.Fprintf(w, "\n--- ПОВТОРЮВАНІ ЗНАЧЕННЯ ---\n")
	if len(rep.Duplicates) == 0 {
		fmt.Fprintln(w, "Повторюваних значень не виявлено.")
	} else {
		for _, dup := range rep.Duplicates {
			fmt.Fprintf(w, "Значення %d шт. зустрічається %d разів\n", dup.Bikes, dup.Count)
		}
	}
}

func printGeneralHelp(w io.Writer) {
	fmt.Fprintf(w, `%s v%s — аналізатор мережі міського велопрокату (Варіант 12)

Використання:
  %s <підкоманда> [прапорці]

Підкоманди:
  analyze   Виконати аналіз даних у режимі online або offline, зберегти JSON чи HTML-звіт
  help      Вивести цю довідку
  version   Вивести версію програми

Приклади:
  %s analyze --count 10 --subject "Вінниця" --seed 42 --save dataset.json
  %s analyze --mode offline --input dataset.json --report report-offline.html
`, appName, appVersion, appName, appName, appName)
}

func printAnalyzeHelp(w io.Writer) {
	fmt.Fprintf(w, `Підкоманда analyze — збір/завантаження даних та формування аналітичного звіту

Режими роботи (--mode):
  online   (типовий) Генерація нового набору даних через навчальний генератор.
           Обов'язкові: --count (5..100), --subject.
           Необов'язкові: --seed, --min, --save PATH, --report PATH. Заборонений: --input.
  offline  Читання збереженого JSON-набору з диска без виклику генератора.
           Необов'язкові: --input PATH (типово dataset.json у поточному каталозі), --report PATH.
           Заборонені: --count, --subject, --seed, --min, --save.

Правила безпеки файлів:
- Наявні файли ніколи не перезаписуються (створення виконується з прапорцем O_EXCL).
- Батьківські каталоги автоматично не створюються.
`)
}
