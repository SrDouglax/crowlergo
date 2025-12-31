package output

import (
	"encoding/csv"
	"os"
	"strings"
)

func ReadVisited(filename string) ([]string, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var urls []string
	if strings.HasSuffix(strings.ToLower(filename), ".csv") {
		r := csv.NewReader(f)
		records, err := r.ReadAll()
		if err != nil {
			return nil, err
		}
		for i, record := range records {
			if i == 0 && strings.ToLower(record[0]) == "url" {
				continue
			}
			if len(record) > 0 {
				urls = append(urls, record[0])
			}
		}
	} else {
		content, err := os.ReadFile(filename)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(string(content), "\n")
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				urls = append(urls, trimmed)
			}
		}
	}
	return urls, nil
}
