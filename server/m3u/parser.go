package m3u

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type Channel struct {
	ID   int
	Name string
	URL  string
}

func Parse(path string) ([]Channel, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open m3u: %w", err)
	}
	defer f.Close()

	var channels []Channel
	var name string
	id := 1

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if strings.HasPrefix(line, "#EXTINF:") {
			// Format: #EXTINF:-1 tvg-id="...",Channel Name
			if idx := strings.LastIndex(line, ","); idx != -1 {
				name = line[idx+1:]
			}
			continue
		}

		// Skip comments and directives
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}

		// This is a URL line
		if name != "" {
			channels = append(channels, Channel{
				ID:   id,
				Name: name,
				URL:  line,
			})
			id++
			name = ""
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read m3u: %w", err)
	}

	return channels, nil
}
