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
	BenchmarkType  string  // "concurrent" or "single"
	Implementation string
	KeyCount       int
	Operation      string // "get", "increment", "set", or "sum"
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
	htmlFileConcurrent := baseName + ".html"
	htmlFileSingleThread := baseName + "_single_thread.html"

	// Separate concurrent and single-threaded results
	var concurrentResults []BenchmarkResult
	var singleThreadResults []BenchmarkResult
	for _, result := range results {
		if result.BenchmarkType == "concurrent" {
			concurrentResults = append(concurrentResults, result)
		} else if result.BenchmarkType == "single" {
			singleThreadResults = append(singleThreadResults, result)
		}
	}

	// Write CSV
	if err := writeCSV(results, csvFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing CSV: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %s\n", csvFile)

	// Write concurrent HTML
	if len(concurrentResults) > 0 {
		if err := writeHTML(concurrentResults, htmlFileConcurrent); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing concurrent HTML: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Wrote %s\n", htmlFileConcurrent)
	}

	// Write single-thread HTML
	if len(singleThreadResults) > 0 {
		if err := writeHTMLSingleThread(singleThreadResults, htmlFileSingleThread); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing single-thread HTML: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Wrote %s\n", htmlFileSingleThread)
	}
}

func parseBenchmarks(reader io.Reader) ([]BenchmarkResult, error) {
	// Regex to match benchmark lines
	// Example concurrent: BenchmarkConcurrent/MutexCounterMap_10_keys_increment_1_threads-16         	132356803	         9.091 ns/op
	// Example single: BenchmarkSingleThread/MutexCounterMap_10_keys_increment-16         	132356803	         9.091 ns/op
	concurrentRegex := regexp.MustCompile(`^BenchmarkConcurrent/(\w+)_(\d+)_keys_(increment|get|set|sum)_(\d+)_threads-\d+\s+\d+\s+([\d.]+)\s+ns/op`)
	singleRegex := regexp.MustCompile(`^BenchmarkSingleThread/(\w+)_(\d+)_keys_(increment|get|set|sum)-\d+\s+\d+\s+([\d.]+)\s+ns/op`)

	var results []BenchmarkResult
	scanner := bufio.NewScanner(reader)

	for scanner.Scan() {
		line := scanner.Text()

		// Try concurrent benchmark format first
		matches := concurrentRegex.FindStringSubmatch(line)
		if matches != nil {
			implementation := matches[1]
			keyCountStr := matches[2]
			operation := matches[3]
			numThreadsStr := matches[4]
			nsPerOpStr := matches[5]

			keyCount, err := strconv.Atoi(keyCountStr)
			if err != nil {
				return nil, fmt.Errorf("failed to parse key_count: %v", err)
			}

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

			results = append(results, BenchmarkResult{
				BenchmarkType:  "concurrent",
				Implementation: implementation,
				KeyCount:       keyCount,
				Operation:      operation,
				NumThreads:     numThreads,
				Throughput:     throughput,
			})
			continue
		}

		// Try single-thread benchmark format
		matches = singleRegex.FindStringSubmatch(line)
		if matches != nil {
			implementation := matches[1]
			keyCountStr := matches[2]
			operation := matches[3]
			nsPerOpStr := matches[4]

			keyCount, err := strconv.Atoi(keyCountStr)
			if err != nil {
				return nil, fmt.Errorf("failed to parse key_count: %v", err)
			}

			nsPerOp, err := strconv.ParseFloat(nsPerOpStr, 64)
			if err != nil {
				return nil, fmt.Errorf("failed to parse ns/op: %v", err)
			}

			// Calculate throughput (operations per second)
			throughput := 1_000_000_000.0 / nsPerOp

			results = append(results, BenchmarkResult{
				BenchmarkType:  "single",
				Implementation: implementation,
				KeyCount:       keyCount,
				Operation:      operation,
				NumThreads:     1, // Single-threaded always has 1 thread
				Throughput:     throughput,
			})
			continue
		}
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
	if err := writer.Write([]string{"implementation", "key_count", "operation", "num_threads", "throughput"}); err != nil {
		return err
	}

	// Write rows
	for _, result := range results {
		row := []string{
			result.Implementation,
			strconv.Itoa(result.KeyCount),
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
	// Group results by implementation, key count, and operation for plotting
	type SeriesKey struct {
		Implementation string
		KeyCount       int
		Operation      string
	}

	seriesData := make(map[SeriesKey]struct {
		Threads    []int
		Throughput []float64
	})

	for _, result := range results {
		key := SeriesKey{
			Implementation: result.Implementation,
			KeyCount:       result.KeyCount,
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

	var increment100 []Series
	var increment1000 []Series
	var get100 []Series
	var get1000 []Series
	var set100 []Series
	var set1000 []Series
	var sum100 []Series
	var sum1000 []Series

	for key, data := range seriesData {
		// Only include 100 and 1000 key counts
		if key.KeyCount != 100 && key.KeyCount != 1000 {
			continue
		}

		// Use just implementation name (key count is implied by the chart)
		name := key.Implementation

		series := Series{
			Name:       name,
			Threads:    data.Threads,
			Throughput: data.Throughput,
		}

		switch {
		case key.Operation == "increment" && key.KeyCount == 100:
			increment100 = append(increment100, series)
		case key.Operation == "increment" && key.KeyCount == 1000:
			increment1000 = append(increment1000, series)
		case key.Operation == "get" && key.KeyCount == 100:
			get100 = append(get100, series)
		case key.Operation == "get" && key.KeyCount == 1000:
			get1000 = append(get1000, series)
		case key.Operation == "set" && key.KeyCount == 100:
			set100 = append(set100, series)
		case key.Operation == "set" && key.KeyCount == 1000:
			set1000 = append(set1000, series)
		case key.Operation == "sum" && key.KeyCount == 100:
			sum100 = append(sum100, series)
		case key.Operation == "sum" && key.KeyCount == 1000:
			sum1000 = append(sum1000, series)
		}
	}

	// Sort all series by name to ensure consistent ordering and colors across charts
	sort.Slice(increment100, func(i, j int) bool { return increment100[i].Name < increment100[j].Name })
	sort.Slice(increment1000, func(i, j int) bool { return increment1000[i].Name < increment1000[j].Name })
	sort.Slice(get100, func(i, j int) bool { return get100[i].Name < get100[j].Name })
	sort.Slice(get1000, func(i, j int) bool { return get1000[i].Name < get1000[j].Name })
	sort.Slice(set100, func(i, j int) bool { return set100[i].Name < set100[j].Name })
	sort.Slice(set1000, func(i, j int) bool { return set1000[i].Name < set1000[j].Name })
	sort.Slice(sum100, func(i, j int) bool { return sum100[i].Name < sum100[j].Name })
	sort.Slice(sum1000, func(i, j int) bool { return sum1000[i].Name < sum1000[j].Name })

	data := struct {
		Increment100  []Series
		Increment1000 []Series
		Get100        []Series
		Get1000       []Series
		Set100        []Series
		Set1000       []Series
		Sum100        []Series
		Sum1000       []Series
	}{
		Increment100:  increment100,
		Increment1000: increment1000,
		Get100:        get100,
		Get1000:       get1000,
		Set100:        set100,
		Set1000:       set1000,
		Sum100:        sum100,
		Sum1000:       sum1000,
	}

	return tmpl.Execute(file, data)
}

func writeHTMLSingleThread(results []BenchmarkResult, filename string) error {
	// Group results by implementation and operation, with key counts as x-axis
	type SeriesKey struct {
		Implementation string
		Operation      string
	}

	seriesData := make(map[SeriesKey]struct {
		KeyCounts  []int
		Throughput []float64
	})

	for _, result := range results {
		key := SeriesKey{
			Implementation: result.Implementation,
			Operation:      result.Operation,
		}
		data := seriesData[key]
		data.KeyCounts = append(data.KeyCounts, result.KeyCount)
		data.Throughput = append(data.Throughput, result.Throughput)
		seriesData[key] = data
	}

	// Create HTML template
	tmpl := template.Must(template.New("html").Parse(htmlTemplateSingleThread))

	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	// Prepare data for template
	type Series struct {
		Name       string
		KeyCounts  []int
		Throughput []float64
	}

	var increment []Series
	var get []Series
	var set []Series
	var sum []Series

	for key, data := range seriesData {
		series := Series{
			Name:       key.Implementation,
			KeyCounts:  data.KeyCounts,
			Throughput: data.Throughput,
		}

		switch key.Operation {
		case "increment":
			increment = append(increment, series)
		case "get":
			get = append(get, series)
		case "set":
			set = append(set, series)
		case "sum":
			sum = append(sum, series)
		}
	}

	// Sort all series by name to ensure consistent ordering and colors across charts
	sort.Slice(increment, func(i, j int) bool { return increment[i].Name < increment[j].Name })
	sort.Slice(get, func(i, j int) bool { return get[i].Name < get[j].Name })
	sort.Slice(set, func(i, j int) bool { return set[i].Name < set[j].Name })
	sort.Slice(sum, func(i, j int) bool { return sum[i].Name < sum[j].Name })

	data := struct {
		Increment []Series
		Get       []Series
		Set       []Series
		Sum       []Series
	}{
		Increment: increment,
		Get:       get,
		Set:       set,
		Sum:       sum,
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
            <h2>Increment - 100 keys (Write)</h2>
            <div id="plot-increment-100" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Increment - 1000 keys (Write)</h2>
            <div id="plot-increment-1000" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Get - 100 keys (Read)</h2>
            <div id="plot-get-100" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Get - 1000 keys (Read)</h2>
            <div id="plot-get-1000" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Set - 100 keys (Write)</h2>
            <div id="plot-set-100" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Set - 1000 keys (Write)</h2>
            <div id="plot-set-1000" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Sum - 100 keys (Read)</h2>
            <div id="plot-sum-100" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Sum - 1000 keys (Read)</h2>
            <div id="plot-sum-1000" class="plot"></div>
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
                type: 'linear'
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

        // Increment - 100 keys
        var tracesIncrement100 = [
            {{- range $i, $s := .Increment100 }}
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
        Plotly.newPlot('plot-increment-100', tracesIncrement100, commonLayout);

        // Increment - 1000 keys
        var tracesIncrement1000 = [
            {{- range $i, $s := .Increment1000 }}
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
        Plotly.newPlot('plot-increment-1000', tracesIncrement1000, commonLayout);

        // Get - 100 keys
        var tracesGet100 = [
            {{- range $i, $s := .Get100 }}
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
        Plotly.newPlot('plot-get-100', tracesGet100, commonLayout);

        // Get - 1000 keys
        var tracesGet1000 = [
            {{- range $i, $s := .Get1000 }}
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
        Plotly.newPlot('plot-get-1000', tracesGet1000, commonLayout);

        // Set - 100 keys
        var tracesSet100 = [
            {{- range $i, $s := .Set100 }}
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
        Plotly.newPlot('plot-set-100', tracesSet100, commonLayout);

        // Set - 1000 keys
        var tracesSet1000 = [
            {{- range $i, $s := .Set1000 }}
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
        Plotly.newPlot('plot-set-1000', tracesSet1000, commonLayout);

        // Sum - 100 keys
        var tracesSum100 = [
            {{- range $i, $s := .Sum100 }}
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
        Plotly.newPlot('plot-sum-100', tracesSum100, commonLayout);

        // Sum - 1000 keys
        var tracesSum1000 = [
            {{- range $i, $s := .Sum1000 }}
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
        Plotly.newPlot('plot-sum-1000', tracesSum1000, commonLayout);
    </script>
</body>
</html>
`

const htmlTemplateSingleThread = `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Single-Thread Benchmark Results</title>
    <script src="https://cdn.plot.ly/plotly-3.3.0.min.js"></script>
    <style>
        body {
            font-family: Arial, sans-serif;
            margin: 20px;
            max-width: 1000px;
            margin-left: auto;
            margin-right: auto;
        }
        h1 {
            text-align: center;
            margin-bottom: 30px;
        }
        .chart-grid {
            display: flex;
            flex-direction: column;
            gap: 30px;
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
    </style>
</head>
<body>
    <h1>Single-Thread Benchmark Results: Throughput vs Number of Keys</h1>

    <div class="chart-grid">
        <div class="chart-container">
            <h2>Increment (Write)</h2>
            <div id="plot-increment" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Get (Read)</h2>
            <div id="plot-get" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Set (Write)</h2>
            <div id="plot-set" class="plot"></div>
        </div>

        <div class="chart-container">
            <h2>Sum (Read)</h2>
            <div id="plot-sum" class="plot"></div>
        </div>
    </div>

    <script>
        var commonLayout = {
            xaxis: {
                title: 'Number of Keys',
                type: 'log'
            },
            yaxis: {
                title: 'Throughput (ops/sec)',
                type: 'linear'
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

        // Increment
        var tracesIncrement = [
            {{- range $i, $s := .Increment }}
            {{- if $i}},{{end}}
            {
                x: {{$s.KeyCounts}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-increment', tracesIncrement, commonLayout);

        // Get
        var tracesGet = [
            {{- range $i, $s := .Get }}
            {{- if $i}},{{end}}
            {
                x: {{$s.KeyCounts}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-get', tracesGet, commonLayout);

        // Set
        var tracesSet = [
            {{- range $i, $s := .Set }}
            {{- if $i}},{{end}}
            {
                x: {{$s.KeyCounts}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-set', tracesSet, commonLayout);

        // Sum
        var tracesSum = [
            {{- range $i, $s := .Sum }}
            {{- if $i}},{{end}}
            {
                x: {{$s.KeyCounts}},
                y: {{$s.Throughput}},
                mode: 'lines+markers',
                name: '{{$s.Name}}',
                line: { width: 2 },
                marker: { size: 8 }
            }
            {{- end}}
        ];
        Plotly.newPlot('plot-sum', tracesSum, commonLayout);
    </script>
</body>
</html>
`
