# pinboard-to-markdown

Export your Pinboard bookmarks to Markdown files with YAML frontmatter metadata and SQLite database.

## Features

- **Incremental sync**: First run fetches all bookmarks; subsequent runs only fetch new ones since the last sync
- **Lock file tracking**: Uses `.pinboard.lock` to remember the last sync date
- **SQLite database**: Maintains `pinboard.db` with all bookmark data, created from scratch when lock file is missing
- **Manual date override**: Use `--from` flag to fetch from a specific date
- **Custom output directory**: Use `--output` flag to specify where to save files (default: `bookmarks/`)
- **Smart deduplication**: Detects existing bookmarks by URL and updates them instead of creating duplicates
- **Clean filenames**: Sanitizes titles for filesystem-safe names with automatic numbering for duplicates
- **Complete metadata**: All Pinboard fields saved as YAML frontmatter (except description in body)
- **Private bookmarks**: Private bookmarks (shared: no) include `draft: true` metadata
- **Tags as YAML list**: Space-separated tags converted to proper YAML list format

## Installation

```bash
# Clone or download the repository
git clone <repo-url>
cd pinboard-to-markdown

# Build
go build -o pinboard-to-markdown .

# Or install directly
go install
```

## Configuration

Set your Pinboard API token as an environment variable:

```bash
export PINBOARD_TOKEN="your_username:token"
```

Get your token from [Pinboard Settings](https://pinboard.in/settings/password).

## Usage

### First run - fetch all bookmarks

```bash
./pinboard-to-markdown
```

This will:
1. Fetch all your bookmarks from Pinboard
2. Save them to `bookmarks/` directory as Markdown files
3. Create `pinboard.db` SQLite database with all bookmarks
4. Create `.pinboard.lock` with the current date

### Subsequent runs - incremental sync

```bash
./pinboard-to-markdown
```

Only fetches bookmarks added since the last sync date stored in `.pinboard.lock`, and updates both the Markdown files and SQLite database.

### Manual date override

```bash
./pinboard-to-markdown --from=2024-01-15
```

Fetches all bookmarks from January 15, 2024 onwards, regardless of the lock file.

### Custom output directory

```bash
./pinboard-to-markdown --output=./my-bookmarks
```

Saves bookmark files to the specified directory instead of the default `bookmarks/` directory.

### Full reset

To re-fetch everything and recreate the database:

```bash
rm .pinboard.lock
./pinboard-to-markdown
```

This will delete the existing database and create a fresh one with all current bookmarks.

## Output Format

### Markdown Files

Each bookmark is saved as a Markdown file with the following structure:

```markdown
---
link: "https://example.com/article"
meta: "meta_hash"
hash: "bookmark_hash"
date: "2024-01-15T10:30:00Z"
shared: "yes"
toread: "no"
tags:
  - tag1
  - tag2
  - tag3
---

Extended description goes here as the body content.
```

**Field mappings:**
- `href` → `link`
- `time` → `date`
- `tags` → YAML list format (space-separated tags converted to list)

**Private bookmarks** (shared: no) include a `draft: true` field:

```markdown
---
link: "https://example.com/secret"
meta: "meta_hash"
hash: "bookmark_hash"
date: "2024-01-15T10:30:00Z"
shared: "no"
toread: "yes"
tags:
  - private
draft: true
---

Private bookmark description.
```

### SQLite Database

The `pinboard.db` file contains a `bookmarks` table with the following schema:

| Column | Type | Description |
|--------|------|-------------|
| `hash` | TEXT PRIMARY KEY | Unique bookmark hash |
| `link` | TEXT | URL of the bookmark |
| `description` | TEXT | Bookmark title/description |
| `extended` | TEXT | Extended notes/description |
| `meta` | TEXT | Pinboard metadata hash |
| `date` | TEXT | ISO 8601 timestamp |
| `shared` | TEXT | "yes" or "no" |
| `toread` | TEXT | "yes" or "no" |
| `tags` | TEXT | Space-separated tags |

Query examples:

```bash
# List all bookmarks
sqlite3 pinboard.db "SELECT link, description FROM bookmarks;"

# Search for bookmarks with specific tag
sqlite3 pinboard.db "SELECT link, description FROM bookmarks WHERE tags LIKE '%go%';"

# Get unread bookmarks
sqlite3 pinboard.db "SELECT link, description FROM bookmarks WHERE toread = 'yes';"
```

Files are saved in the `bookmarks/` directory (or the directory specified with `--output`) with sanitized filenames based on the bookmark title.

## File Structure

```
pinboard-to-markdown/
├── main.go                 # Main application code
├── go.mod                  # Go module definition
├── pinboard-to-markdown    # Compiled binary (after go build)
├── .pinboard.lock          # Last sync date (auto-generated)
├── pinboard.db             # SQLite database (auto-generated)
└── bookmarks/              # Default output directory
    ├── Article_About_Go.md
    ├── Useful_Tool_1.md
    └── Another_Bookmark.md
```

## How It Works

1. **Authentication**: Uses your `PINBOARD_TOKEN` to authenticate with Pinboard API
2. **Date determination**: Checks for `--from` flag first, then `.pinboard.lock`, then fetches all
3. **Database initialization**: 
   - If `.pinboard.lock` missing: Creates fresh `pinboard.db` from scratch
   - If both exist: Updates existing database with upsert logic
4. **API call**: Requests bookmarks from Pinboard `/v1/posts/all` endpoint
5. **Processing**: Each bookmark becomes:
   - A Markdown file with YAML frontmatter and extended description as body
   - A row in the SQLite database (upsert based on hash)
6. **Filename generation**: Sanitized title with collision detection
7. **Lock file update**: Saves current date for next incremental run

## Filename Sanitization

Titles are converted to safe filenames:
- Special characters (`/\:*?"<>|`) replaced with `-`
- Spaces converted to underscores
- Maximum 100 characters
- Trailing underscores/dashes removed
- Empty titles become `untitled`
- Duplicate titles get `_1`, `_2`, etc. suffix

## Requirements

- Go 1.21 or later
- Pinboard account with API access

## AI Notice

Written using Opencode + Kimi K2.5 Free

## License

MIT
