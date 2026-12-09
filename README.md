# bike-analyzer-v3 (Лабораторна робота № 4)

Консольна утиліта аналізу мережі міського велопрокату (Варіант 12) з підтримкою режимів `online` та `offline`, збереженням первинного набору в JSON та формуванням самодостатнього HTML-звіту.

## Структура проєкту

- `analyzer/` — предметна модель (`StationNetwork`, `AnalysisReport`), інваріанти (місто 1..100 символів, 5..100 станцій, 0..80 велосипедів на станції), обчислення статистики, розподіл за категоріями та пошук повторів.
- `storage/` — серіалізація та десеріалізація JSON-контракту (`schemaVersion: "1.0"`, `variantId: 12`), ліміт читання 1 МіВ, відхилення невідомих полів та другого документа, безпечний запис нових файлів (`os.O_EXCL`).
- `report/` — модель представлення `ReportView`, вбудований HTML/CSS-шаблон `report.tmpl.html` та безпечний рендеринг через `html/template`.
- `main.go` — CLI-інтерфейс із підкомандами `analyze`, `help`, `version`, прапорцями `--mode`, `--count`, `--subject`, `--seed`, `--save`, `--input`, `--report`.

## Формат JSON-контракту (`dataset.json`)

| Поле | Тип | Обов'язкове | Опис |
| :--- | :--- | :---: | :--- |
| `schemaVersion` | `string` | Так | Версія схеми контракту (`"1.0"`). |
| `variantId` | `int` | Так | Номер варіанта завдання (`12`). |
| `variantName` | `string` | Так | Назва варіанта (`"Міський велопрокат"`). |
| `subject` | `string` | Так | Назва міста (1..100 символів UTF-8). |
| `units` | `string` | Так | Одиниці вимірювання (`"велосипедів на станції (шт.)"`). |
| `origin` | `string` | Так | Походження первинного набору (`"generator"`). |
| `collectedAt` | `string` | Так | Час отримання набору у форматі RFC 3339 із часовим поясом. |
| `seed` | `*int64` | Ні | Фіксований seed генератора (відсутній, якщо `--seed` не передавався; підтримує `0`). |
| `stationCount` | `*int` | Ні | Контрольна кількість станцій (звіряється з довжиною `values`). |
| `values` | `[]int` | Так | Масив кількості велосипедів на кожній станції (5..100 елементів, значення 0..80). |

## Відтворювані команди запуску (PowerShell)

```powershell
# Перевірка форматування, статичний аналіз та тести
gofmt -l .
go vet ./...
go test -v ./...

# Збірка виконуваного файла
go build -o bike-analyzer-v3.exe .

# 1. Online-режим: генерація та збереження первинного JSON
.\bike-analyzer-v3.exe analyze --mode online --count 10 --subject "Вінниця" --seed 42 --save dataset.json

# 2. Offline-режим: читання JSON без генератора та створення HTML-звіту
.\bike-analyzer-v3.exe analyze --mode offline --input dataset.json --report report-offline.html

# 3. Online-режим із миттєвим формуванням HTML-звіту без збереження JSON
.\bike-analyzer-v3.exe analyze --mode online --count 10 --subject "Вінниця" --report report-online.html