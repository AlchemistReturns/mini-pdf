# Mini-PDF Compressor

Mini-PDF Compressor is a blazing fast, command-line interface (CLI) tool written in Go for compressing PDF files. It features beautiful terminal UI using Bubbletea and provides deep insights into storage savings and concurrency performance multiplier metrics. 

## 🚀 Features

* **Dual Execution Modes**: Choose to compress sequentially or concurrently using worker pools. By default, it runs both to let you easily compare execution times.
* **Worker Pool Concurrency**: Spawns multiple workers efficiently processing jobs off a channel queue to slash processing times.
* **Intelligent Job Yielding**: In concurrent mode, incoming PDFs are pre-scanned and sorted in descending order of file size. This feeds the largest, most time-consuming PDFs to the earliest available workers, guaranteeing efficient trailing sequence execution without sudden late bottlenecks.
* **Beautiful Terminal UI**: Uses `bubbletea`, `bubbles`, and `lipgloss` to provide a gorgeous live-updating progress bar, loading spinners, and styled activity logs.
* **Deep Analytics**: Accurately measures file sizes using `os.Stat` and tracks time with `time.Since()`. Provides total storage reduction dynamically (in MB/KB and percentage), alongside time saved and speedup multipliers.

## 🛠 Libraries and Tools Used

* [Go (Golang)](https://go.dev/) - Core programming language.
* [pdfcpu](https://github.com/pdfcpu/pdfcpu) - A mighty PDF processing library written in Go used as the underlying compression engine (`api.OptimizeFile`).
* [Bubbletea](https://github.com/charmbracelet/bubbletea) The fun, functional and stateful way to build terminal apps locally, powering the entire UI event loop.
* [Bubbles](https://github.com/charmbracelet/bubbles) - Used specifically for the `progress` component and `spinner` loading animations.
* [Lipgloss](https://github.com/charmbracelet/lipgloss) - Style definitions for custom margins, text coloring and bold typography in the terminal.

## 📥 Installation & Build

Make sure you have [Go](https://go.dev/) installed on your machine.
Clone the repository, download dependencies, and compile the binary:

```bash
# Clone repository
git clone https://github.com/AlchemistReturns/mini-pdf.git
cd mini-pdf

# Download dependencies
go mod tidy

# Build the binary
go build -o minipdf ./cmd/main.go
```

## 💻 Usage

Run the compiled executable with the necessary flags.

### Basic Usage

To simply compress all PDFs in an input directory and save them to an output directory (Runs both sequential and concurrent to display speedup stats):

```bash
./minipdf -in "./uncompressed" -out "./compressed"
```

### Advanced Usage

You can customize the number of concurrent workers and the exact mode of operation using the `-workers` and `-mode` flags.

* `-in`: Input directory containing original PDFs (Required)
* `-out`: Output directory for compressed PDFs (Required)
* `-workers`: Number of concurrent workers (Default: 5)
* `-mode`: Mode of operation (`seq`, `conc`, or `both`) (Default: `both`)

#### Run concurrently with 10 workers (Skips sequential baseline):
```bash
./minipdf -in "./uncompressed" -out "./compressed" -workers 10 -mode conc
```

#### Run purely sequentially:
```bash
./minipdf -in "./uncompressed" -out "./compressed" -mode seq
```

## 🧠 Optimizations & Algorithms

1. **Worker Pool Pattern**: 
   The application avoids spinning up an unbounded number of goroutines (which could lead to memory exhaustion and thrashing). Instead, a predefined number of `workers` are spawned (default 4). These workers listen on a shared continuous `jobs` channel. When a worker completes a PDF, it immediately grabs the next available job on the channel.
2. **Descending Size Job Yielding Queue**: 
   Before pushing files into the concurrent channel, `os.Stat()` scans all detected PDFs and adds their size to a struct slice. This slice is then processed using `sort.Slice()` enforcing a descending order algorithm on the input directory. By feeding the largest PDFs to instances early on, the trailing sequence duration drops notably since workers can't be bottlenecked by an immense late-arriving file.
3. **Elm Architecture via Bubbletea**: 
   UI is rendered on a distinct state loop. As workers churn through files, they relay simple structural messages (`progressMsg`) back to the Bubbletea main event loop over specific channels. This maintains strict UI responsiveness separated from the intense PDF compression computational workloads.
