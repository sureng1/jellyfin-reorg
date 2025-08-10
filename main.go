package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	videoExts = map[string]bool{".mkv": true, ".mp4": true, ".avi": true, ".mov": true, ".wmv": true, ".flv": true, ".m4v": true, ".ts": true, ".mpg": true, ".mpeg": true, ".m2ts": true, ".webm": true}
	subExts   = map[string]bool{".srt": true, ".ass": true, ".ssa": true, ".sub": true, ".idx": true, ".vtt": true}
	// compiled regexes
	reSxE       = regexp.MustCompile(`(?i)S(\d{1,2})E(\d{1,3})`)
	reChineseEp = regexp.MustCompile(`第\s*(\d{1,3})\s*[集话]`)
	reDigits    = regexp.MustCompile(`\d+`)
	reSeason    = regexp.MustCompile(`(?i)(?:Season|S|第)\s*(\d{1,2})`)
	// Loose episode matcher that avoids adjacent letters (filters out x264/720p etc.)
	reLooseEp = regexp.MustCompile(`(?i)(?:^|[\s._\-\[\(])(?:ep|e|episode)?\s*(\d{1,3})(?:[\s._\-\]\)\.]+|$)`)
	// Numbers that should almost never be treated as episode indices
	excludedEpisodeNumbers = map[int]bool{264: true, 265: true, 266: true, 480: true, 576: true, 720: true, 900: true, 960: true, 1080: true, 1440: true, 2160: true}
)

func main() {
	root := flag.String("root", ".", "root folder to search for the show")
	name := flag.String("name", "", "show folder name to process (if empty, uses basename of root)")
	dryRun := flag.Bool("dry-run", true, "only show planned operations; set to false to perform moves")
	verbose := flag.Bool("v", false, "verbose logging")
	undoLog := flag.String("undo", "", "path to a move log file (containing 'MOVED: src -> dst') to undo the moves")
	flag.Parse()

	// Undo mode takes precedence and does not require -name
	if *undoLog != "" {
		if err := undoFromLog(*undoLog, *dryRun); err != nil {
			log.Fatalf("undo failed: %v", err)
		}
		if *dryRun {
			fmt.Println("\nUndo dry-run finished. Re-run with -dry-run=false to apply.")
		} else {
			fmt.Println("\nUndo done.")
		}
		return
	}

	// Convert root to absolute path
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		log.Fatalf("failed to get absolute path for root: %v", err)
	}

	// If name is empty, use basename of root
	showName := *name
	if showName == "" {
		showName = filepath.Base(rootAbs)
	}

	showPath := findShowDir(rootAbs, showName)
	if showPath == "" {
		log.Fatalf("show folder '%s' not found under %s", showName, rootAbs)
	}

	// Convert showPath to absolute path
	showPathAbs, err := filepath.Abs(showPath)
	if err != nil {
		log.Fatalf("failed to get absolute path for show: %v", err)
	}

	fmt.Printf("Found show directory: %s\n", showPathAbs)
	operations := make([]string, 0)

	walkErr := filepath.WalkDir(showPathAbs, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(d.Name()))
		isMediaFile := videoExts[ext] || subExts[ext]

		// Get absolute paths for logging
		pathAbs, _ := filepath.Abs(path)

		if isMediaFile {
			// handle video and subtitle files with renaming
			season, ep, ok := detectSeasonAndEpisode(path, showPathAbs)
			if !ok {
				if *verbose {
					fmt.Printf("skip (no ep found): %s\n", pathAbs)
				}
				return nil
			}

			// build target dir and name
			seasonDirName := fmt.Sprintf("Season %02d", season)
			targetDir := filepath.Join(filepath.Dir(showPathAbs), showName, seasonDirName)
			if *dryRun {
				targetPathAbs := filepath.Join(targetDir, buildBaseName(showName, season, ep, ext, d.Name()))
				operations = append(operations, fmt.Sprintf("[DRY] -> %s  (from: %s)", targetPathAbs, pathAbs))
			} else {
				if err := os.MkdirAll(targetDir, 0o755); err != nil {
					return err
				}
				base := buildBaseName(showName, season, ep, ext, d.Name())
				target := filepath.Join(targetDir, base)
				finalTarget, err := moveWithCollisionAvoid(path, target)
				if err != nil {
					return err
				}
				finalTargetAbs, _ := filepath.Abs(finalTarget)
				operations = append(operations, fmt.Sprintf("MOVED: %s -> %s", pathAbs, finalTargetAbs))
			}
		} else {
			// handle other files (torrents, nfo, etc.) - copy as-is to appropriate season folder
			season := parseSeasonFromParents(path, showPathAbs)
			if season == 0 {
				season = 1 // default to season 1
			}

			seasonDirName := fmt.Sprintf("Season %02d", season)
			targetDir := filepath.Join(filepath.Dir(showPathAbs), showName, seasonDirName)
			targetPath := filepath.Join(targetDir, d.Name())

			if *dryRun {
				targetPathAbs, _ := filepath.Abs(targetPath)
				operations = append(operations, fmt.Sprintf("[DRY] -> %s  (from: %s) [OTHER]", targetPathAbs, pathAbs))
			} else {
				if err := os.MkdirAll(targetDir, 0o755); err != nil {
					return err
				}
				finalTarget, err := moveWithCollisionAvoid(path, targetPath)
				if err != nil {
					return err
				}
				finalTargetAbs, _ := filepath.Abs(finalTarget)
				operations = append(operations, fmt.Sprintf("MOVED: %s -> %s [OTHER]", pathAbs, finalTargetAbs))
			}
		}
		return nil
	})

	if walkErr != nil {
		log.Fatalf("walk error: %v", walkErr)
	}

	// print operations summary
	sort.Strings(operations)
	for _, o := range operations {
		fmt.Println(o)
	}

	if *dryRun {
		fmt.Println("\nDry-run finished. If output looks good, re-run with -dry-run=false to perform moves.")
	} else {
		// Write move log for potential undo
		if logPath, werr := writeMoveLog(".", operations); werr == nil {
			fmt.Printf("\nWrote move log: %s\n", logPath)
		} else {
			fmt.Printf("\nWarning: failed to write move log: %v\n", werr)
		}
		fmt.Println("\nDone.")
	}
}

// findShowDir tries: root/name first, otherwise walks root for first dir with that basename
func findShowDir(root, name string) string {
	p := filepath.Join(root, name)
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return p
	}
	var found string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || found != "" {
			return err
		}
		if d.IsDir() && filepath.Base(path) == name {
			found = path
			return filepath.SkipDir
		}
		return nil
	})
	return found
}

// detectSeasonAndEpisode attempts to parse season & episode from filename and parent folders
func detectSeasonAndEpisode(path string, showRoot string) (int, int, bool) {
	name := filepath.Base(path)
	// 1) try SxxEyy in filename
	if m := reSxE.FindStringSubmatch(name); len(m) >= 3 {
		s, _ := strconv.Atoi(m[1])
		e, _ := strconv.Atoi(m[2])
		return s, e, true
	}
	// 2) try chinese 第..集
	if m := reChineseEp.FindStringSubmatch(name); len(m) >= 2 {
		e, _ := strconv.Atoi(m[1])
		// season from parent
		s := parseSeasonFromParents(path, showRoot)
		if s == 0 {
			s = 1
		}
		return s, e, true
	}

	// 3) improved fallback: look for loosely-bounded episode number tokens, excluding codec/resolution-like numbers
	lower := strings.ToLower(name)
	if matches := reLooseEp.FindAllStringSubmatch(lower, -1); len(matches) > 0 {
		for _, mm := range matches {
			if len(mm) >= 2 {
				val, _ := strconv.Atoi(mm[1])
				if excludedEpisodeNumbers[val] {
					continue
				}
				season := parseSeasonFromParents(path, showRoot)
				if season == 0 {
					season = 1
				}
				return season, val, true
			}
		}
	}

	// 4) as a last resort, extract numeric tokens in filename (<=3 digits), but still exclude common codec/resolution numbers
	digits := reDigits.FindAllString(lower, -1)
	candidates := make([]int, 0, len(digits))
	for _, d := range digits {
		if len(d) > 3 {
			// probably resolution/year -> skip
			continue
		}
		i, _ := strconv.Atoi(d)
		if excludedEpisodeNumbers[i] {
			continue
		}
		candidates = append(candidates, i)
	}
	if len(candidates) == 0 {
		return 0, 0, false
	}
	// take the last numeric candidate as episode
	ep := candidates[len(candidates)-1]
	season := parseSeasonFromParents(path, showRoot)
	if season == 0 {
		season = 1
	}
	return season, ep, true
}

// parseSeasonFromParents checks immediate parent and grandparent for season hints
func parseSeasonFromParents(path string, showRoot string) int {
	p := filepath.Dir(path)
	for i := 0; i < 3; i++ { // check up to 3 levels up
		b := filepath.Base(p)
		if m := reSeason.FindStringSubmatch(b); len(m) >= 2 {
			s, _ := strconv.Atoi(m[1])
			if s > 0 {
				return s
			}
		}
		if p == showRoot || p == "/" || p == "." {
			break
		}
		p = filepath.Dir(p)
	}
	return 0
}

// buildBaseName returns something like "Show.S01E01.ext" or for subs "Show.S01E01.zh.srt" if lang token detected
func buildBaseName(show string, season, ep int, ext, originalFileName string) string {
	san := sanitize(show)
	epStr := formatEpisode(ep)
	base := fmt.Sprintf("%s.S%02dE%s", san, season, epStr)
	// if subtitle and has language tag, attach it
	if subExts[strings.ToLower(ext)] {
		if lang := detectLang(originalFileName); lang != "" {
			base = base + "." + lang
		}
	}
	return base + ext
}

func formatEpisode(e int) string {
	if e < 100 {
		return fmt.Sprintf("%02d", e)
	}
	return fmt.Sprintf("%03d", e)
}

// detectLang tries to detect a language token in filename: zh/chs/cht/eng/jpn/kor etc.
func detectLang(name string) string {
	lower := strings.ToLower(name)
	known := []string{"chs", "cht", "zh", "zht", "cn", "tw", "eng", "en", "jp", "jpn", "ja", "kor", "kr", "ko"}
	for _, k := range known {
		if strings.Contains(lower, "."+k) || strings.Contains(lower, "_"+k) || strings.HasSuffix(lower, "-"+k+filepath.Ext(name)) || strings.Contains(lower, " "+k) {
			return k
		}
	}
	return ""
}

// sanitize cleans show name for safe filesystem names
func sanitize(s string) string {
	s = strings.TrimSpace(s)
	// replace path separators and a few illegal chars
	s = strings.ReplaceAll(s, string(os.PathSeparator), " ")
	s = strings.ReplaceAll(s, ":", " ")
	s = strings.ReplaceAll(s, "?", " ")
	s = strings.ReplaceAll(s, "*", " ")
	s = strings.ReplaceAll(s, "\"", " ")
	s = strings.ReplaceAll(s, "<", " ")
	s = strings.ReplaceAll(s, ">", " ")
	s = strings.ReplaceAll(s, "|", " ")
	s = strings.Join(strings.Fields(s), " ") // collapse spaces
	return s
}

// moveWithCollisionAvoid moves file to target; if exists, append .1/.2 ...; returns final target path
func moveWithCollisionAvoid(src, target string) (string, error) {
	if _, err := os.Stat(target); os.IsNotExist(err) {
		// ok to move
		if err := moveFile(src, target); err != nil {
			return "", err
		}
		return target, nil
	}
	// target exists -> try suffixes
	for i := 1; i < 1000; i++ {
		ext := filepath.Ext(target)
		base := strings.TrimSuffix(target, ext)
		cand := fmt.Sprintf("%s.%d%s", base, i, ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			if err := moveFile(src, cand); err != nil {
				return "", err
			}
			return cand, nil
		}
	}
	return "", fmt.Errorf("could not find non-colliding target for %s", target)
}

// moveFile tries os.Rename and falls back to copy+remove if necessary
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// fallback: copy
	sf, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sf.Close()
	df, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer df.Close()
	if _, err := io.Copy(df, sf); err != nil {
		return err
	}
	// preserve mode
	if fi, err := sf.Stat(); err == nil {
		_ = os.Chmod(dst, fi.Mode())
	}
	return os.Remove(src)
}

// writeMoveLog writes only the MOVE operations to a timestamped log file under the specified directory
func writeMoveLog(logDir string, operations []string) (string, error) {
	moves := make([]string, 0, len(operations))
	for _, o := range operations {
		if strings.HasPrefix(o, "MOVED:") {
			moves = append(moves, o)
		}
	}
	if len(moves) == 0 {
		return "", nil
	}
	logName := fmt.Sprintf(".jfreorg-%s.log", time.Now().Format("20060102-150405"))
	logPath := filepath.Join(logDir, logName)
	f, err := os.Create(logPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	for _, m := range moves {
		if _, err := f.WriteString(m + "\n"); err != nil {
			return "", err
		}
	}
	return logPath, nil
}

// undoFromLog reverses moves listed in a log file (format: "MOVED: <src> -> <dst>")
func undoFromLog(logPath string, dryRun bool) error {
	file, err := os.Open(logPath)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	opers := make([]string, 0)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "MOVED:") {
			continue
		}
		// parse "MOVED: src -> dst" (optional trailing " [OTHER]")
		payload := strings.TrimPrefix(line, "MOVED:")
		payload = strings.TrimSpace(payload)
		parts := strings.Split(payload, " -> ")
		if len(parts) != 2 {
			continue
		}
		src := strings.TrimSpace(parts[0])
		dst := strings.TrimSpace(parts[1])
		// strip trailing bracket note
		dst = strings.TrimSuffix(dst, " [OTHER]")
		// reverse move: dst -> src
		if dryRun {
			opers = append(opers, fmt.Sprintf("[UNDO-DRY] -> %s  (from: %s)", src, dst))
			continue
		}
		if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
			return err
		}
		finalTarget, err := moveWithCollisionAvoid(dst, src)
		if err != nil {
			return err
		}
		opers = append(opers, fmt.Sprintf("UNDO: %s -> %s", dst, finalTarget))
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	// print summary
	sort.Strings(opers)
	for _, o := range opers {
		fmt.Println(o)
	}
	return nil
}
