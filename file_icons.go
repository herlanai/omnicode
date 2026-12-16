package main

import (
	"path/filepath"
	"strings"

	native "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"omnicode/internal/ui"
)

type fileTint struct{ light, dark ui.Color }
type fileSymbol struct {
	name string
	tint fileTint
}

// Exact basenames take precedence over extensions. Only known keys are
// cached, so visiting a large workspace never grows the icon registry.
var fileSymbols = func() map[string]fileSymbol {
	palette := func(light, dark string) fileTint { return fileTint{ui.Hex(light), ui.Hex(dark)} }
	cyan := palette("#0088a7", "#58c8df")
	blue := palette("#3374bc", "#79b5f4")
	green := palette("#258460", "#61c99e")
	orange := palette("#bc582b", "#ef986b")
	gold := palette("#9a7008", "#eac45a")
	violet := palette("#7854b5", "#b497eb")
	red := palette("#bc4053", "#f48698")
	slate := palette("#607487", "#a0b6c9")
	m := make(map[string]fileSymbol)
	add := func(keys, name string, tint fileTint) {
		for _, key := range strings.Fields(keys) {
			m[key] = fileSymbol{name, tint}
		}
	}
	add(".go", "go", cyan)
	add("go.mod", "package", cyan)
	add("go.sum go.work.sum", "shield-check", green)
	add("go.work", "boxes", blue)
	add(".py .pyi .pyw .pyx", "python", blue)
	add(".ipynb", "notebook-text", orange)
	add(".md .mdx .markdown .mdown", "markdown", blue)
	add(".js .mjs .cjs", "js", gold)
	add(".ts .mts .cts", "ts", blue)
	add(".jsx", "atom", cyan)
	add(".tsx", "atom", blue)
	add(".vue", "vue", green)
	add(".svelte .astro", "component", orange)
	add(".html .htm .xml .xhtml .plist .wxml", "code-xml", orange)
	add(".css .scss .sass .less .wxss", "hash", violet)
	add(".java", "coffee", orange)
	add(".kt .kts", "kotlin", violet)
	add(".swift", "feather", orange)
	add(".c .h", "c", blue)
	add(".cpp .cxx .cc .hpp .hxx .hh", "cpp", blue)
	add(".cs", "csharp", violet)
	add(".rs", "cog", orange)
	add(".rb .gemspec gemfile", "gem", red)
	add(".php .phtml", "php", violet)
	add(".lua", "moon", blue)
	add(".dart", "diamond", cyan)
	add(".scala", "layers", red)
	add(".ex .exs", "droplet", violet)
	add(".r .rmd", "chart-no-axes-column", blue)
	add(".m .mm", "apple", slate)
	add(".zig", "zap", gold)
	add(".sol", "hexagon", slate)
	add(".clj .hs", "lambda", violet)
	add(".asm .s .v .vhd .fs .pas .jl .d .pl .pm .groovy", "file-code-2", violet)
	add(".sh .bash .zsh .fish .bat .cmd .ps1 .zshrc .bashrc .profile", "square-terminal", green)
	add(".json .jsonc .json5 .jsonl", "braces", gold)
	add(".yaml .yml", "sliders-horizontal", violet)
	add(".toml .ini .cfg .conf .config .properties .editorconfig .npmrc .prettierrc .eslintrc", "settings-2", slate)
	add(".env .pem .crt .key .cer", "file-key", gold)
	add("package.json composer.json cargo.toml pyproject.toml requirements.txt pom.xml build.gradle build.gradle.kts pubspec.yaml", "package", orange)
	add(".lock package-lock.json pnpm-lock.yaml npm-shrinkwrap.json bun.lockb", "lock-keyhole", gold)
	add("tsconfig.json jsconfig.json", "file-cog", blue)
	add("dockerfile containerfile docker-compose.yml docker-compose.yaml compose.yaml compose.yml .dockerignore", "ship", blue)
	add("makefile gnumakefile cmakelists.txt .mk .cmake .gradle", "wrench", slate)
	add(".gitignore .gitattributes .gitmodules .gitconfig", "git-branch", orange)
	add(".diff .patch", "file-diff", green)
	add(".sql .db .sqlite .sqlite3", "database", blue)
	add(".http .rest .graphql .gql .proto", "network", violet)
	add(".png .jpg .jpeg .webp .gif .ico .bmp .tiff .tif .avif .heic", "file-image", violet)
	add(".svg", "pen-tool", orange)
	add(".mp3 .aac .wav .flac .ogg .m4a", "file-music", violet)
	add(".mp4 .mkv .avi .mov .webm", "file-video", red)
	add(".ttf .otf .woff .woff2", "file-type", slate)
	add(".txt .rst .log .doc .docx", "file-text", slate)
	add(".csv .tsv .xlsx .xls .xlsm", "table-2", green)
	add(".ppt .pptx", "presentation", orange)
	add(".pdf", "file-text", red)
	add("license licence license.txt copying", "scroll-text", gold)
	add(".zip .tar .rar .gz .bz2 .xz .7z .tgz .jar .zst", "file-archive", gold)
	add(".exe .bin .so .dll .dylib .wasm .o .a", "binary", slate)
	return m
}()

// Compact monochrome marks for languages absent from the Lucide catalog.
var languageMarks = func() map[string]*ui.SVG {
	paths := map[string]string{
		"go":       "M12 8A5.7 6.5 0 1 0 12 15V12H8 M22.5 13a4 4.5 0 1 1-8 0a4 4.5 0 1 1 8 0",
		"python":   "M6 7V5Q6 2 12 2T18 5V9Q18 12 15 12H9Q5 12 5 16V17H4Q2 17 2 12T5 7H12M18 17V19Q18 22 12 22T6 19V16M18 7H20Q22 7 22 12T19 17H12M10 4.6h.1M14 19.4h.1",
		"markdown": "M2 5h20v14H2z M5 15V9l3 4 3-4v6 M17 9v6m-2-2 2 2 2-2",
		"js":       "M10 5v10a4 4 0 0 1-8 0 M22 7Q20 4 16 6T16 12L19 13Q24 15 20 18T13 17",
		"ts":       "M2 6h10M7 6v13 M22 7Q20 4 16 6T16 12L19 13Q24 15 20 18T13 17",
		"vue":      "M2 4h5l5 9 5-9h5L12 21z",
		"kotlin":   "M4 4v16M20 4 4 16M10 12l10 8",
		"c":        "M19 6a9 9 0 1 0 0 12",
		"cpp":      "M10 6a7 7 0 1 0 0 12M11 12h4m-2-2v4m5-2h4m-2-2v4",
		"csharp":   "M10 6a7 7 0 1 0 0 12M12 10h10M11 14h10M16 7l-2 10M20 7l-2 10",
		"php":      "M2 18V8h2a3 3 0 0 1 0 6H2M10 5v11M10 10h4v6M17 18V8h2a3 3 0 0 1 0 6h-2",
	}
	out := make(map[string]*ui.SVG, len(paths))
	for name, path := range paths {
		out[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24"><path d="` + path + `" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	}
	return out
}()

func symbolForFile(path string) fileSymbol {
	base := strings.ToLower(filepath.Base(path))
	if s, ok := fileSymbols[base]; ok {
		return s
	}
	switch {
	case strings.HasPrefix(base, ".env."):
		return fileSymbols[".env"]
	case strings.HasPrefix(base, "dockerfile."):
		return fileSymbols["dockerfile"]
	}
	return fileSymbols[filepath.Ext(base)]
}

func (s fileSymbol) source() *ui.SVG {
	if mark := languageMarks[s.name]; mark != nil {
		return mark
	}
	return lucide.Must(s.name)
}

func fileIcon(c *ui.Context, path string) {
	s := symbolForFile(path)
	if s.name == "" {
		icon(c, "file", 14)
		return
	}
	tint := s.tint.light
	if c.Theme().Dark {
		tint = s.tint.dark
	}
	ui.Native(c, func(id string) *native.Element {
		return native.Icon(id, "", s.source(), native.IconOptions{Size: 14, Color: tint.NRGBA()})
	}).Size(14, 14).Shrink(0)
}
