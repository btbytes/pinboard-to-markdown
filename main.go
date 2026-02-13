package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

func printProgressBar(current, total int, prefix string) {
	width := 40
	percent := float64(current) / float64(total)
	filled := int(float64(width) * percent)

	bar := ""
	for i := 0; i < filled; i++ {
		bar += "█"
	}
	for i := filled; i < width; i++ {
		bar += "░"
	}

	fmt.Printf("\r%s [%s] %d/%d (%.1f%%)", prefix, bar, current, total, percent*100)
	if current == total {
		fmt.Println()
	}
}

const (
	pinboardAPI = "https://api.pinboard.in/v1"
	lockFile    = ".pinboard.lock"
	dbFile      = "pinboard.db"
)

type Bookmark struct {
	Href        string `json:"href"`
	Description string `json:"description"`
	Extended    string `json:"extended"`
	Meta        string `json:"meta"`
	Hash        string `json:"hash"`
	Time        string `json:"time"`
	Shared      string `json:"shared"`
	Toread      string `json:"toread"`
	Tags        string `json:"tags"`
}

type LockFile struct {
	LastSync string `json:"last_sync"`
}

func main() {
	var fromDate, outputDir string

	// Set default bookmarks directory to $HOME/pinboard-bookmarks
	homeDir, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting home directory: %v\n", err)
		os.Exit(1)
	}
	defaultOutputDir := filepath.Join(homeDir, "pinboard-bookmarks")

	flag.StringVar(&fromDate, "from", "", "Date to fetch bookmarks from (YYYY-MM-DD)")
	flag.StringVar(&outputDir, "output", defaultOutputDir, "Output directory for markdown files")
	flag.Parse()

	token := os.Getenv("PINBOARD_TOKEN")
	if token == "" {
		fmt.Fprintf(os.Stderr, "Error: PINBOARD_TOKEN environment variable not set\n")
		os.Exit(1)
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output directory: %v\n", err)
		os.Exit(1)
	}

	fetchFrom := determineFetchDate(fromDate)

	fmt.Printf("Fetching bookmarks from: %s\n", fetchFrom)
	fmt.Println("Downloading bookmarks...")

	bookmarks, err := fetchBookmarks(token, fetchFrom)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error fetching bookmarks: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Fetched %d bookmarks\n", len(bookmarks))

	lockExists := fileExists(lockFile)
	dbExists := fileExists(dbFile)

	var db *sql.DB
	if !lockExists {
		fmt.Println("Lock file missing - creating database from scratch...")
		if err := os.RemoveAll(dbFile); err != nil {
			fmt.Fprintf(os.Stderr, "Error removing old database: %v\n", err)
		}
		db, err = initDB()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error initializing database: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
	} else if lockExists && dbExists {
		fmt.Println("Updating existing database...")
		db, err = sql.Open("sqlite", dbFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening database: %v\n", err)
			os.Exit(1)
		}
		defer db.Close()
	}

	total := len(bookmarks)
	for i, bookmark := range bookmarks {
		printProgressBar(i+1, total, "Writing bookmarks")

		if err := saveBookmark(outputDir, bookmark); err != nil {
			fmt.Fprintf(os.Stderr, "\nError saving bookmark '%s': %v\n", bookmark.Description, err)
		}

		if db != nil {
			if err := saveBookmarkToDB(db, bookmark); err != nil {
				fmt.Fprintf(os.Stderr, "\nError saving bookmark to database '%s': %v\n", bookmark.Description, err)
			}
		}
	}

	if err := saveLockFile(); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving lock file: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Done!")
}

func fileExists(filename string) bool {
	_, err := os.Stat(filename)
	return !os.IsNotExist(err)
}

func initDB() (*sql.DB, error) {
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		return nil, err
	}

	createTableSQL := `CREATE TABLE IF NOT EXISTS bookmarks (
		hash TEXT PRIMARY KEY,
		link TEXT NOT NULL,
		description TEXT,
		extended TEXT,
		meta TEXT,
		date TEXT,
		shared TEXT,
		toread TEXT,
		tags TEXT
	);`

	_, err = db.Exec(createTableSQL)
	if err != nil {
		return nil, err
	}

	return db, nil
}

func saveBookmarkToDB(db *sql.DB, bookmark Bookmark) error {
	_, err := db.Exec(
		`INSERT INTO bookmarks (hash, link, description, extended, meta, date, shared, toread, tags)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(hash) DO UPDATE SET
			link = excluded.link,
			description = excluded.description,
			extended = excluded.extended,
			meta = excluded.meta,
			date = excluded.date,
			shared = excluded.shared,
			toread = excluded.toread,
			tags = excluded.tags`,
		bookmark.Hash,
		bookmark.Href,
		bookmark.Description,
		bookmark.Extended,
		bookmark.Meta,
		bookmark.Time,
		bookmark.Shared,
		bookmark.Toread,
		bookmark.Tags,
	)
	return err
}

func determineFetchDate(fromFlag string) string {
	if fromFlag != "" {
		return fromFlag
	}

	data, err := os.ReadFile(lockFile)
	if err != nil {
		return ""
	}

	var lock LockFile
	if err := json.Unmarshal(data, &lock); err != nil {
		return ""
	}

	return lock.LastSync
}

func fetchBookmarks(token, fromDate string) ([]Bookmark, error) {
	params := url.Values{}
	params.Set("auth_token", token)
	params.Set("format", "json")

	if fromDate != "" {
		params.Set("fromdt", fromDate+"T00:00:00Z")
	}

	url := fmt.Sprintf("%s/posts/all?%s", pinboardAPI, params.Encode())

	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	var bookmarks []Bookmark
	if err := json.NewDecoder(resp.Body).Decode(&bookmarks); err != nil {
		return nil, err
	}

	return bookmarks, nil
}

func saveBookmark(outputDir string, bookmark Bookmark) error {
	filename := generateFilename(outputDir, bookmark)

	content := fmt.Sprintf("---\n")
	content += fmt.Sprintf("link: %q\n", bookmark.Href)
	content += fmt.Sprintf("meta: %q\n", bookmark.Meta)
	content += fmt.Sprintf("hash: %q\n", bookmark.Hash)
	content += fmt.Sprintf("date: %q\n", bookmark.Time)
	content += fmt.Sprintf("shared: %q\n", bookmark.Shared)
	content += fmt.Sprintf("toread: %q\n", bookmark.Toread)
	content += formatTagsAsYAMLList(bookmark.Tags)
	if bookmark.Shared == "no" {
		content += fmt.Sprintf("draft: true\n")
	}
	content += fmt.Sprintf("---\n\n")
	content += bookmark.Extended

	return os.WriteFile(filename, []byte(content), 0644)
}

func formatTagsAsYAMLList(tags string) string {
	if tags == "" {
		return "tags: []\n"
	}

	tagList := strings.Fields(tags)
	if len(tagList) == 0 {
		return "tags: []\n"
	}

	result := "tags:\n"
	for _, tag := range tagList {
		result += fmt.Sprintf("  - %s\n", tag)
	}
	return result
}

func generateFilename(outputDir string, bookmark Bookmark) string {
	title := bookmark.Description
	if title == "" {
		title = "untitled"
	}

	safeTitle := sanitizeFilename(title)
	basePath := filepath.Join(outputDir, safeTitle+".md")

	if _, err := os.Stat(basePath); os.IsNotExist(err) {
		return basePath
	}

	existingContent, _ := os.ReadFile(basePath)
	if strings.Contains(string(existingContent), bookmark.Href) {
		return basePath
	}

	counter := 1
	for {
		newPath := filepath.Join(outputDir, fmt.Sprintf("%s_%d.md", safeTitle, counter))
		if _, err := os.Stat(newPath); os.IsNotExist(err) {
			return newPath
		}

		existingContent, _ := os.ReadFile(newPath)
		if strings.Contains(string(existingContent), bookmark.Href) {
			return newPath
		}

		counter++
	}
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)

	replacer := strings.NewReplacer(
		"/", "-",
		"\\", "-",
		":", "-",
		"*", "-",
		"?", "-",
		"\"", "-",
		"<", "-",
		">", "-",
		"|", "-",
	)
	name = replacer.Replace(name)

	re := regexp.MustCompile(`[^\w\s-]`)
	name = re.ReplaceAllString(name, "")

	name = regexp.MustCompile(`\s+`).ReplaceAllString(name, " ")
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, " ", "_")

	const maxLen = 100
	if len(name) > maxLen {
		name = name[:maxLen]
	}

	name = strings.TrimRight(name, "_-")

	if name == "" {
		name = "untitled"
	}

	return name
}

func saveLockFile() error {
	lock := LockFile{
		LastSync: time.Now().UTC().Format("2006-01-02"),
	}

	data, err := json.Marshal(lock)
	if err != nil {
		return err
	}

	return os.WriteFile(lockFile, data, 0644)
}
