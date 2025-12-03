package main

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type BenchmarkResult struct {
	Implementation string
	KeyType        string // "shared" or "unique"
	Operation      string // "get" or "increment"
	NumThreads     int
	Throughput     float64 // operations per second
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <input-file>\n", os.Args[0])
		os.Exit(1)
	}

	inputFile := os.Args[1]

	// Open input file
	file, err := os.Open(inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error opening file: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	// Parse benchmarks
	results, err := parseBenchmarks(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing benchmarks: %v\n", err)
		os.Exit(1)
	}

	if len(results) == 0 {
		fmt.Fprintf(os.Stderr, "No benchmark results found\n")
		os.Exit(1)
	}

	// Derive output filenames from input filename
	baseName := strings.TrimSuffix(filepath.Base(inputFile), filepath.Ext(inputFile))
	csvFile := baseName + ".csv"
	htmlFile := baseName + ".html"

	// Write CSV
	if err := writeCSV(results, csvFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing CSV: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", csvFile)

	// Write HTML
	if err := writeHTML(results, htmlFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing HTML: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", htmlFile)
}

func parseBenchmarks(reader io.Reader) ([]BenchmarkResult, error) {
	// Regex to match benchmark lines
	// Example: BenchmarkConcurrentSharedKey/MutexCounterMap_increment_1_threads-16         	132356803	         9.091 ns/op
	benchRegex := regexp.MustCompile(`^Benchmark(ConcurrentSharedKey|ConcurrentUniqueKeys)/(\w+)_(increment|get|set)_(\d+)_threads-\d+\s+\d+\s+([\d.]+)\s+ns/op`)

	var results []BenchmarkResult
	scanner := bufio.NewScanner(reader)

	for scanner.Scan() {
		line := scanner.Text()
		matches := benchRegex.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		benchType := matches[1]
		implementation := matches[2]
		operation := matches[3]
		numThreadsStr := matches[4]
		nsPerOpStr := matches[5]

		numThreads, err := strconv.Atoi(numThreadsStr)
		if err != nil {
			return nil, fmt.Errorf("failed to parse num_threads: %v", err)
		}

		nsPerOp, err := strconv.ParseFloat(nsPerOpStr, 64)
		if err != nil {
			return nil, fmt.Errorf("failed to parse ns/op: %v", err)
		}

		// Calculate throughput (operations per second)
		throughput := 1_000_000_000.0 / nsPerOp

		keyType := "shared"
		if benchType == "ConcurrentUniqueKeys" {
			keyType = "unique"
		}

		results = append(results, BenchmarkResult{
			Implementation: implementation,
			KeyType:        keyType,
			Operation:      operation,
			NumThreads:     numThreads,
			Throughput:     throughput,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

func writeCSV(results []BenchmarkResult, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Write header
	if err := writer.Write([]string{"implementation", "key_type", "operation", "num_threads", "throughput"}); err != nil {
		return err
	}

	// Write rows
	for _, result := range results {
		row := []string{
			result.Implementation,
			result.KeyType,
			result.Operation,
			strconv.Itoa(result.NumThreads),
			fmt.Sprintf("%.2f", result.Throughput),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}

	return nil
}

func writeHTML(results []BenchmarkResult, filename string) error {
	// Group results by key_type and operation for plotting
	type SeriesKey struct {
		Implementation string
		KeyType        string
		Operation      string
	}

	seriesData := make(map[SeriesKey]struct {
		Threads    []int
		Throughput []float64
	})

	for _, result := range results {
		key := SeriesKey{
			Implementation: result.Implementation,
			KeyType:        result.KeyType,
			Operation:      result.Operation,
		}
		data := seriesData[key]
		data.Threads = append(data.Threads, result.NumThreads)
		data.Throughput = append(data.Throughput, result.Throughput)
		seriesData[key] = data
	}

	// Create HTML template
	tmpl := template.Must(template.New("html").Parse(htmlTemplate))

	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	// Prepare data for template
	type Series struct {
		Name       string
		Threads    []int
		Throughput []float64
	}

	var sharedIncrement []Series
	var sharedGet []Series
	var sharedSet []Series
	var uniqueIncrement []Series
	var uniqueGet []Series
	var uniqueSet []Series

	for key, data := range seriesData {
		// For the chart, only show implementation name since key_type and operation are in chart title
		name := key.Implementation

		series := Series{
			Name:       name,
			Threads:    data.Threads,
			Throughput: data.Throughput,
		}

		if key.KeyType == "shared" && key.Operation == "increment" {
			sharedIncrement = append(sharedIncrement, series)
		} else if key.KeyType == "shared" && key.Operation == "get" {
			sharedGet = append(sharedGet, series)
		} else if key.KeyType == "shared" && key.Operation == "set" {
			sharedSet = append(sharedSet, series)
		} else if key.KeyType == "unique" && key.Operation == "increment" {
			uniqueIncrement = append(uniqueIncrement, series)
		} else if key.KeyType == "unique" && key.Operation == "get" {
			uniqueGet = append(uniqueGet, series)
		} else if key.KeyType == "unique" && key.Operation == "set" {
			uniqueSet = append(uniqueSet, series)
		}
	}

	// Sort all series by name to ensure consistent ordering and colors across charts
	sort.Slice(sharedIncrement, func(i, j int) bool {
		return sharedIncrement[i].Name < sharedIncrement[j].Name
	})
	sort.Slice(sharedGet, func(i, j int) bool {
		return sharedGet[i].Name < sharedGet[j].Name
	})
	sort.Slice(sharedSet, func(i, j int) bool {
		return sharedSet[i].Name < sharedSet[j].Name
	})
	sort.Slice(uniqueIncrement, func(i, j int) bool {
		return uniqueIncrement[i].Name < uniqueIncrement[j].Name
	})
	sort.Slice(uniqueGet, func(i, j int) bool {
		return uniqueGet[i].Name < uniqueGet[j].Name
	})
	sort.Slice(uniqueSet, func(i, j int) bool {
		return uniqueSet[i].Name < uniqueSet[j].Name
	})

	data := struct {
		SharedIncrement []Series
		SharedGet       []Series
		SharedSet       []Series
		UniqueIncrement []Series
		UniqueGet       []Series
		UniqueSet       []Series
	}{
		SharedIncrement: sharedIncrement,
		SharedGet:       sharedGet,
		SharedSet:       sharedSet,
		UniqueIncrement: uniqueIncrement,
		UniqueGet:       uniqueGet,
		UniqueSet:       uniqueSet,
	}

	return tmpl.Execute(file, data)
}

const htmlTemplate = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Benchmark Results</title>
    <script src="https://cdn.plot.ly/plotly-3.3.0.min.js"></script>
    <style>
        body {
            font-family: Arial, sans-serif;
            margin: 20px;
            max-width: 1400px;
            margin-left: auto;
            margin-right: auto;
        }
        h1 {
            text-align: center;
            margin-bottom: 30px;
        }
        .chart-grid {
            display: grid;
            grid-template-columns: 1fr 1fr;
            gap: 30px;
            margin-bottom: 40px;
        }
        .chart-container {
            border: 1px solid #ddd;
            border-radius: 8px;
            padding: 15px;
            background: #f9f9f9;
        }
        h2 {
            text-align: center;
            margin-top: 0;
            margin-bottom: 15px;
            color: #333;
            font-size: 1.3em;
        }
        .plot {
            width: 100%;
            height: 500px;
        }
        @media (max-width: 1200px) {
            .chart-grid {
                grid-template-columns: 1fr;
            }
        }
    </style>
</head>
<body>
    <h1>Benchmark Results: Throughput vs Number of Threads</h1>

    <div class="chart-grid">
        <div class="chart-container">
            <h2>Shared Key - Increment (Write)</h2>
            <div id="plot-shared-increment" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Shared Key - Get (Read)</h2>
            <div id="plot-shared-get" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Shared Key - Set (Write)</h2>
            <div id="plot-shared-set" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Unique Keys - Increment (Write)</h2>
            <div id="plot-unique-increment" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Unique Keys - Get (Read)</h2>
            <div id="plot-unique-get" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Unique Keys - Set (Write)</h2>
            <div id="plot-unique-set" class="plot"></div>
        </div>
    </div>

    <script>
        var commonLayout = {
            xaxis: {
                title: 'Number of Threads',
                type: 'linear',
                dtick: 1
            },
            yaxis: {
                title: 'Throughput (ops/sec)',
                type: 'log',
                exponentformat: 'e'
            },
            hovermode: 'closest',
            showlegend: true,
            legend: {
                orientation: 'h',
                y: -0.15
            },
            margin: {
                l: 80,
                r: 40,
                t: 40,
                b: 80
            }
        };

        // Shared Key - Increment
        var tracesSharedIncrement = [
            {{- range $i, $s := .SharedIncrement }}
            {{- if $i}},{{end}}
            {
                x: {{$s.Threads}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-shared-increment', tracesSharedIncrement, commonLayout);

        // Shared Key - Get
        var tracesSharedGet = [
            {{- range $i, $s := .SharedGet }}
            {{- if $i}},{{end}}
            {
                x: {{$s.Threads}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-shared-get', tracesSharedGet, commonLayout);

        // Unique Keys - Increment
        var tracesUniqueIncrement = [
            {{- range $i, $s := .UniqueIncrement }}
            {{- if $i}},{{end}}
            {
                x: {{$s.Threads}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-unique-increment', tracesUniqueIncrement, commonLayout);

        // Unique Keys - Get
        var tracesUniqueGet = [
            {{- range $i, $s := .UniqueGet }}
            {{- if $i}},{{end}}
            {
                x: {{$s.Threads}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-unique-get', tracesUniqueGet, commonLayout);

        // Shared Key - Set
        var tracesSharedSet = [
            {{- range $i, $s := .SharedSet }}
            {{- if $i}},{{end}}
            {
                x: {{$s.Threads}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-shared-set', tracesSharedSet, commonLayout);

        // Unique Keys - Set
        var tracesUniqueSet = [
            {{- range $i, $s := .UniqueSet }}
            {{- if $i}},{{end}}
            {
                x: {{$s.Threads}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-unique-set', tracesUniqueSet, commonLayout);
    </script>
</body>
</html>
`
