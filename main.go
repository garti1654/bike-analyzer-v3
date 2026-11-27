package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/compilyator/VNTU_GoLang/labs/Lab2Data/bikesharing"
	"github.com/garti1654/bike-analyzer-v3/analyzer"
)

const (
	appName    = "bike-analyzer-v3"
	appVersion = "0.3.0"
)

const (
	exitOK         = 0
	exitDataError  = 1
	exitUsageError = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printGeneralHelp(stderr)
		return exitUsageError
	}

	switch args[0] {
	case "analyze":
		return runAnalyze(args[1:], stdout, stderr)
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
		fmt.Fprintf(stderr, "Помилка: невідома підкоманда %q\n\n", args[0])
		printGeneralHelp(stderr)
		return exitUsageError
	}
}

func runAnalyze(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		count   int
		subject string
		seed    int64
	)

	fs.IntVar(&count, "count", 0, "кількість станцій для аналізу (обов'язково, від 5 до 100)")
	fs.StringVar(&subject, "subject", "", "назва міста (обов'язково, непорожня, до 100 символів)")
	fs.Int64Var(&seed, "seed", 0, "фіксований seed для відтворюваної генерації (необов'язково)")

	fs.Usage = func() {
		printAnalyzeHelp(stderr)
	}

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
	fs.Visit(func(f *flag.Flag) {
		provided[f.Name] = true
	})

	if !provided["count"] {
		fmt.Fprintln(stderr, "Помилка: обов'язковий прапорець --count не вказано")
		return exitUsageError
	}
	if !provided["subject"] {
		fmt.Fprintln(stderr, "Помилка: обов'язковий прапорець --subject не вказано")
		return exitUsageError
	}

	if count < analyzer.MinStations || count > analyzer.MaxStations {
		fmt.Fprintf(stderr, "Помилка: --count має бути в межах від %d до %d (отримано %d)\n",
			analyzer.MinStations, analyzer.MaxStations, count)
		return exitUsageError
	}

	cleanedSubject := strings.TrimSpace(subject)
	if cleanedSubject == "" {
		fmt.Fprintln(stderr, "Помилка: --subject не може бути порожнім або складатися лише з пробілів")
		return exitUsageError
	}
	if utf8.RuneCountInString(cleanedSubject) > analyzer.MaxCityLen {
		fmt.Fprintf(stderr, "Помилка: довжина --subject перевищує %d символів\n", analyzer.MaxCityLen)
		return exitUsageError
	}

	var (
		rawValues []int
		err       error
	)

	if provided["seed"] {
		rawValues, err = bikesharing.GenerateWithSeed(count, cleanedSubject, seed)
	} else {
		rawValues, err = bikesharing.Generate(count, cleanedSubject)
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

	report := network.Analyze()
	printReport(stdout, network, report, provided["seed"], seed)
	return exitOK
}

func printReport(w io.Writer, network analyzer.StationNetwork, report analyzer.AnalysisReport, hasSeed bool, seed int64) {
	fmt.Fprintln(w, "=== АНАЛІЗАТОР МІСЬКОГО ВЕЛОПРОКАТУ (Варіант 12) ===")
	if hasSeed {
		fmt.Fprintf(w, "Місто: %s | Станцій: %d | Seed: %d\n", report.City, report.StationCount, seed)
	} else {
		fmt.Fprintf(w, "Місто: %s | Станцій: %d | Режим: випадковий\n", report.City, report.StationCount)
	}

	values := network.Values()
	fmt.Fprint(w, "Дані по станціях: ")
	for i, v := range values {
		if i > 0 {
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "%d шт.", v)
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "\n--- СТАТИСТИКА ---")
	fmt.Fprintf(w, "Всього велосипедів: %d шт.\n", report.TotalBikes)
	fmt.Fprintf(w, "Мінімум:           %d шт.\n", report.MinBikes)
	fmt.Fprintf(w, "Максимум:          %d шт.\n", report.MaxBikes)
	fmt.Fprintf(w, "Середнє:           %.2f шт.\n", report.AverageBikes)

	fmt.Fprintln(w, "\n--- РОЗПОДІЛ ЗА КАТЕГОРІЯМИ ---")
	for _, cat := range report.Categories {
		fmt.Fprintf(w, "%-18s: %d станцій\n", cat.Name, cat.Count)
	}
	if report.ZeroStations > 0 {
		fmt.Fprintf(w, "УВАГА: %d станцій зовсім без велосипедів!\n", report.ZeroStations)
	}

	fmt.Fprintln(w, "\n--- ПОВТОРЮВАНІ ЗНАЧЕННЯ ---")
	if len(report.Duplicates) == 0 {
		fmt.Fprintln(w, "Повторів немає.")
	} else {
		for _, dup := range report.Duplicates {
			fmt.Fprintf(w, "Значення %d шт. зустрічається %d разів\n", dup.Bikes, dup.Count)
		}
	}
}

func printGeneralHelp(w io.Writer) {
	fmt.Fprintf(w, "%s — консольна утиліта аналізу міського велопрокату (Варіант 12)\n\n", appName)
	fmt.Fprintln(w, "Використання:")
	fmt.Fprintf(w, "  %s <підкоманда> [прапорці]\n\n", appName)
	fmt.Fprintln(w, "Доступні підкоманди:")
	fmt.Fprintln(w, "  analyze   Виконати аналіз доступності велосипедів на станціях міста")
	fmt.Fprintln(w, "  help      Показати цю довідку")
	fmt.Fprintln(w, "  version   Показати версію програми та варіант")
	fmt.Fprintln(w, "\nПриклади:")
	fmt.Fprintf(w, "  go run . -- analyze --count 20 --subject \"Вінниця\"\n")
	fmt.Fprintf(w, "  go run . -- analyze --count 20 --subject \"Вінниця\" --seed 42\n")
	fmt.Fprintf(w, "  go run . -- analyze -h\n")
}

func printAnalyzeHelp(w io.Writer) {
	fmt.Fprintf(w, "Використання: %s analyze --count <N> --subject <МІСТО> [--seed <S>]\n\n", appName)
	fmt.Fprintln(w, "Параметри:")
	fmt.Fprintln(w, "  --count int       кількість станцій від 5 до 100 (обов'язково)")
	fmt.Fprintln(w, "  --subject string  назва міста, 1–100 символів (обов'язково)")
	fmt.Fprintln(w, "  --seed int        фіксований seed для відтворюваної генерації (необов'язково)")
}
