package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

var (
	titleStyle = lipgloss.NewStyle().Margin(1, 0, 1, 0).Padding(0, 1).Foreground(lipgloss.Color("#FFF7DB")).Background(lipgloss.Color("#F25D94")).Bold(true)
	logStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	infoStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("69"))
)

var p *tea.Program

func main() {
	inDir := flag.String("in", "", "Input directory containing PDFs")
	outDir := flag.String("out", "", "Output directory for compressed PDFs")
	workers := flag.Int("workers", 5, "Number of concurrent workers")
	mode := flag.String("mode", "both", "Mode of operation: seq, conc, or both")

	flag.Parse()

	if *inDir == "" || *outDir == "" {
		fmt.Println("Usage: mini-pdf -in <input_dir> -out <output_dir> [-workers <num>] [-mode <seq|conc|both>]")
		return
	}

	err := os.MkdirAll(*outDir, os.ModePerm)
	if err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	files, err := getPDFFiles(*inDir)
	if err != nil {
		log.Fatalf("Failed to read input directory: %v", err)
	}

	if len(files) == 0 {
		fmt.Println("No PDF files found in the input directory.")
		return
	}

	m := initialModel(*inDir, *outDir, *mode, *workers, files)
	p = tea.NewProgram(m)

	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v", err)
		os.Exit(1)
	}
}

func getPDFFiles(dir string) ([]string, error) {
	var files []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if !entry.IsDir() && strings.ToLower(filepath.Ext(entry.Name())) == ".pdf" {
			files = append(files, entry.Name())
		}
	}
	return files, nil
}

func compressFile(inFile, outFile string) (int64, int64, error) {
	origInfo, err := os.Stat(inFile)
	if err != nil {
		return 0, 0, err
	}

	conf := pdmodel.NewDefaultConfiguration()
	err = api.OptimizeFile(inFile, outFile, conf)
	if err != nil {
		return origInfo.Size(), 0, err
	}

	compInfo, err := os.Stat(outFile)
	if err != nil {
		return origInfo.Size(), 0, err
	}

	return origInfo.Size(), compInfo.Size(), nil
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

// --- Bubbletea Setup ---

type progressMsg struct {
	fileName string
	origSize int64
	compSize int64
	err      error
}

type startPassMsg struct {
	passName string
}

type passDoneMsg struct {
	passName string
	elapsed  time.Duration
}

type allDoneMsg struct{}

type uiModel struct {
	spinner     spinner.Model
	progress    progress.Model
	files       []string
	inDir       string
	outDir      string
	total       int
	done        int
	currentPass string
	logs        []string
	results     []string
	quitting    bool

	mode     string
	workers  int
	seqDone  bool
	concDone bool

	originalSize   int64
	compressedSize int64
	seqDuration    time.Duration
	concDuration   time.Duration
}

func initialModel(in, out, mode string, workers int, files []string) uiModel {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))

	prog := progress.New(progress.WithDefaultGradient())

	return uiModel{
		spinner:  s,
		progress: prog,
		files:    files,
		inDir:    in,
		outDir:   out,
		total:    len(files),
		mode:     mode,
		workers:  workers,
	}
}

func (m uiModel) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		startProcessing(m),
	)
}

func startProcessing(m uiModel) tea.Cmd {
	return func() tea.Msg {
		if m.mode == "seq" || (m.mode == "both" && !m.seqDone) {
			return startPassMsg{passName: "Sequential Compression"}
		} else if m.mode == "conc" || (m.mode == "both" && m.seqDone && !m.concDone) {
			return startPassMsg{passName: "Concurrent Compression"}
		}
		return allDoneMsg{}
	}
}

func (m uiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			m.quitting = true
			return m, tea.Quit
		}

	case startPassMsg:
		m.currentPass = msg.passName
		m.done = 0
		m.originalSize = 0
		m.compressedSize = 0
		return m, tea.Batch(m.progress.SetPercent(0), startWorkCmd(m))

	case progressMsg:
		m.done++
		m.originalSize += msg.origSize
		m.compressedSize += msg.compSize

		var logMsg string
		if msg.err != nil {
			logMsg = errStyle.Render(fmt.Sprintf("❌ Error compressing %s: %v", msg.fileName, msg.err))
		} else {
			logMsg = logStyle.Render(fmt.Sprintf("✅ Compressed: %s", msg.fileName))
		}

		m.logs = append(m.logs, logMsg)
		if len(m.logs) > 6 {
			m.logs = m.logs[1:]
		}

		cmd := m.progress.SetPercent(float64(m.done) / float64(m.total))
		return m, cmd

	case passDoneMsg:
		result := fmt.Sprintf("✨ [%s] completed in %s", msg.passName, msg.elapsed)
		m.results = append(m.results, result)

		if msg.passName == "Sequential Compression" {
			m.seqDone = true
			m.seqDuration = msg.elapsed
		} else {
			m.concDone = true
			m.concDuration = msg.elapsed
		}

		return m, startProcessing(m)

	case allDoneMsg:
		m.quitting = true
		return m, tea.Quit

	case spinner.TickMsg:
		var cmd tea.Cmd
		if !m.quitting {
			m.spinner, cmd = m.spinner.Update(msg)
		}
		return m, cmd

	case progress.FrameMsg:
		progressModel, cmd := m.progress.Update(msg)
		m.progress = progressModel.(progress.Model)
		return m, cmd
	}
	return m, nil
}

func (m uiModel) View() string {
	if m.quitting {
		var s strings.Builder
		s.WriteString(titleStyle.Render("PDF Compression Complete! 🚀") + "\n\n")
		for _, res := range m.results {
			s.WriteString(infoStyle.Render(res) + "\n")
		}

		if m.originalSize > 0 {
			saved := m.originalSize - m.compressedSize
			percent := (float64(saved) / float64(m.originalSize)) * 100

			statStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("43")).Bold(true)
			s.WriteString(statStyle.Render("\n📊 Storage Stats:") + "\n")
			s.WriteString(fmt.Sprintf("   Original Size:   %s\n", formatBytes(m.originalSize)))
			s.WriteString(fmt.Sprintf("   Compressed Size: %s\n", formatBytes(m.compressedSize)))
			s.WriteString(infoStyle.Render(fmt.Sprintf("   Space Saved:     %s (%.1f%%)", formatBytes(saved), percent)) + "\n")
		}

		if m.seqDone && m.concDone && m.seqDuration > 0 && m.concDuration > 0 {
			timeSaved := m.seqDuration - m.concDuration
			if timeSaved > 0 {
				speedup := float64(m.seqDuration) / float64(m.concDuration)
				timeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
				s.WriteString(timeStyle.Render("\n⏱️  Performance Stats:") + "\n")
				s.WriteString(fmt.Sprintf("   Time Saved: %s\n", timeSaved.Round(time.Millisecond)))
				s.WriteString(infoStyle.Render(fmt.Sprintf("   Speedup:    %.1fx faster", speedup)) + "\n")
			}
		}

		s.WriteString("\n")
		return s.String()
	}

	var s strings.Builder

	s.WriteString(titleStyle.Render("PDF Compressor") + "\n")

	if m.currentPass != "" {
		s.WriteString(fmt.Sprintf("%s %s\n\n", m.spinner.View(), infoStyle.Render("Running Pass: "+m.currentPass)))
	}

	s.WriteString(m.progress.View() + "\n\n")

	for _, l := range m.logs {
		s.WriteString(l + "\n")
	}

	s.WriteString("\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("Press q to quit.") + "\n")

	return s.String()
}

func startWorkCmd(m uiModel) tea.Cmd {
	return func() tea.Msg {
		start := time.Now()

		if m.currentPass == "Sequential Compression" {
			for _, f := range m.files {
				orig, comp, err := compressFile(filepath.Join(m.inDir, f), filepath.Join(m.outDir, f))
				if p != nil {
					p.Send(progressMsg{fileName: f, origSize: orig, compSize: comp, err: err})
				}
			}
		} else {
			// concurrent
			type fileJob struct {
				name string
				size int64
			}
			var fileJobs []fileJob
			for _, f := range m.files {
				info, err := os.Stat(filepath.Join(m.inDir, f))
				size := int64(0)
				if err == nil {
					size = info.Size()
				}
				fileJobs = append(fileJobs, fileJob{name: f, size: size})
			}

			// Sort by size descending so largest files start earlier and don't stall the final batch
			sort.Slice(fileJobs, func(i, j int) bool {
				return fileJobs[i].size > fileJobs[j].size
			})

			jobs := make(chan string, len(m.files))
			var wg sync.WaitGroup

			for w := 1; w <= m.workers; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for f := range jobs {
						orig, comp, err := compressFile(filepath.Join(m.inDir, f), filepath.Join(m.outDir, f))
						if p != nil {
							p.Send(progressMsg{fileName: f, origSize: orig, compSize: comp, err: err})
						}
					}
				}()
			}

			for _, fj := range fileJobs {
				jobs <- fj.name
			}
			close(jobs)
			wg.Wait()
		}

		return passDoneMsg{passName: m.currentPass, elapsed: time.Since(start)}
	}
}
