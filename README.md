# Jellyfin Reorganizer

A command-line tool to reorganize TV show files into Jellyfin-compatible directory structure.

## Features

- **Smart Season Detection**: Automatically detects season information from folder names and file paths
- **Multiple Naming Patterns**: Supports various episode naming conventions:
  - Standard format: `S01E01`, `s1e1`
  - Chinese format: `第01集`, `第1话`
  - Numeric patterns: `Show-01`, `Show 01`
- **Language-Aware Subtitles**: Preserves language tags in subtitle files (chs, cht, zh, eng, etc.)
- **Preserves All Files**: Moves video/subtitle files with proper renaming, keeps other files (torrents, NFO, images) as-is
- **Safe Operation**: Dry-run mode by default to preview changes before execution
- **Collision Handling**: Automatically resolves filename conflicts with numeric suffixes
- **Cross-Filesystem Support**: Falls back to copy+remove if direct move fails

## Installation

```bash
# Build from source
go build -o jellyfin-reorg main.go
```

## Usage

### Basic Usage

```bash
# Preview operations (dry-run mode, default)
./jellyfin-reorg -root "/path/to/downloads" -name "Show Name"

# If name is omitted, uses the basename of root directory
./jellyfin-reorg -root "/path/to/downloads/Show Name"

# Execute actual file reorganization
./jellyfin-reorg -root "/path/to/downloads" -name "Show Name" -dry-run=false

# Enable verbose output
./jellyfin-reorg -root "/path/to/downloads" -name "Show Name" -v

# Undo previous operations using log file
./jellyfin-reorg -undo ".jfreorg-20231201-143022.log"
```

### Command Line Options

- `-root`: Root directory to search for the show (default: current directory)
- `-name`: Show folder name to process (if empty, uses basename of root directory)
- `-dry-run`: Preview mode - shows planned operations without moving files (default: true)
- `-v`: Verbose output - shows skipped files and detailed information
- `-undo`: Path to a move log file to undo previous operations

## Input/Output Examples

### Input Structure
```
Downloads/
└── My Show/
    ├── Season01/
    │   ├── My Show-01.mkv
    │   ├── My Show-01.chs.srt
    │   ├── My Show-02.mkv
    │   ├── My Show-02.chs.srt
    │   ├── poster.jpg
    │   └── metadata.nfo
    └── Season02/
        ├── My Show第01集.mkv
        ├── My Show第01集.zh.srt
        └── seed.torrent
```

### Output Structure
```
Downloads/
└── My Show/
    ├── Season 01/
    │   ├── My Show.S01E01.mkv
    │   ├── My Show.S01E01.chs.srt
    │   ├── My Show.S01E02.mkv
    │   ├── My Show.S01E02.chs.srt
    │   ├── poster.jpg
    │   └── metadata.nfo
    └── Season 02/
        ├── My Show.S02E01.mkv
        ├── My Show.S02E01.zh.srt
        └── seed.torrent
```

## Supported File Types

### Video Files
- `.mkv`, `.mp4`, `.avi`, `.mov`, `.wmv`, `.flv`, `.m4v`, `.ts`, `.mpg`, `.mpeg`, `.m2ts`, `.webm`

### Subtitle Files
- `.srt`, `.ass`, `.ssa`, `.sub`, `.idx`, `.vtt`

### Other Files
- All other files (torrents, NFO, images, etc.) are preserved with original names

## Episode Detection Logic

The tool uses multiple methods to detect season and episode numbers:

1. **Standard Format**: `S01E01`, `S1E1` patterns in filename
2. **Chinese Format**: `第01集`, `第1话` patterns in filename
3. **Numeric Fallback**: Last numeric sequence in filename (≤3 digits)
4. **Season Detection**: From parent folder names (`Season 01`, `S01`, `第一季`)

## Examples

### Example 1: Standard Western Show
```bash
./jellyfin-reorg -root "/media/downloads" -name "Breaking Bad"
```

### Example 2: Using Root Directory Name
```bash
# Automatically uses "Breaking Bad" as show name
./jellyfin-reorg -root "/media/downloads/Breaking Bad"
```

### Example 3: Chinese Show with Verbose Output
```bash
./jellyfin-reorg -root "/media/downloads" -name "琅琊榜" -v
```

### Example 4: Execute Changes and Undo
```bash
# First preview
./jellyfin-reorg -root "/media/downloads" -name "The Office"

# If output looks good, execute
./jellyfin-reorg -root "/media/downloads" -name "The Office" -dry-run=false

# If something went wrong, undo using the generated log
./jellyfin-reorg -undo ".jfreorg-20231201-143022.log" -dry-run=false
```

## Safety Features

- **Dry-run by default**: Always preview changes before execution
- **Collision avoidance**: Automatically appends `.1`, `.2`, etc. if target file exists
- **Error handling**: Graceful handling of permission errors and cross-filesystem moves
- **File preservation**: Never overwrites existing files
- **Undo capability**: Automatically creates move logs and supports reversing operations
- **Absolute paths**: All operations use absolute paths for precise file tracking

## Requirements

- Go 1.16 or later
- Read/write permissions to the target directories

## License

This project is open source. Feel free to use and modify as needed. 