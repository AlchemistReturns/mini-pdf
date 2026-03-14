package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func main() {
	inDir := flag.String("in", "", "Input directory containing PDFs")
	outDir := flag.String("out", "", "Output directory for compressed PDFs")
	workers := flag.Int("workers", 4, "Number of concurrent workers")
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

	fmt.Printf("Found %d PDF file(s) in %s\n", len(files), *inDir)

	if *mode == "seq" || *mode == "both" {
		fmt.Println("\n--- Sequential Compression ---")
		start := time.Now()
		compressSequential(*inDir, *outDir, files)
		elapsed := time.Since(start)
		fmt.Printf("Sequential compression took: %s\n", elapsed)
	}

	if *mode == "conc" || *mode == "both" {
		fmt.Println("\n--- Concurrent Compression ---")
		start := time.Now()
		compressConcurrent(*inDir, *outDir, files, *workers)
		elapsed := time.Since(start)
		fmt.Printf("Concurrent compression took: %s\n", elapsed)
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

func compressSequential(inDir, outDir string, files []string) {
	for _, f := range files {
		inFile := filepath.Join(inDir, f)
		outFile := filepath.Join(outDir, f)
		
		conf := model.NewDefaultConfiguration()
		err := api.OptimizeFile(inFile, outFile, conf)
		if err != nil {
			log.Printf("Failed to compress %s: %v", f, err)
		} else {
			fmt.Printf("Compressed (Seq): %s\n", f)
		}
	}
}

type Job struct {
	inFile  string
	outFile string
}

func worker(id int, jobs <-chan Job, wg *sync.WaitGroup) {
	defer wg.Done()
	for j := range jobs {
		conf := model.NewDefaultConfiguration()
		err := api.OptimizeFile(j.inFile, j.outFile, conf)
		if err != nil {
			log.Printf("[Worker %d] Failed to compress %s: %v\n", id, filepath.Base(j.inFile), err)
		} else {
			fmt.Printf("[Worker %d] Compressed: %s\n", id, filepath.Base(j.inFile))
		}
	}
}

func compressConcurrent(inDir, outDir string, files []string, numWorkers int) {
	jobs := make(chan Job, len(files))
	var wg sync.WaitGroup

	// Starting workers
	for w := 1; w <= numWorkers; w++ {
		wg.Add(1)
		go worker(w, jobs, &wg)
	}

	// Sending jobs
	for _, f := range files {
		inFile := filepath.Join(inDir, f)
		outFile := filepath.Join(outDir, f)
		jobs <- Job{inFile, outFile}
	}
	close(jobs)

	// Waiting for all workers to finish
	wg.Wait()
}
