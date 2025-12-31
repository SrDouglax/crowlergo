package output

import (
	"encoding/csv"
	"fmt"
	"os"
	"sync"
)

type ResultsWriter struct {
	file   *os.File
	writer *csv.Writer
	mu     sync.Mutex
	format string
}

func NewResultsWriter(filename, format string, header []string) (*ResultsWriter, error) {
	f, err := os.Create(filename)
	if err != nil {
		return nil, err
	}

	rw := &ResultsWriter{
		file:   f,
		format: format,
	}

	if format == "csv" {
		rw.writer = csv.NewWriter(f)
		if len(header) > 0 {
			if err := rw.writer.Write(header); err != nil {
				f.Close()
				return nil, err
			}
			rw.writer.Flush()
		}
	} else if len(header) > 0 {

	}

	return rw, nil
}

func (rw *ResultsWriter) WriteResult(record []string) error {
	rw.mu.Lock()
	defer rw.mu.Unlock()

	if rw.format == "csv" {
		if err := rw.writer.Write(record); err != nil {
			return err
		}
		rw.writer.Flush()
	} else {
		line := ""
		if len(record) > 0 {
			line = record[0]

			if len(record) > 1 {
				line = fmt.Sprintf("%s | Path: %s", record[0], record[1])
			}
		}
		if _, err := rw.file.WriteString(line + "\n"); err != nil {
			return err
		}
	}
	return nil
}

func (rw *ResultsWriter) Close() error {
	rw.mu.Lock()
	defer rw.mu.Unlock()

	if rw.writer != nil {
		rw.writer.Flush()
	}
	return rw.file.Close()
}
