package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func cmdInit(a *app) error {
	dirs := []string{
		filepath.Join(a.root, appDir, "projects"),
		filepath.Join(a.root, appDir, "workspaces"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := a.ensureDefaultConfig(); err != nil {
		return err
	}
	fmt.Printf("initialized %s\n", filepath.Join(a.root, appDir))
	return nil
}

func cmdProject(a *app, args []string) error {
	if len(args) < 1 || args[0] != "create" {
		return errors.New(`usage: agentboard project create "Project Name"`)
	}
	if len(args) < 2 {
		return errors.New("project name is required")
	}
	name := strings.Join(args[1:], " ")
	slug := slugify(name)
	now := time.Now().UTC().Format(time.RFC3339)
	p := project{ID: newID("prj"), Name: name, Slug: slug, Status: "active"}
	if _, err := a.db.Exec(`INSERT INTO projects (id, name, slug, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Slug, p.Status, now, now); err != nil {
		return err
	}
	if err := ensureProjectDirs(a.root, p.Slug); err != nil {
		return err
	}
	fmt.Printf("created project %s (%s)\n", p.Name, p.Slug)
	return nil
}

func cmdSource(a *app, args []string) error {
	if len(args) < 1 || args[0] != "add" {
		return errors.New("usage: agentboard source add ./prd.md --project rfq-platform")
	}
	src, projectSlug, err := parseSourceAddArgs(args[1:])
	if err != nil {
		return err
	}
	if src == "" || projectSlug == "" {
		return errors.New("usage: agentboard source add ./prd.md --project rfq-platform")
	}
	p, err := a.projectBySlug(projectSlug)
	if err != nil {
		return err
	}
	dstRel := filepath.Join(appDir, "projects", p.Slug, "sources", filepath.Base(src))
	dstAbs := filepath.Join(a.root, dstRel)
	if err := copyFile(src, dstAbs); err != nil {
		return err
	}
	imported, err := a.importedSourceContent(dstAbs)
	if err != nil {
		return err
	}
	sourceKind := sourceKindForExt(filepath.Ext(src))
	if _, err := a.writeArtifact(p, "project", p.ID, sourceKind, filepath.Base(src), filepath.Join("sources"), filepath.Ext(src), imported.OriginalNote, "current", "user", "Imported source file"); err != nil {
		return err
	}
	if strings.TrimSpace(imported.Text) != "" {
		extractedName := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)) + "-extracted"
		if _, err := a.writeArtifact(p, "project", p.ID, "extracted_prd", extractedName, filepath.Join("sources", "extracted"), ".md", imported.Text, "current", "extractor", imported.Summary); err != nil {
			return err
		}
	}
	if imported.Warning != "" {
		fmt.Printf("added source %s to %s (%s)\n", filepath.Base(src), p.Slug, imported.Warning)
		return nil
	}
	fmt.Printf("added source %s to %s\n", filepath.Base(src), p.Slug)
	return nil
}

type importedSource struct {
	Text         string
	OriginalNote string
	Summary      string
	Warning      string
}

func (a *app) importedSourceContent(path string) (importedSource, error) {
	ext := strings.ToLower(filepath.Ext(path))
	name := filepath.Base(path)
	note := fmt.Sprintf("# Source File\n\nOriginal file: %s\nType: %s\nStored at: %s\n", name, strings.TrimPrefix(ext, "."), path)
	switch ext {
	case ".md", ".markdown", ".txt":
		b, err := os.ReadFile(path)
		if err != nil {
			return importedSource{}, err
		}
		return importedSource{Text: string(b), OriginalNote: note, Summary: "Imported text source"}, nil
	case ".html", ".htm":
		b, err := os.ReadFile(path)
		if err != nil {
			return importedSource{}, err
		}
		text := extractHTMLText(string(b))
		return importedSource{Text: fmt.Sprintf("# Extracted HTML: %s\n\n%s\n", name, text), OriginalNote: note, Summary: "Extracted text from HTML source"}, nil
	case ".docx":
		text, err := extractDOCXText(path)
		if err != nil {
			return importedSource{}, err
		}
		return importedSource{Text: fmt.Sprintf("# Extracted DOCX: %s\n\n%s\n", name, text), OriginalNote: note, Summary: "Extracted text from DOCX source"}, nil
	case ".pdf":
		text, err := extractPDFText(path)
		if err != nil {
			return importedSource{OriginalNote: note, Warning: "PDF stored, text extraction unavailable: " + err.Error()}, nil
		}
		return importedSource{Text: fmt.Sprintf("# Extracted PDF: %s\n\n%s\n", name, text), OriginalNote: note, Summary: "Extracted text from PDF source"}, nil
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		warning := "image stored without OCR; add notes or use AI image analysis later"
		return importedSource{OriginalNote: note + "\nImage source was stored for traceability. OCR is not implemented in this local importer.\n", Warning: warning}, nil
	default:
		return importedSource{}, fmt.Errorf("unsupported source type %q; supported: md, txt, html, docx, pdf, png, jpg, jpeg, gif, webp, svg", ext)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func sourceKindForExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".md", ".markdown", ".txt":
		return "source_prd"
	case ".html", ".htm":
		return "source_html"
	case ".docx":
		return "source_docx"
	case ".pdf":
		return "source_pdf"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
		return "source_image"
	default:
		return "source_file"
	}
}

func extractHTMLText(input string) string {
	reScript := regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	input = reScript.ReplaceAllString(input, " ")
	reTag := regexp.MustCompile(`(?s)<[^>]+>`)
	text := reTag.ReplaceAllString(input, " ")
	text = html.UnescapeString(text)
	return normalizeWhitespace(text)
}

func extractDOCXText(path string) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var document []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			document, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return "", err
			}
			break
		}
	}
	if len(document) == 0 {
		return "", errors.New("word/document.xml not found")
	}
	xml := string(document)
	xml = strings.ReplaceAll(xml, "</w:p>", "\n")
	xml = strings.ReplaceAll(xml, "</w:tr>", "\n")
	reTag := regexp.MustCompile(`(?s)<[^>]+>`)
	text := reTag.ReplaceAllString(xml, " ")
	return normalizeWhitespacePreserveLines(html.UnescapeString(text)), nil
}

func extractPDFText(path string) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", errors.New("pdftotext is not installed")
	}
	cmd := exec.Command("pdftotext", "-layout", path, "-")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func normalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func normalizeWhitespacePreserveLines(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	for _, line := range lines {
		line = normalizeWhitespace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func parseSourceAddArgs(args []string) (src, projectSlug string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--project":
			if i+1 >= len(args) {
				return "", "", errors.New("--project requires a value")
			}
			projectSlug = args[i+1]
			i++
		case strings.HasPrefix(arg, "--project="):
			projectSlug = strings.TrimPrefix(arg, "--project=")
		case strings.HasPrefix(arg, "-"):
			return "", "", fmt.Errorf("unknown source add flag %q", arg)
		case src == "":
			src = arg
		default:
			return "", "", fmt.Errorf("unexpected extra argument %q", arg)
		}
	}
	return src, projectSlug, nil
}
