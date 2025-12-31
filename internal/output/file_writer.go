package output

import (
	"encoding/csv"
	"os"
)

func SaveResults(filename, format string, data []string) error {
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	if format == "csv" {
		w := csv.NewWriter(f)
		defer w.Flush()

		if err := w.Write([]string{"URL"}); err != nil {
			return err
		}

		for _, url := range data {
			if err := w.Write([]string{url}); err != nil {
				return err
			}
		}
	} else {
		for _, url := range data {
			if _, err := f.WriteString(url + "\n"); err != nil {
				return err
			}
		}
	}

	return nil
}
